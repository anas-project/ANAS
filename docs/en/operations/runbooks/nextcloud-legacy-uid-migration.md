---
doc_type: runbook
status: current
created: 2026-10-23
updated: 2026-10-23
---

# Migrate a legacy Nextcloud LDAP UID to the directory UUID

Use this procedure when an existing LDAP account still has its old username as its internal UID, while OIDC `sub` already contains the directory identity UUID. The directory login name and display name remain unchanged. The Nextcloud internal UID becomes the directory UUID, retaining the same directory object's files and permissions.

中文版：[将 Nextcloud 旧 LDAP 用户 UID 迁移到目录 UUID](/operations/runbooks/nextcloud-legacy-uid-migration)

The executed baseline is Nextcloud `34.0.2`, `user_oidc 8.11.0`, PostgreSQL, one LDAP account, and data without server-side file encryption. Inspect other versions, databases, and plugin combinations before writing. There is no general automatic migration tool; review each one-off script against the target instance.

## 1 Confirm that migration is needed

Read the same person's identity from the directory, IAM provider, and Nextcloud:

| Item | Value to establish before migration |
| --- | --- |
| Directory object | Current login name, DN, and immutable `anasIdentityAnchor`, or the configured anchor attribute |
| IAM | The current IAM provider field that carries the directory user anchor (the OIDC `sub` for LLNG) equals the anchor |
| OIDC | The current client's `sub` comes from the anchor; Nextcloud maps its UID from `sub` |
| Nextcloud | `ldap_user_mapping.directory_uuid` equals that anchor, `owncloud_name` is the old internal UID, and the account backend is LDAP |

Changing `ldapExpertUsernameAttr` does not rewrite existing `owncloud_name` values, so a configuration apply cannot complete the old UID migration. If `owncloud_name` already equals the anchor, use §6 to verify storage, directories, and ownership rather than repeating writes. If the target UID, `home::<anchor>` storage, or UUID home directory conflicts, investigate duplicate provisioning or a partial migration before merging anything. Missing or duplicate anchors, mismatched directory objects, and local recovery accounts are outside this procedure.

This is a high-complexity operation: application tables and filesystem paths jointly reference the UID. Confirm the exact host, workspace, account, maintenance window, and recovery scope before writing. Reuse an existing explicit confirmation when its scope has not changed.

## 2 Collect fresh parameters and baselines on each host

Record the SSH target, workspace, Nextcloud and cron containers, database container and database name, database schema, table prefix, old UID, target anchor, host data mount, `instanceid`, and private backup directory. **Read storage numbers, file IDs, UUIDs, paths, and affected row counts from the target host.**

These commands are read-only. Set variables to the actual instance values first; `www-data` is the account in the verified image:

```bash
docker inspect --format '{{.Image}}' "$NC_CONTAINER"
docker exec --user www-data "$NC_CONTAINER" php occ status --output=json
docker exec --user www-data "$NC_CONTAINER" php occ user:info "$OLD_UID" --output=json
docker exec --user www-data "$NC_CONTAINER" php occ config:system:get instanceid
```

Record the user's display name, email, groups, administrator status, quota, first-seen time, and used capacity. Export a file manifest containing content SHA-256, owner, group, mode, size, and modification time. Also record the home storage `numeric_id`, a digest of its complete filecache rows, and the IDs/URIs of existing calendars and personal address books. Database/configuration backups contain credentials and need private storage. Keep passwords, tokens, and complete container environments out of ordinary baseline reports and logs.

Audit text columns in the target schema for exact UID values, path segments, and structured references in JSON, principals, and system contacts. Include retained data from disabled plugins. If encryption, external storage, federated shares, or additional plugins introduce references without a migration plan, resolve that design and its confirmation first.

## 3 Stop writes and create backups

Enable maintenance, stop this Nextcloud instance's cron and other identified writers, and confirm that active editing and requests have finished. Maintenance mode alone does not establish that every background process has stopped writing.

```bash
docker exec --user www-data "$NC_CONTAINER" php occ maintenance:mode --on
docker stop -t 30 "$CRON_CONTAINER"
```

From the same quiescent state, back up the entire Nextcloud database, `config/`, the full old home directory, and the user's avatar and Office configuration directories. Typical locations are `data/<OLD_UID>`, `data/appdata_<instanceid>/avatar/<OLD_UID>`, and `data/appdata_<instanceid>/richdocuments/userconfig/<OLD_UID>`. Use the actual mounts and directory audit.

Use mode 0700 for backup directories and 0600 for files. Preserve numeric ownership and modes in filesystem archives. Save SHA-256 values for database and filesystem archives, the original manifest, and the actual migration script; verify that the database archive is readable. Archive validation does not demonstrate a full restore. Before recovery, also check backup availability, capacity, and the original database roles.

## 4 Build the exact update list for this instance

Use the configured table prefix. These are observed reference categories, not a substitute for auditing the whole database and its plugins:

| Reference | Typical data and treatment |
| --- | --- |
| Account ownership | `ldap_user_mapping.owncloud_name`, `accounts.uid`, `accounts_data.uid`, and `preferences.userid`; update the UID while retaining email, display name, LDAP DN, and anchor |
| Permissions and status | **User member fields** in LDAP/local groups, circle members, two-factor records, notifications, and user status; retain group identifiers |
| Files and history | User IDs in mounts, trash owner/deleter fields, activity user fields and JSON user keys, and existing share owner/user-recipient references |
| Storage and paths | Change `storages.id` from `home::<OLD_UID>` to `home::<ANCHOR>`, retaining `numeric_id`; update mount paths and necessary appdata filecache paths |
| DAV | Change calendar/address-book `principals/users/<OLD_UID>` references, retaining collection IDs, URIs, and contents |
| System contact | Use native `OCA\DAV\CardDAV\SyncService` to create/update the new system card and remove the old one; leave personal contacts intact |

Retain home storage filecache rows and file IDs rather than importing or scanning a second copy. In the executed baseline, the `user_ldap.uid` preference stores the LDAP login label; do not replace it solely because it equals the old UID. Likewise, never globally replace `admin`: it may be a group name, part of an email address, a filename, or ordinary content.

Path changes also require matching hashes. In the verified version, `mount_point_hash` uses `hash('xxh128', path)` and `filecache.path_hash` uses `md5(path)`. Both may have 32 characters, so length does not identify the algorithm. Check the target's `lib/private/Files/Config/UserMountCache.php`, `lib/private/Files/Cache/Cache.php`, and existing rows before generating new values.

## 5 Rehearse with rollback before committing

Specify each table, column, old value, target value, and expected row count, and bind values as parameters. Before the transaction, recheck the unique source LDAP mapping, absence of target identity conflicts, and matching directories/backups to prevent applying another host's inventory.

Execute the full update inside a database transaction. Check expected row counts, removal of old UID ownership references, unchanged home storage/file IDs, and unchanged unrelated users and group identities. **End the rehearsal with rollback.**

For the real operation, keep writes stopped, rename the audited home/avatar/Office directories within the same filesystem, and commit the rehearsed database changes. Filesystem renames are outside the database transaction, so record their completion explicitly. On SQL failure, confirm that the database rolled back before restoring directory names. If commit status is unknown, inspect the database and paths read-only before deciding; do not guess or rerun the migration blindly.

## 6 Resume and verify

Clear relevant LDAP caches. Load LDAP user and group backends through the target version's normal authentication initialization. Maintenance mode may leave application backends unloaded, so an empty user result in that state is not proof of migration failure. After leaving maintenance and restarting, observe startup tasks, logs, and health. Expiry of one fixed observation window does not establish startup failure and should not trigger repeated restarts.

Verify each item:

1. `loginName2UserName(anchor)` and the user manager's anchor lookup both resolve to the new UID. The backend remains LDAP; login/display names and administrator/group permissions match the baseline.
2. Home, avatar, and Office files match original content and permission manifests. Storage numbers, file IDs, capacity, calendar data, and personal address-book data are retained.
3. Use valid credentials to test the OCS user identity, an original file GET and its content SHA-256, and WebDAV/CalDAV/CardDAV. Match existing collection URIs; exclude virtual system books and scheduling inbox/outbox resources from personal collection counts.
4. Complete a real browser SSO login through the portal and open an original file. Temporary application-token API success does not replace this check. If issuing a temporary application token with the native CLI, parse the target command's actual format, revoke the token after use, and verify its removal.
5. Maintenance is off, Nextcloud is healthy, cron and other original workers are restored, and the normal login entry still selects the original OIDC provider.

Without the current user password, the operator can first verify identity resolution and APIs with a temporary token, then have the user perform browser login. Keep that check marked unexecuted. Do not assume the bootstrap password is current or reset the password for testing.

## 7 Recover and record the operation

On validation failure, retain maintenance, stop writers, and preserve the failed state. Restore the database, configuration, and every affected directory from the same backup point. Verify original manifests before removing conflicting migration directories. Reverting only the LDAP mapping row is insufficient. If writes resumed, preserve later changes first because a full database restore replaces them.

Record the target scope, image ID, versions, individual results, failures/retries, backup locations and digests, restore-test status, and browser-login status in the paired plan. Keep raw logs, JSON, and file manifests in protected evidence storage. Inspect every new host before reuse: successful fresh-install tests do not establish safe upgrades of existing accounts.
