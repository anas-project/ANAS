#!/usr/bin/with-contenv bash
# TEST_CASES: TEMP-T-021

set -euo pipefail
rm -f /run/anas-structure.ready

LDBSEARCH_CMD_PREFIX="ldbsearch -H /var/lib/samba/private/sam.ldb"

get_attribute_dn() { # $1 filter, $2 attritube name
  echo $( $LDBSEARCH_CMD_PREFIX "$1" $2 | grep $2 | sed -nr "s/$2: ([\w|,|=]*)/\1/p" )
}

get_group_attr() { # $1 group cn name, $2 attritube name
  echo $( samba-tool group show "$1" | grep $2 | sed -nr "s/$2: ([\w|,|=]*)/\1/p" )
}

dn_exist() { # $1 dn path 
  search_dn=$( get_attribute_dn "distinguishedName=$1" dn )
  [ "$search_dn" == "$1" ]
}

create_ou() { # $1 ou name, $2 base dn $3 description
  dn="$1,$2"
  if dn_exist "$dn"; then
    echo "dn: $dn is exist"
  else
    echo $( samba-tool ou create "$dn" --description="$3" )
    echo "Create dn: $dn description: $3"
  fi
}

add_to_group() { # $1 group name, $2 object name
  result=$(samba-tool group listmembers "$1" | grep -Fx "$2" || true)
  if [[ "$result" == *"$2"* ]]; then
    echo "$2 already in $1"
  else
    echo "Add $2 to group $1"
    samba-tool group addmembers "$1" "$2"
  fi
}

remove_from_group() { # $1 group name, $2 object name
  result=$(samba-tool group listmembers "$1" | grep -Fx "$2" || true)
  if [ -n "$result" ]; then
    echo "Remove $2 from $1"
    samba-tool group removemembers "$1" "$2"
  fi
}

# Wait for the local LDAP listener instead of adding a fixed delay to every
# restart. The remaining reconciliation and health checks still verify AD.
for attempt in {1..60}; do
  if nc -z 127.0.0.1 389 >/dev/null 2>&1; then
    break
  fi
  if [ "$attempt" -eq 60 ]; then
    echo "Samba LDAP listener did not become ready" >&2
    exit 1
  fi
  sleep 1
done

# A service account is always required by LDAP-integrated applications, even
# when the optional organizational structure is disabled.
create_ou "OU=People" "$SAMBA_DC_BASE_DN" "People"
create_ou "OU=Admins" "$SAMBA_DC_BASE_DN" "Privileged user accounts"
create_ou "OU=Service Accounts" "$SAMBA_DC_BASE_DN" "Non-interactive service accounts"

# Group names, directory locations and descriptions have one module-declared
# source. The immutable shared catalog is mounted by the deployment runner.
python3 /usr/local/bin/identity_groups.py

# APP_all grants access through nested membership, including applications
# which still enforce their own group when the global filter is disabled.
app_clients=${ANAS_IDENTITY_REQUIRED_APP_CLIENTS:-}
if [ "$SAMBA_DC_APP_FILTER" == "true" ]; then
  app_clients=$ANAS_IDENTITY_APP_CLIENTS
fi
if [ -n "$app_clients" ]; then
  IFS=, read -ra apps <<< "$app_clients"
  for name in "${apps[@]}"; do
    add_to_group "APP_$name" "$SAMBA_DC_APP_ALL_NAME"
  done
fi

if [ "$SAMBA_DC_CREATE_STRUCTURE" == "true" ]; then
  create_ou "OU=Servers" "$SAMBA_DC_BASE_DN" "Servers"
  create_ou "OU=Graveyard" "$SAMBA_DC_BASE_DN" "Graveyard"
  remove_from_group "Administrators" "$SAMBA_DC_ADMIN_GROUP_NAME"
  add_to_group "Administrators" "Unix Admins"
  net rpc rights grant "$SAMBA_DC_WORKGROUP\\Unix Admins" SeDiskOperatorPrivilege -U "$SAMBA_DC_ADMINISTRATOR_NAME%$SAMBA_DC_ADMINISTRATOR_PASSWORD"
fi

# deal with admin
if [ ! -z "$SAMBA_DC_ADMIN_NAME" ]; then
  echo "Deal with admin"
  # Located by account name rather than by DN: a deployment provisioned before
  # the account moved into OU=People still has it somewhere else, and that has
  # to be recognised as the same account instead of a missing one.
  admin_dn=$( get_attribute_dn "sAMAccountName=$SAMBA_DC_ADMIN_NAME" dn )
  if [ -z "$admin_dn" ]; then
    echo "Create $SAMBA_DC_ADMIN_DN"
    samba-tool user add "$SAMBA_DC_ADMIN_NAME" "$SAMBA_DC_ADMIN_PASSWORD" \
      --userou="$SAMBA_DC_BASE_USERS_DN_PREFIX" \
      --mail-address="$SAMBA_DC_ADMIN_MAIL"
    samba-tool user rename $SAMBA_DC_ADMIN_NAME --display-name=$SAMBA_DC_ADMIN_DISPLAY_NAME
  elif [ "$admin_dn" != "$SAMBA_DC_ADMIN_DN" ]; then
    echo "Move $admin_dn to $SAMBA_DC_BASE_USERS_DN"
    samba-tool user move "$SAMBA_DC_ADMIN_NAME" "$SAMBA_DC_BASE_USERS_DN"
  else
    echo "$SAMBA_DC_ADMIN_NAME user already exist "
  fi
  add_to_group "Domain Admins" $SAMBA_DC_ADMIN_NAME
  add_to_group "Group Policy Creator Owners" $SAMBA_DC_ADMIN_NAME 
  add_to_group "Administrators" $SAMBA_DC_ADMIN_NAME 
  add_to_group "Admins" $SAMBA_DC_ADMIN_NAME 
  if [ "$SAMBA_DC_CREATE_STRUCTURE" == "true" ]; then
    add_to_group "$SAMBA_DC_FS_ADMIN_GROUP_NAME" "$SAMBA_DC_ADMIN_NAME"
  fi
  remove_from_group "Schema Admins" $SAMBA_DC_ADMIN_NAME
  remove_from_group "Enterprise Admins" $SAMBA_DC_ADMIN_NAME
fi

# Applications use a normal directory account for LDAP search. Domain users can
# read the attributes consumed by the bundled applications; this account is not
# added to any administrative group.
if ! samba-tool user show "$SAMBA_DC_LDAP_BIND_NAME" >/dev/null 2>&1; then
  echo "Create LDAP bind service account $SAMBA_DC_LDAP_BIND_NAME"
  samba-tool user add "$SAMBA_DC_LDAP_BIND_NAME" "$SAMBA_DC_LDAP_BIND_PASSWORD" \
    --userou="OU=Service Accounts"
fi
samba-tool user setexpiry "$SAMBA_DC_LDAP_BIND_NAME" --noexpiry

# Password-capable applications share a dedicated account with only the
# inherited Reset Password extended right on ordinary users in OU=People. It
# cannot create/delete users or manage privileged and service-account OUs.
if ! samba-tool user show "$SAMBA_DC_PASSWORD_BIND_NAME" >/dev/null 2>&1; then
  echo "Create password service account $SAMBA_DC_PASSWORD_BIND_NAME"
  samba-tool user add "$SAMBA_DC_PASSWORD_BIND_NAME" "$SAMBA_DC_PASSWORD_BIND_PASSWORD" \
    --userou="OU=Service Accounts"
fi
samba-tool user setexpiry "$SAMBA_DC_PASSWORD_BIND_NAME" --noexpiry
password_bind_sid=$(samba-tool user show "$SAMBA_DC_PASSWORD_BIND_NAME" | sed -n 's/^objectSid: //p')
reset_password_guid="00299570-246d-11d0-a768-00aa006e0529"
reset_password_ace="(OA;CI;CR;$reset_password_guid;;$password_bind_sid)"
if ! samba-tool dsacl get --objectdn="$SAMBA_DC_BASE_USERS_DN" | grep -Fq "$reset_password_ace"; then
  samba-tool dsacl set --objectdn="$SAMBA_DC_BASE_USERS_DN" --sddl="$reset_password_ace"
fi

# The directory worker can write anchors and system-managed primary mail only.
# Anchors cover business user and group OUs; mail covers only personnel. It cannot create/delete entries, reset
# passwords, or write any other attribute.
if ! samba-tool user show "$SAMBA_DC_ANCHOR_BIND_NAME" >/dev/null 2>&1; then
  echo "Create identity anchor service account $SAMBA_DC_ANCHOR_BIND_NAME"
  samba-tool user add "$SAMBA_DC_ANCHOR_BIND_NAME" "$SAMBA_DC_ANCHOR_BIND_PASSWORD" \
    --userou="OU=Service Accounts"
fi
samba-tool user setexpiry "$SAMBA_DC_ANCHOR_BIND_NAME" --noexpiry
anchor_bind_sid=$(samba-tool user show "$SAMBA_DC_ANCHOR_BIND_NAME" | sed -n 's/^objectSid: //p')
binary_anchor_attribute_guid="23773dc2-b63a-11d2-90e1-00c04fd91ab1"
printable_anchor_attribute_guid="db3786ae-3261-4d44-a2a1-588bfe3e41c5"
legacy_printable_anchor_attribute_guid="7108c5a7-2290-45e0-9eba-eef087be58e3"
for attribute_guid in "$binary_anchor_attribute_guid" "$printable_anchor_attribute_guid"; do
  anchor_write_ace="(OA;CI;WP;$attribute_guid;;$anchor_bind_sid)"
  for anchor_base in "$SAMBA_DC_BASE_USERS_DN" "$SAMBA_DC_BASE_GROUPS_DN"; do
    if ! samba-tool dsacl get --objectdn="$anchor_base" | grep -Fq "$anchor_write_ace"; then
      samba-tool dsacl set --objectdn="$anchor_base" --sddl="$anchor_write_ace"
    fi
  done
done
# Standard AD mail schemaIDGUID, verified against the Samba schema. Mail writes
# are restricted to personnel; groups and service-account OUs are excluded.
mail_attribute_guid="bf967961-0de6-11d0-a285-00aa003049e2"
mail_write_ace="(OA;CI;WP;$mail_attribute_guid;;$anchor_bind_sid)"
if ! samba-tool dsacl get --objectdn="$SAMBA_DC_BASE_USERS_DN" | grep -Fq "$mail_write_ace"; then
  samba-tool dsacl set --objectdn="$SAMBA_DC_BASE_USERS_DN" --sddl="$mail_write_ace"
fi
if [ -n "$SAMBA_DC_ADMIN_NAME" ]; then
  admin_mail_write_ace="(OA;;WP;$mail_attribute_guid;;$anchor_bind_sid)"
  if ! samba-tool dsacl get --objectdn="$SAMBA_DC_ADMIN_DN" | grep -Fq "$admin_mail_write_ace"; then
    samba-tool dsacl set --objectdn="$SAMBA_DC_ADMIN_DN" --sddl="$admin_mail_write_ace"
  fi
fi
# The pre-PEN printable attribute is retained only as a defunct schema history
# object.  Its object-specific write ACE no longer grants a useful operation
# and must not survive the migration to the replacement schemaIDGUID.
legacy_anchor_write_ace="(OA;CI;WP;$legacy_printable_anchor_attribute_guid;;$anchor_bind_sid)"
for anchor_base in "$SAMBA_DC_BASE_USERS_DN" "$SAMBA_DC_BASE_GROUPS_DN"; do
  if samba-tool dsacl get --objectdn="$anchor_base" | grep -Fq "$legacy_anchor_write_ace"; then
    samba-tool dsacl delete --objectdn="$anchor_base" --sddl="$legacy_anchor_write_ace"
  fi
done

# The right above is inherited by everything in OU=People, and the admin account
# now lives there too. Without this the password service account could reset the
# domain administrator's password, and its credentials sit in the configuration
# of every application that offers a password-change form. An explicit ACE on
# the object wins over the inherited one, so the admin is carved back out.
if [ ! -z "$SAMBA_DC_ADMIN_NAME" ]; then
  deny_reset_ace="(OD;;CR;$reset_password_guid;;$password_bind_sid)"
  if ! samba-tool dsacl get --objectdn="$SAMBA_DC_ADMIN_DN" | grep -Fq "$deny_reset_ace"; then
    echo "Deny $SAMBA_DC_PASSWORD_BIND_NAME the Reset Password right on $SAMBA_DC_ADMIN_NAME"
    samba-tool dsacl set --objectdn="$SAMBA_DC_ADMIN_DN" --sddl="$deny_reset_ace"
  fi
fi

# samba password rule
echo "Apply default user password rule"
if [ "$SAMBA_DC_USER_COMPLEX_PASS" == "true" ]; then
  user_complexity=on
else
  user_complexity=off
fi
# One native command applies the same eight settings. Repeated Python/Samba
# startup is costly during recovery and exposes intermediate policy states.
samba-tool domain passwordsettings set \
  --min-pwd-age="$SAMBA_DC_USER_MIN_PASS_AGE" \
  --max-pwd-age="$SAMBA_DC_USER_MAX_PASS_AGE" \
  --min-pwd-length="$SAMBA_DC_USER_MIN_PASS_LENGTH" \
  --history-length="$SAMBA_DC_USER_PASSWORD_HISTORY" \
  --account-lockout-threshold="$SAMBA_DC_USER_LOCKOUT_THRESHOLD" \
  --account-lockout-duration="$SAMBA_DC_USER_LOCKOUT_DURATION" \
  --reset-account-lockout-after="$SAMBA_DC_USER_LOCKOUT_RESET_AFTER" \
  --complexity="$user_complexity"

# Separate policy object for privileged accounts.
if [ "$SAMBA_DC_ADMIN_COMPLEX_PASS" = "true" ]; then
  admin_complexity=on
else
  admin_complexity=off
fi
if samba-tool domain passwordsettings pso list | grep -Eq '\|[[:space:]]*pso_privileged[[:space:]]*$'; then
  samba-tool domain passwordsettings pso set "pso_privileged" \
    --min-pwd-length="$SAMBA_DC_ADMIN_MIN_PASS_LENGTH" \
    --complexity="$admin_complexity" \
    --history-length="$SAMBA_DC_ADMIN_PASSWORD_HISTORY" \
    --min-pwd-age="$SAMBA_DC_ADMIN_MIN_PASS_AGE" \
    --max-pwd-age="$SAMBA_DC_ADMIN_MAX_PASS_AGE" \
    --account-lockout-threshold="$SAMBA_DC_ADMIN_LOCKOUT_THRESHOLD" \
    --account-lockout-duration="$SAMBA_DC_ADMIN_LOCKOUT_DURATION" \
    --reset-account-lockout-after="$SAMBA_DC_ADMIN_LOCKOUT_RESET_AFTER"
else
  samba-tool domain passwordsettings pso create "pso_privileged" 1 \
    --min-pwd-length="$SAMBA_DC_ADMIN_MIN_PASS_LENGTH" \
    --complexity="$admin_complexity" \
    --history-length="$SAMBA_DC_ADMIN_PASSWORD_HISTORY" \
    --min-pwd-age="$SAMBA_DC_ADMIN_MIN_PASS_AGE" \
    --max-pwd-age="$SAMBA_DC_ADMIN_MAX_PASS_AGE" \
    --account-lockout-threshold="$SAMBA_DC_ADMIN_LOCKOUT_THRESHOLD" \
    --account-lockout-duration="$SAMBA_DC_ADMIN_LOCKOUT_DURATION" \
    --reset-account-lockout-after="$SAMBA_DC_ADMIN_LOCKOUT_RESET_AFTER"
fi
samba-tool domain passwordsettings pso apply "pso_privileged" "$SAMBA_DC_ADMINISTRATOR_NAME" || true
samba-tool domain passwordsettings pso apply "pso_privileged" "$SAMBA_DC_ADMIN_GROUP_NAME" || true

# change dsheuristics to allow user modify password
samba-tool forest directory_service dsheuristics 000000001

echo "The structure has been set up."
touch /run/anas-structure.ready
