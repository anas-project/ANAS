# Unreleased

## Added

- The console Deployment page can now run a rollback. Previewing the impact needs no password; after you type the workspace name to confirm, the local administrator password submits it, and a wrong or canceled password can be retried. When signed in through the identity service you enter no password, but must have authenticated there within five minutes. Scripts that execute a rollback through the API must now request a proof for the `deployment.rollback` action and send it as `step_up_proof`; without it the API returns 428. The `anas rollback` command is unchanged.

- `identity.iam.oidc_provider` and `identity.iam.saml_provider` select the IAM per protocol, while `identity.iam.provider` still selects one for both; an IAM may now offer only OIDC or only SAML. The lock and plan output record the IAM per protocol, and the console selection page understands the split.

- The console can now open the web interface of more Modules: LAM, LLNG (sign-in portal and Manager), the user portal, Mail, the Collabora admin page, DDNS Updater, Gopeed, Hermes, NetBird and Bookkeeping. Existing workspaces show the links after updating these Modules and deploying again.

## Changed

- The console no longer opens the jobs drawer by itself after creating a job; it shows a short notice instead. Select **Jobs** in the top bar to follow progress. The drawer closes when you change pages.

- Each row of the Modules list can now enable or disable its Module. **Update selected Modules** first lists the Modules it covers and asks for confirmation instead of creating the job at once.

- The Deployment page and related messages now use plain, consistent wording in all eight languages instead of mixing in internal terms such as “typed” and `apply`; the button now reads **Confirm and apply**.

- A console page left open while `anasd` is updated now asks for a reload instead of running the old page indefinitely. This takes effect from the first update after this version.

## Fixed

- The Module detail page opens faster. The console now checks the containers of all Modules at the same time instead of one by one, and reuses the Module catalog for five minutes, so a newly published release can appear up to five minutes later. Updating a Module still reads the latest catalog.

- Filtering the audit page by actor or action now matches text anywhere and ignores case. Previously an action matched only from its beginning and was case-sensitive.

- Running `anas status`, `deployments`, `issues` or `plan` in a terminal no longer creates a terminal command job or audit records in the console. All other commands are still recorded.

- A deployment that was never active, for example because it failed or was not applied, can no longer be a rollback target. The console, the API and `anas rollback` refuse it with `rollback_target_not_activated` and say why. A deployment that was in effect before and whose last rollback failed can still be chosen again.

- Applying a plan more than 15 minutes after it was generated now returns `plan_expired` from the API instead of the error for a changed plan. Scripts that call the API directly need to handle the new code.

- When two dynamic DNS Modules manage the same domain, the warning now states that they overwrite each other's records and that you should enable only one, or have them manage different domains. The earlier wording understated the effect.

- While a deployment is being applied, the anasd log no longer shows `HTTP publication paused: context deadline exceeded`; it now says that it is waiting for another workspace operation and that published routes stay as they are.

- Failure notices in the console no longer stay in the bottom-right corner covering buttons such as **Save and plan**. After a few seconds they move to the top of the page, where the reason stays until dismissed.

- Fixed console job progress showing 99% and then falling back. A running job now shows its current step, such as “Start module 3/12”, and the percentage once it has ended.

- When a deployment plan's confirmation is older than 15 minutes, the console now says that it has expired, before asking for the password, instead of saying that the configuration or plan changed.

- Fixed MeshCentral sign-in staying disabled and its container staying unhealthy after a deployment recreated PostgreSQL and LLNG. MeshCentral now keeps retrying and recovers once LLNG is ready, without a manual restart.

- **Preview rollback impact** on the Deployment page now shows the impact in a dialog instead of at the bottom of the page. Review it, type the workspace name and select **Roll back deployment** in the same dialog. Dialogs that ask for the password again now state the action and its target: the deployment to roll back to and the one in effect, the plan digest and number of affected Modules when applying, or the local administrator whose credential is revealed.

- Fixed `anas config set` and `sudo anas apply` failing with `invalid Gopeed Hook configuration or binding` when Gopeed is selected; they now deploy as the workspace owner, like the console. Restarting or starting Modules that include Gopeed, and rolling back, work the same way and no longer stop containers only to fail to start them as root. If the workspace belongs to root or its owner cannot use Docker, the reason is given before any container changes. When one of these commands needs confirmation it no longer prompts and requires `-y`.

- Fixed disabling a Module in the console erasing its saved settings. Settings and secrets are now kept, so a plan can be generated right after re-enabling it; while disabled they are not validated and do not affect other Modules. A disabled Module can also be re-enabled before applying. If an enabled Module still needs it, disabling now fails with the reason instead of reporting success while it keeps running. Settings of Modules disabled before this update are already gone and must be entered again.

- Generating a deployment plan in the console no longer asks for the password; it is requested after you confirm applying. Reviewing a plan for more than five minutes no longer forces a new one: the confirmation is valid for 15 minutes, and a wrong or canceled password keeps the plan. Every apply still requires re-authentication. The plan endpoint no longer accepts `step_up_proof`; scripts calling the API should request the proof after planning and send it only with apply.

- A manually stopped Module is no longer started again by a later deployment or rollback; it stays stopped until it is started or restarted. The job and the CLI list the skipped Modules, and the next start uses the new configuration. If another Module depends on the stopped one, applying is refused first and says which Module to start. Modules stopped before this update have no record and must be stopped once more.

- Fixed the deployment history showing “Failed” for deployments that had been in effect and were later replaced; they now show “Previous”. Only these offer a rollback preview; failed and unapplied deployments no longer do. “Last deployment” on the overview now prefers the deployment in effect over a newer unapplied one.

- Fixed a replaced deployment keeping its “maintenance requires qualification” failure after PostgreSQL maintenance succeeded; the CLI and API no longer report it as failed. The record is still kept when maintenance fails or is interrupted, so that the older version cannot start. Existing leftover records are cleared by the next successful deployment.

- When containers keep restarting or are unhealthy as a deployment is activated, the console job and the CLI now show a warning naming the affected Modules instead of reporting success without comment. The deployment does not fail or roll back. Identical warnings within one job are shown once.

- With Cloudflare, DDNS Updater's zone ID is now marked required on the settings page, listed as missing on the first-deployment review page, and checked by `anas plan`, instead of failing the deployment with `calculate_failed`. When the DNS provider settings are incomplete, the console says which one is missing.

- During the first deployment, Incus shows “Host must be prepared first” and cannot be selected until Incus is ready on the host, instead of failing during deployment. Planning makes the same check and points to the Host page.

- Fixed a failed first deployment with Mail blocking its own retry with “Mail setup requires a fresh, empty workspace”. Leftover empty directories and deployment records no longer have to be deleted by hand, and the failed attempt stays in the deployment history. A deployment that failed while starting is retried on the data it already wrote. Existing data of unknown origin is still refused and never deleted.

- Fixed a first deployment that failed after PostgreSQL was ready being refused on every retry with `postgres_restore_required`. A workspace that was never deployed successfully now reuses the database its failed deployment wrote, provided PostgreSQL has the same major version and is no older. Workspaces deployed before, or with data of unknown origin, are still refused, and the console now explains the reason and the next step.

- Fixed workspaces with both Gopeed and PostgreSQL being unable to deploy a changed setting that affects PostgreSQL, such as the time zone, and showing only `postgres_recovery_coverage_incomplete`. The snapshot check before a deployment no longer needs root and still refuses a data directory that a snapshot cannot fully capture. When the required snapshot cannot be taken, the console now explains the reason and the next step.

- Changing only the global time zone or the Traefik port, or only adding, removing, upgrading or configuring `oauth2_proxy`, no longer takes a data recovery point or saves images in workspaces with PostgreSQL, so these changes can also be applied without Btrfs snapshots. Containers whose configuration is affected are still recreated, which can include PostgreSQL. Protection is unchanged when PostgreSQL's version, image or any other deployed setting changes. The deployment plan now says beforehand whether applying will stop all Modules and create a recovery point. It says this may happen when a Module that PostgreSQL depends on, such as Traefik, or one that can supply other variables to it, is added, removed, upgraded or has a changed setting.

- Fixed the bootstrap session expiring during a long first deployment. The session is now extended while a Module update or deployment runs and lasts about 30 minutes after it ends; the limit of 2 hours from entering the token is unchanged. The session time in the top bar reflects the extension. Failure notices left over from the previous session no longer appear after signing in again.

- Fixed deployments with Gopeed failing with `temp_preflight_failed`. Modules that declare root-owned temporary directories, such as Collabora, can now be deployed together with Gopeed for the first time, and Gopeed can be added to an existing deployment. A deployment containing Gopeed still runs as the workspace owner, and now also keeps the permissions needed to change file ownership and to read and write root-owned files.

- Fixed deploying, starting or restarting Collabora from the console failing with “does not point to its registered directory”. The console now mounts the registered temporary directory into the container instead of the deployment package directory. Deployments run directly from the command line were not affected.

- Failed jobs in the console now show why calculating settings, checking temporary directories or checking a starting Module's credentials failed, for example which setting a Module is missing or which credential did not pass, instead of only an error code. Known secret values are redacted, and container and command output is still not shown.

- Fixed the console and `anas config set` still accepting changes to the application base domain and other locked parameters after a successful first deployment, only to fail at apply. The lock now follows the active deployment, so existing workspaces need no redeployment. The settings page shows “Locked” with the reason. Workspaces using the automatic Mail initial values can be applied again.

- Fixed Module settings hiding inherited values during first deployment. With the global Domain DNS provider chosen but not yet saved, Lego and the other DNS Modules now show that provider as inherited instead of an empty default. Configuration API fields gain an optional `inherits_from` naming the source.

- Fixed first deployments without Gopeed leaving the console in bootstrap because it never loaded the Lego certificate. Saving the first configuration now registers the workspace certificate and `anas.<application-base-domain>`, restarts the console once and resumes deployment.

- Fixed the first-deployment page staying on “Generating plan” when the console restarted into enrollment after saving the configuration. The page now moves to the DNS step by itself, and stops waiting with a Reload button after a timeout. Entering a recovery token on the HTTPS management address opens administrator creation without another DNS confirmation. The overview no longer shows deployment status it cannot read, or outdated certificate status, during bootstrap.

- First deployment now lets you set the application base domain and choose internal or public certificates. The console stages edits in the current tab and checks all required Module fields at review. Confirmation saves the configuration, updates Modules and generates a plan.

- Improve the first-deployment pages in the console. The review highlights missing items with links to complete them. The selected Module count matches the listed names, blank credential inputs no longer count as changes, and job types and common progress steps follow the interface language. Rechecking the server keeps the workspace path you entered.

- The console now uses the same Module names in the Module list, detail page and job log as on the selection page. The first-deployment review shows setting values and marks defaults, and the create-administrator page explains that there is no user name and states the password rules. Inherited settings show the value the server provides, and the backup location text gives the steps to follow.

- The console Module list now has an “Open” button. The detail page shows entry points as labelled links with their host names, and dependencies by name with links to their detail pages. Start, stop, disable and refresh use one button style, with danger colours for stop and disable. The Module lifecycle panel uses Module names and plainer help, “Container activity log” is now “Container status”, and the detail page appears once all of its content is ready.

- Improved the console operations pages. The audit table no longer squeezes the result column into vertical text; known events, actors and results show localized names with the raw identifier kept, and details drop empty fields and only count redacted ones. With a public certificate the internal CA download and install guide are no longer offered, and the access page lists the domain and LAN addresses first and folds the rest. The host page has a heading and says up front when Incus is not enabled. Deployment, backup, host and network descriptions use plain wording, and the re-authentication prompt consistently says “local administrator”.

- New passwords for the console local administrator need at least 8 characters and at most 1024 bytes, with no other format rules. Existing shorter passwords can still sign in.

- Fixed the audit result filter missing records shown under the same result. Choosing “Success”, for example, now includes successful jobs. The audit API accepts a repeated `outcome` parameter.

- After upgrading a console that already has its local administrator, the installer no longer suggests a one-time token. It tells you to sign in as usual and shows the configured port and the management address when known.

- Give unavailable credential authorities a timed startup window instead of exhausting fast probes too early; preserve short retries for missing credentials and cancellation handling.

- Recognize Perl `.t` traceability markers and implementation digests for native LLNG policy-revocation tests.

- Include inherited Module artifacts in backups without PostgreSQL so an empty-workspace restore can start after repeated deployments.
