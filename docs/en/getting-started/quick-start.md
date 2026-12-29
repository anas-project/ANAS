# First deployment

## First deployment in the console

When creating a workspace, enter its path and select “Check the directory”. Continue after the check passes and you acknowledge any warnings. Check again if you change the path.

A new workspace fetches the Module catalog when needed. Select applications and continue, then enter the application base domain in global settings. Choose an internal domain (internal CA) or public domain (ACME). Internal domains need local DNS and client trust in the internal CA. For ACME, set the DNS provider and its credentials. The Samba AD DNS domain inherits the application base domain unless overridden. Domains lock after the first deployment.

The selection page checks required Modules and providers. Each settings tab checks common formats and ranges for values you enter. This browser remembers module choices per workspace. Re-enter unsaved settings and credentials after a reload or close. Reselect modules if the configuration version changes or a selected module is unavailable. Fill in the initially blank application domain and administrator email before confirmation. The review starts with the number of missing required items and lists them for all selected Modules. Select an item to complete it. The review shows “Configuration is ready” when nothing is missing. It lists each configured setting with its value and marks values that are still defaults. Credentials are not shown. Selecting “Replace” on a stored credential and leaving it blank keeps the stored value and is not counted as a change. Select “Confirm settings and deploy” to validate and save settings, update the module lock, generate a plan and apply it automatically. After saving, the console restarts once to enable its HTTPS address and then resumes. Keep the tab open. If the workspace was already deployed and its certificate is ready, the page moves straight to the DNS step after the restart. The new settings are then saved but not deployed: create the administrator, sign in and continue on the Deployment page. If the console does not return within about 90 seconds, the page stops waiting and offers Reload. After deployment, point both the management hostname and its wildcard (e.g. `anas.home.example.test` and `*.home.example.test`) to the NAS LAN IP on your router or local DNS server. Refreshing HTTP during enrollment shows DNS instructions. Confirm to open HTTPS and run `sudo anas console token` on the NAS if prompted for recovery. After you enter the token on that HTTPS address, administrator creation opens without another DNS confirmation. The hosts file has no wildcard support. Add an entry per hostname such as `192.168.1.20 anas.home.example.test` using your own IP and hostname without a port. Wait for the client and router DNS caches to expire after changing the records. Test the full HTTPS address in a new tab. When the enrollment page opens, return to the original tab and confirm access to create the administrator. This administrator has no user name and signs in with the password only. The password needs at least 8 characters and at most 1024 bytes, with no other format rules. Check failed jobs before retrying. Guarded changes still need separate confirmation.

Gopeed defaults to 8 users, 2 concurrent users, a 1.25 GiB total memory budget, 100 GiB storage per user and 8 MiB/s aggregate file retrieval. Adjust these limits in advanced settings. During setup on a LAN console running as root with host actions enabled, Gopeed uses `local_posix`. Final confirmation configures the workspace service grant, HTTPS origin and credential directory. Keep the tab open during any restart. Setup resumes automatically. Lego issues the certificate during deployment. Ensure the container can resolve and reach `anas.<application-base-domain>`.

When creating a standalone domain, selecting Mail enables the Samba mail directory. The mail domain defaults to the Samba AD domain. Review the limits before saving. Each user can have 2 additional mailboxes and 10 aliases. Each mailbox has 2 GiB of storage. The sending limit is 30 messages per minute. You can override the policy in advanced Samba settings. Automatic setup requires a workspace with no deployment history and empty `data` and `userdata` directories. The empty baseline cannot restore data. If you have existing data or are joining a domain, follow the migration procedure to pause writes and verify a full snapshot.

When global dynamic DNS updates are enabled, choose a DNS provider and supply its credentials in global settings even for an internal domain. DDNS Updater with Cloudflare also needs the zone ID on its own settings page.

During the first deployment Incus shows “Host must be prepared first” and cannot be selected. It connects to Incus on this host, and the Host page that installs it opens only after the first deployment. Finish the first deployment, install, configure and enroll Incus on the Host page, then enable it on the Modules page. A host that is already enrolled can be selected directly.

The following steps cover terminal setup.

## 1. Prepare an external configuration

Create `anas.yml` outside the workspace, select the required modules, and set at least the domain,
administrator email, timezone, and credentials. Use the repository's
[`config.example.yml`](https://github.com/anas-project/ANAS/blob/master/config.example.yml) as a starting point:

```yaml
module_source: cn

modules:
  traefik: {}
  lego:
    config:
      dns_provider: cloudflare

global:
  base_domain: nas.example.com
  email: admin@example.com
  timezone: Asia/Singapore

secrets:
  cloudflare_dns_api_token: replace-me
```

Never commit real passwords or API tokens.

## 2. Initialize and import

```bash
anas init /srv/anas --config ./anas.yml
```

`init` creates the workspace and writes a normalized copy to the managed
`/srv/anas/config.yml`; it never modifies the external `anas.yml`. When `module_source: cn` is set
and `global.chinese_speedup` is absent, the managed configuration contains:

```yaml
module_source: official-cn
global:
  chinese_speedup: true
```

This renders as `CHINESE_SPEEDUP=true` in the container environment. An explicit
`global.chinese_speedup: false` is preserved. For an existing workspace, update it with
`anas config import ./anas.yml -w /srv/anas` instead of editing the managed file.

`init` also creates `data/`, `userdata/`, `snapshots/`, and the protected `.anas/` runtime directory.
On Btrfs, `data/` and `userdata/` are separate subvolumes.

## 3. Plan and apply

For the first deployment:

```bash
anas module update -w /srv/anas
anas plan -w /srv/anas
anas apply -w /srv/anas
```

`module update` resolves releases from the configured source, records OCI/content digests,
capability bindings, and snapshot policy in the lock, and creates the workspace Module view.
Published deployments pull fixed images directly. Only source builders enable
`global.chinese_build_speedup`, use a local `--module-root`, and add `--build`. A normal later
configuration change usually needs only:

```bash
anas apply -w /srv/anas
```

## 4. Verify

```bash
anas status -w /srv/anas
anas deployments list -w /srv/anas
```

Do not edit `.anas/` after a failure. Read the command error and container logs, then use the [troubleshooting guide](/en/operations/troubleshooting).

## Next steps

- [Configuration](/en/guide/configuration)
- [Service lifecycle](/en/guide/service-lifecycle)
- [Backup and restore](/en/guide/backup-and-restore)
- [Complete task guide](/en/guide/usage)
