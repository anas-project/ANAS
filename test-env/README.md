# ANAS Refactor Test Environment

Authentik was removed on 2026-10-10. Current executable fixtures use Casdoor (primary) or LLNG. Historical Authentik evidence remains in dated plans; no result is reassigned to Casdoor. Generic fixture changes here require separate real-host reruns before acceptance.

Fixtures retaining NetBird are currently blocked at render: both remaining IAM
providers reject its ordinary-user URL projection of the directory identity anchor
(`DIRKEY-R-013`). Coverage and the rejection remain in place; see the
[application catalog plan](../dev-docs/plans/app-catalog.md). Upgrade configs keep
NetBird/Eturnal and the DDNS group's existing IAM dependency on LLNG, which exists
at both release endpoints. Casdoor has a separate first-install/candidate fixture;
this does not establish its pending candidate-upgrade or Consumer session results.


This directory defines an isolated test environment for validating the Go
refactor before replacing the current launcher.

The test flow intentionally skips legacy Ruby comparison. It validates the
refactor on its own through static tests, rendering, Docker Compose validation,
image builds, and optional smoke checks.

> **Target authorization:** use a dedicated non-production host by default. A
> host carrying production services may be used only when the user or operator
> explicitly names that exact server for the current test run. Explicit target
> selection authorizes the host; it does not disable any isolation guard below.

The repository now provides the M2 read-only SSH preflight and source-packaging
contract under [`remote/`](remote/README.md), plus local aggregate tests and
individual server E2E scripts. It does not yet provide the M3 single command
that transfers a package, provisions an isolated target, runs a selected suite,
collects reports, and cleans up. The target workflow and implementation milestones are defined in the
[document-driven test automation requirements](../dev-docs/requirements/document-driven-test-automation.md)
and [plan](../dev-docs/plans/document-driven-test-automation.md). Until that runner
exists, do not describe the manual server scripts as one-click remote testing.

## Mandatory isolation boundary

Every test that creates or removes containers needs its own workspace,
`container_prefix`, `network_prefix`, and port range. The runner derives the
Compose project as `<CONTAINER_PREFIX><module>` and refuses a mutating Compose
operation when containers with that project name report a different workspace
in `com.docker.compose.project.working_dir`.

Server E2Es additionally source `server-require-isolated-docker.sh`. They accept
only an explicitly named ANAS test Unix socket whose daemon reports a test-scoped
`DockerRootDir`; the default Docker socket and a test-named symlink to the
production data root are rejected. `server-isolated-docker.sh` also starts a
dedicated containerd inside the same network namespace; starting only dockerd in
the namespace is insufficient because host-network containers inherit the
containerd/shim network namespace. Concurrent runs need distinct Docker and
containerd sockets/data roots/units, workspaces, prefixes, and ports. Cleanup
must use the current run's Compose project or labels; global Docker prune and
generic `anas_` prefix cleanup are forbidden.

Run the deterministic guards with:

```sh
./test-env/scripts/test-compose-project-isolation.sh
./test-env/scripts/test-server-docker-isolation.sh
sh ./test-env/scripts/test-container-config.sh
```

The last test also enforces the persistence rule: durable data uses explicit
workspace `data` bind mounts, and images must not create anonymous volumes for
uncovered paths.

## Layout

```text
test-env/
  cases/      Machine-readable test cases and generated review catalogs.
  configs/    Test matrix configs.
  remote/     SSH target, helper and preflight examples plus setup instructions.
  scripts/    Repeatable test commands.
  upgrades/   Historical module lock fixtures for upgrade validation.
  reports/    Generated logs and command output.
```

`reports/go.mod` makes generated evidence a separate Go module. Historical
source snapshots in this ignored directory stay available at their original
paths and are excluded from the application's `go test ./...` package scan.
Current test programs belong under `helpers/`, `fixtures/`, or `scripts/`.

### Mail native receiving migration fixtures (T015/T116)

The schema40 Union migration selector uses a historical source fixture. It seeds
the actual schema37 route state, runs the real migrations through schema40, and
requires the resulting activation gate to remain `legacy-unverified` with
source-chain, public-path and publication confirmation all false. It then records
the controlled deployed source/domain binding needed for ordinary source
operations. This fixture does not create a newly activated source or establish a
real public delivery path.

The existing withdrawal and transfer fixture entry points keep their original
initializers. Only
`TestPostgreSQLNativeReceivingUnionMigrationCASAndRecovery` selects the historical
initializer; the already completed history-migration function and the original
Union CAS/recovery assertions are unchanged. The isolated owner removes the
dedicated database and role after the test and checks the complete inventory;
the fixture must not reuse older row-deletion cleanup across newer restrictive
foreign keys. Reuse an existing passing selector's evidence when only the other
selector requires a repair and retest. A private Store test result does not prove
the full AD, Mail/Portal, Roundcube or accepted-message transfer flow.

### Mail configuration verification (T122)

The Mail configuration-verification runner preserves the already validated
fixture `entry_ip` as `ANAS_RUNTIME_ENTRY_IP` for both Core commands and its
Full Console process. The fixture filters inherited `ANAS_*` variables; losing
this one would change the rendered PostgreSQL environment during an otherwise
unchanged apply and correctly trigger Core's recovery-point protection. Keep
that protection and the runner's original apply/restore assertions intact.

The guest evidence validator accepts the explicit RFC3339 offsets returned by
the Mail API's Go `time.Time` fields, including `+08:00`, as well as browser `Z`
timestamps. It compares exact UTC instants with up to nine fractional digits;
normalizing an offset does not extend the original run, request or admission
window. Naive dates, invalid calendar values, malformed or out-of-range offsets,
non-finite values and excess fractional digits are refused. Database and browser
history content comparisons retain their original assertions. Run only the new
timestamp regression with:

```bash
python3 test-env/scripts/mail-verification-checks-timestamp-contract-test.py
```

This regression uses the original failing API timestamp strings and controlled
response records. It performs no runtime operation and does not turn the retained
failed U result into a pass. A successor still needs a newly bound runner, its
own complete U case, normal closure and qualification.

The role-denial observer reads both rejected history responses and the ordinary
user's mailbox list through real navigation in their original browser contexts.
The two rejected page GETs also record actual response-body and request
completion. Each replacement JSON GET rejects a redirect at the response stage
before a second request and shares the original 30-second window with CDP
attachment and teardown. Request routing, certificate SPKI pinning, cookies,
roles, GET counts and the full observer budget remain unchanged. Product CSP
remains enforced; the observer does not bypass it.

The complete private export recognizes only the exact
`cui/r1/private/full/credentials/mail-cui/token` service credential as
UID/GID `65532:65532`, mode `0400`. This matches Full's service-auth delivery
contract. Every file must remain regular, private and single-linked; all other
files must be root-owned. The same read also verifies unchanged owner, group,
mode and link count alongside the original identity, size and timestamp checks.

The normal pre-stop evidence verifier applies the same credential exception
only when validating the original complete-export inventory. Its ordinary
proof, journal and staged-source readers still require root ownership and
mode `0600`. The inventory reader checks the complete fixed token path again;
each read verifies that device, inode, size, modification and change times,
owner, group, mode and link count stay stable.

The added owner selector
`Controls.test_export_accepts_only_exact_owned_service_token` in
`scripts/mail-verification-checks-owner-contract-test.py` exercises the actual
generated export policy across eight ownership, mode and link boundaries.
The added normal pre-stop selector
`GeneratedPrestopServiceTokenContract.test_exact_inventory_service_token_and_stable_private_reads`
in `scripts/mail-verification-checks-prestop-contract-test.py` has 24 boundary
subcases. It evaluates the selected helper's actual `regular` and `sha`
functions and original inventory loop with synthetic local bytes and controlled
ownership metadata. It accepts the exact service token and ordinary root
evidence, rejects use of the credential through the default reader, a root-owned
token, adjacent paths, wrong permissions, links and file types, and detects
changes to all nine metadata fields during a read. Select the reviewed helper
and its exact digest:

```bash
python3 test-env/scripts/mail-verification-checks-prestop-contract-test.py \
  --helper-source "$MAIL_CHECKS_PRESTOP_HELPER_SOURCE" \
  --sha256 "$MAIL_CHECKS_PRESTOP_HELPER_SHA256"
```

This local regression does not execute the helper's top level or open a real
service credential. The helper source and its runtime manifest still require
their actual scope bindings before normal closure.

The added browser top test
`T122 CSP denial navigation keeps browser GET completion and no redirects` in
`playwright/mail-verification-checks-observer-contract.test.mjs` has three local
HTTPS/Chromium subcases: real CSP denial with five same-context GETs, incomplete
body versus actual completion, and refusal of a redirect's second request while
retaining the original route. Set `T122_CSP_CHROME_EXECUTABLE` to the existing
Chromium executable and put `--test` and `--test-name-pattern` before the script
path to select only this new top test. A missing executable variable skips this
test and supplies no passing evidence. These targeted regressions retain the
original failed U evidence; actual U acceptance still requires its own complete
case, normal closure and qualification.

### Forgejo PostgreSQL and real IAM

`scripts/server-forgejo-postgres-upgrade-e2e.py` checks the historical upgrade
and full-data restore fixture; `scripts/server-forgejo-oidc-e2e.py` uses a test
issuer for focused upstream API and session probes.

`scripts/server-forgejo-iam-e2e.py --provider casdoor|llng` and
`playwright/forgejo-iam-native.mjs` exercise the real directory/IAM/browser path
after a successful ordinary ANAS apply. This harness is bound to the owned
finance fixture `/home/whl/anas-fj-iam-20261030`, Docker socket
`/run/anas-fj-iam-1030-docker.sock`, and netns `anas-fj-iam-1030`.
Run one Provider at a time because Samba uses the namespace's host network.
Before each apply, start `scripts/server-forgejo-iam-seed.py casdoor|llng` in
the namespace. It waits for the owned Samba container to become healthy, then
creates the marked test AD group before IAM starts. Production claim projection
requires existing groups and does not create them. The denied test user belongs
to this claim-only group but has no application-admission group.
The browser container needs Playwright 1.62.1 and the matching `playwright-core`
package under `inputs/playwright-core`; mount the runner as
`/harness/forgejo-iam-native.mjs`. It pins the fixture certificate's SPKI.
The matrix covers admission/denial, directory subject, custom team membership,
admin downgrade, mapped-team removal, manual-team preservation, and IAM outage
and recovery, followed by Git HTTP/SSH push/clone and LFS/package byte
roundtrips. It verifies the live image digests and the proxy's owned Docker socket.
Credentials and raw browser evidence stay in the private fixture.
`--hosting-only` writes a separate `casdoor-hosting-probe` or `llng-hosting-probe`
report and runs Git/LFS/package smoke without implying IAM acceptance.

On a memory-constrained server, `forgejo-iam-browser-server.mjs` can run a
separate workstation Chrome with the fixture's public leaf certificate. Use an
SSH forward from local loopback port 19000 to `10.253.31.2:19000` and a reverse
loopback forward from server port 19999 to local port 19998. The browser keeps
the original HTTPS origins, pins the certificate, and uses a fresh context for
every case. Credentials reach that workstation; use an authorized destination.
Keep its generated connection JSON private (0600), copy it to the fixture's
`inputs/browser-server.json`, and pass `--browser-ws-file` with that path. The
server uses the Node binary from the fixed Playwright tool image as a small
client in the host loopback namespace; no system Node installation is required.
Its test libraries remain the matching `inputs/playwright-core`. Restart the
workstation browser with the next provider's certificate before that matrix.
Close both the browser server and SSH forwards when finished.
The paired Forgejo plan records executed baselines and remaining acceptance gaps.

### Forgejo VM Runner

`server-incus-runner-image-e2e.py` and `server-forgejo-onejob-e2e.py` accept
`--isolation vm` for an independently baked amd64 `incus_vm` split export
(`incus.tar.xz` plus `disk.qcow2`). The default remains the container tier.
VM runs retain 2 CPU, 4096 MiB RAM and 20 GiB root disk, including in the native
Go controller/image probes. Both artifact target and combined fingerprint must
match; a container export cannot stand in for a VM image. The real-job matrix
and repo/org secret-free build modes use the same isolation selection.

The exact disposable QEMU guest must expose nested KVM. Its outer memory budget
also covers its OS, Incus, Forgejo and PostgreSQL; the owner checks physical RAM
headroom before starting and does not count swap. For the larger VM artifact,
the lab wrapper mounts a fresh, private guest-disk directory at `/run/anas`,
keeping the Provider's fixed supply paths and byte/permission validation while
avoiding RAM-backed artifact copies. No physical-host path or Docker socket is
attached. See the paired Forgejo plan for the executed artifact and results.

### Forgejo Core Actions switch

`scripts/server-forgejo-core-actions-e2e.py` is the source-bound manual Core
acceptance harness for the disposable QEMU lab recorded in the Forgejo plan
§17.8–17.11. It requires the archived, checksum-verified public inputs under
`/opt/anas-lifecycle-inputs`, Python 3 with PyYAML (`python3-yaml` in the guest),
and the matching cloud instance ID passed as `--vm-id`. It refuses a non-QEMU
host or an unexpected private workspace. Do not run it on an existing server.

The standard-host path (`--standard-host --dns-fix`) performs the real
install/configure/enroll flow before ordinary CLI apply. The source-bound
`--standard-host --resume-standard` path continues the recorded r18 synthetic
workspace in a new qcow2 overlay; it is not an arbitrary deployment repair tool.
It covers the single Actions switch, a real workflow, running-job reclamation,
account revocation, re-enablement, and ordinary CLI stop. The outer lab owner
checks memory admission, QEMU shutdown and read-only physical-host baselines;
its exact source and all input hashes are preserved in the acceptance archive.
Private command logs, credentials and runtime disks must stay outside that
public archive. A passing component test does not replace this Core gate.

For the recorded full Samba image promotion only,
`--standard-host --resume-standard --samba-full-image sha256:<accepted-image-id>`
uses a distinct temporary Samba test revision after checking the old source
snapshot. This prevents the existing deployment's frozen image from being
mistaken for the new full build. It retags the unchanged anchor locally, leaves
the operator checkout untouched, and requires the outer driver to independently
observe the accepted Samba image healthy. Startup retries remain bounded and
cover connection refusal/timeouts only; TLS and authentication errors fail.
The initial deferred configuration edit runs while the old module source still
matches its lock; promotion follows, then ordinary `apply --update-lock` performs
the explicit trust update. The first failed command index, program, exit code
and stage are recorded separately from later diagnostic commands.

### Nextcloud trash-bin configuration

The domain-separation `full` suite includes `server-nextcloud-trashbin-e2e.sh`.
It can also run against an already-applied fixture using the default
`files_trash_delete: false` and `trashbin_retention_obligation: "60,365"`:

```sh
ANAS_TEST_WORKSPACE=/srv/anas-nextcloud-e2e \
ANAS_TEST_CONTAINER_PREFIX=anas_nextcloud_e2e_ \
ANAS_TEST_DOCKER_SOCKET=/run/anas-nextcloud-e2e-docker.sock \
ANAS_TEST_ENTRY_IP=10.252.11.2 \
bash test-env/scripts/server-nextcloud-trashbin-e2e.sh
```

Use the actual workspace, prefix, dedicated socket and entry IP of the applied
fixture. The script obtains the Nextcloud URL from that container's environment
and refuses containers outside the selected workspace deployment. It requires
Python 3.9+, curl and Docker CLI. Build the test image with the current startup
task before applying; the published image may not yet contain this change.

The probe checks live types and defaults before any configuration write, creates
a temporary local user, and checks authenticated WebDAV single-item deletion and
empty-trash rejection, successful restoration with unchanged content, and the
enabled-deletion override. It evaluates synthetic age boundaries using the real
in-container expiration service, then switches retention to `disabled` and checks
the same ages are no longer expired. This is not a long-running cron test.

Both original settings are restored and the temporary user is deleted on success
or assertion failure. A failed cleanup fails the suite. Credentials travel on
stdin and are excluded from reports, which are written with mode `0600` under
`test-env/reports/nextcloud-trashbin-*.json`. Real-host acceptance is pending; see
the [requirements](../modules/nextcloud/dev-docs/requirements/nextcloud-trashbin.md),
[plan](../modules/nextcloud/dev-docs/plans/archived/nextcloud-trashbin.md) and generated
[test cases](cases/nextcloud-trashbin/README.md).

Run the local E2E oracle and cleanup counterexamples without Docker:

```sh
PYTHONDONTWRITEBYTECODE=1 python3 test-env/scripts/test_nextcloud_trashbin_e2e.py
```

### IAM logout browser matrix

The logout matrix pins `@playwright/test` to `1.62.1` and disables screenshots,
video, and traces so credentials, cookies, SAML messages, and tokens cannot enter
artifacts. Its custom reporter redacts query payloads and writes each JSON report
with mode `0600` under `test-env/reports/`. The shell entry rejects an empty report,
an unset/mismatched provider, consumer, direction or fixed version, a non-passing
result, unsafe file permissions, or an unredacted credential/message. Install the
matching browser once:

```sh
npx playwright install chromium
```

With an already-applied fixture on a dedicated test Docker socket, run all
applicable consumers for that provider/protocol:

```sh
ANAS_TEST_DOCKER_SOCKET=/run/anas-anchor-docker.sock \
ANAS_TEST_IAM_PROVIDER=llng \
ANAS_TEST_IAM_PROTOCOL=oidc \
ANAS_TEST_USERNAME='<fixture-user>' \
ANAS_TEST_PASSWORD="$(< /path/to/0600-password-file)" \
./test-env/scripts/server-iam-logout-matrix-e2e.sh
```

Use `ANAS_TEST_APPS` to select cases. Nextcloud runs Module- and IAM-initiated
logout; MeshCentral and NetBird assert RP logout `state`, local invalidation, and
central-session termination; oauth2-proxy pauses the selected IAM container and
asserts local gateway-cookie clearing. SAML runs Nextcloud Redirect SLO and the
Casdoor no-SLO/local-only result. The Shell fixture retains responsibility for
container lifecycle and administrative session/account actions.

Runtime state is written under `.anas-test/` at the refactor root:

```text
.anas-test/
  runtime/
  data/
  logs/
```

Do not commit `.anas-test/` or generated secrets.

## Test Levels

1. Static tests

   Runs Go unit tests, manifest validation, the legacy-template ban, and
   container configuration generation tests for Traefik, Eturnal, and
   MeshCentral (the MeshCentral case runs when Node.js is available):

   ```sh
   ./test-env/scripts/test-static.sh
   ```

2. Render tests

   Renders every matrix config into an isolated runtime path:

   ```sh
   ./test-env/scripts/test-render.sh
   ```

   This validates module ordering, module hooks, scoped env generation, generated
   files, persistent secrets, and the absence of legacy host-rendered templates.
   The `domain-separation-ad-zone.yml` and
   `domain-separation-separate-zone.yml` matrices additionally pin the two
   supported Samba DNS topologies. Their assertions keep Web endpoints under
   `BASE_DOMAIN`, Kerberos/LDAP identity under `SAMBA_DC_DOMAIN`, and the
   certificate-covered LDAPS service alias on `BASE_DOMAIN`.

3. Docker Compose config tests

   Runs `docker compose config` for every rendered module:

   ```sh
   ./test-env/scripts/test-compose-config.sh
   ```

   This catches missing env values, invalid Compose syntax, broken build
   contexts, and invalid network or volume definitions before containers start.

4. Image build tests

   Builds all images required by the full config:

   ```sh
   ./test-env/scripts/test-build.sh
   ```

5. Upgrade render tests

   Validates upgrade rules with multiple historical module lock fixtures without
   starting Docker:

   ```sh
   ./test-env/scripts/test-upgrade-render.sh
   ```

   Supported fixtures must plan and render successfully. Rejected fixtures, such
   as future-version downgrade locks, must fail.

6. Smoke tests

   Starts the full config and checks container state:

   ```sh
   ./test-env/scripts/test-smoke.sh
   ```

   This is intentionally the last step because it touches Docker runtime state.

7. Historical lock compatibility smoke tests

   Starts the current worktree, writes probe data, injects an older
   `module.lock.yml`, and applies the current worktree again. This checks lock,
   render, and persisted-mount compatibility, but it does **not** execute an old
   binary or old Module artifact and therefore is not release-upgrade E2E evidence:

   ```sh
   ./test-env/scripts/test-upgrade.sh previous-patch
   ```

   Available upgrade fixtures live under `test-env/upgrades/supported/`.

8. Samba identity-anchor runtime test

   Against a running server deployment, verifies audit-triggered user and
   group stamping, exclusion of computer accounts, and startup reconciliation
   after the worker misses a create event:

   ```sh
   DOCKER_HOST=unix:///run/anas-docker-test.sock \
   ANAS_TEST_CONTAINER_PREFIX=anas_anchor_ \
     ./test-env/scripts/server-anchor-e2e.sh
   ```

10. Casdoor directory event subscription runtime test

    Against an isolated deployment rendered from
    `server-casdoor-directory-events-e2e.yml` (including a real Nextcloud
    Consumer registration), proves that a Samba account is
    absent while the Casdoor subscriber is stopped and is imported promptly
    when the subscriber resumes. It also covers attribute refresh, burst
    debouncing, health, and cursor durability. The fixture stretches Casdoor's
    scheduled sync to one day so the event path is the only actor inside the
    assertion window.

    ```sh
    DOCKER_HOST=unix:///run/anas-casdoor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_casdoor_ \
      ./test-env/scripts/server-casdoor-directory-events-e2e.sh
    ```

10a. Casdoor directory authority reconciliation runtime test

    Against an isolated Casdoor deployment with a Consumer declaring
    `APP_nextcloud`, verifies permanent-anchor assignment, direct and recursive
    group convergence and revocation, disable/re-enable, rename continuity,
    and soft-delete convergence. Protocol login and final application
    authorization remain separate E2Es.

    ```sh
    DOCKER_HOST=unix:///run/anas-casdoor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_casdoor_ \
      ./test-env/scripts/server-casdoor-directory-authority-e2e.sh
    ```

10b. Casdoor OIDC Authorization Code runtime test

    Uses a real confidential Consumer registration to exchange an authorization
    code and verify the RS256 ID token against discovery/JWKS. The shared Samba
    matrix covers direct `APP_nextcloud`, `APP_all`, `Admins`, recursive groups,
    no-group and disabled denial, then disable, group removal, rename, and delete.
    The Consumer fixture keys materialized accounts by `anasIdentityAnchor` and
    verifies the final application permission without printing its client secret.

    ```sh
    DOCKER_HOST=unix:///run/anas-casdoor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_casdoor_ \
      ./test-env/scripts/server-casdoor-oidc-e2e.sh
    ```

10c. Casdoor SAML SP-initiated runtime test

    Uses the pinned Go SAML Consumer fixture to generate a Redirect-binding
    AuthnRequest and validate the POST response, assertion signature, metadata
    trust, request ID, Destination, Issuer, Audience, NameID, time conditions,
    directory attributes, groups, permanent anchor, and final application
    permission against the same Samba lifecycle matrix.

    Email assertions use the current Samba `mail` value, including after a
    rename. HTTPS verifies the Consumer's mounted CA; `CASDOOR_SAML_CA_FILE`
    overrides its container path when needed. Temporary OIDC/SAML registrations
    restore both login and post-logout redirects from the managed declaration.

    ```sh
    DOCKER_HOST=unix:///run/anas-casdoor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_casdoor_ \
      ./test-env/scripts/server-casdoor-saml-e2e.sh
    ```

11. Database resource hot-add test

    Applies a PostgreSQL/Casdoor baseline, then adds Nextcloud. It proves the
    runner creates a dedicated `nextcloud` role and database through the
    one-shot provider operation without recreating PostgreSQL, and that an
    idempotent re-apply recreates neither PostgreSQL nor Nextcloud.

    ```sh
    DOCKER_HOST=unix:///run/anas-anchor-docker.sock \
      ./test-env/scripts/server-database-hot-add-e2e.sh <workspace>
    ```

11. Environment scope

    Proves that restricting each module's rendered `.env` to what its manifest
    declares changed nothing an application can see. It renders the same
    deployment under both the old and new rules and compares the results: the
    resolved `docker compose config` must match apart from the env_file
    passthrough, every `${VAR}` a compose file substitutes must still be
    delivered, and every variable an entrypoint or `.envsubst` template reads
    inside the container must still be present.

    ```sh
    ./test-env/scripts/test-env-scope.sh
    ```

    The comparison is only meaningful against the wide baseline: a variable the
    module never received cannot have been taken away, and most environment-looking
    references are not environment values at all (`$TTL` is a BIND zone
    directive, `APT_MIRROR_URL` a Dockerfile build argument).

12. Deploy preflight

    Checks a rendered deployment for the two collisions that stay invisible on
    a redeploy and abort the first cold create: a pinned subnet the host
    already routes, and a published port a previous failed create never
    released. Run it before applying on a host that runs containers of its own.

    ```sh
    DOCKER_HOST=unix:///run/anas-anchor-docker.sock \
      ./test-env/scripts/server-deploy-preflight.sh \
      <workspace>/.anas/deployments/<deployment-id>
    ```

13. MariaDB consumer runtime test

    `server-mariadb-modules-e2e.yml` binds every stable dual-database consumer
    (`llng`, `nextcloud`, and `meshcentral`) explicitly to MariaDB. Run it only
    against the isolated Docker daemon because it starts a complete directory,
    IAM, proxy, database, and application stack:

    ```sh
    export DOCKER_HOST=unix:///run/anas-docker-test.sock
    go run ./cmd/anas init /data/anas-mariadb-modules-test -y
    cp test-env/server-mariadb-modules-e2e.yml \
      /data/anas-mariadb-modules-test/config.yml
    go run ./cmd/anas apply -w /data/anas-mariadb-modules-test \
      --update-lock --no-snapshot -y
    ```

    Verify all three resource state files are `ready`, all four core containers
    (`mariadb`, `llng`, `nextcloud`, and `meshcentral`) are healthy, and the
    MariaDB schemas contain application tables. Then run `anas restart mariadb`
    and an idempotent `anas apply` to cover dependency restart ordering and
    persistence.

14. LAM `Admins` group login runtime test

    Against a running deployment carrying `samba_dc` and `lam`, this creates a
    temporary directory user and executes LAM's deployed search-and-bind policy.
    It proves a non-member is rejected, an enabled `Admins` member can bind with
    their own password, a wrong password fails, disabling the member revokes
    access, re-enabling restores it, and removing group membership revokes it
    again. The temporary user is removed on exit.

    ```sh
    DOCKER_HOST=unix:///run/anas-anchor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_anchor_ \
      ./test-env/scripts/server-lam-admins-e2e.sh
    ```

16. Samba AD application-authorization matrices (run separately per IAM)

    These are the release-gating login tests. Neither test creates an IAM-local
    business user. Each creates temporary Samba AD accounts for direct
    `APP_nextcloud`, `APP_all`, `Admins`, no application group, disabled while
    authorized, and a recursive `ROLE_* -> APP_nextcloud` membership. The tests
    distinguish directory authentication failure from application-policy
    denial, complete the real OIDC callbacks for Nextcloud and MeshCentral,
    compare the resulting user IDs/display names/identity anchors, and validate
    every registered application's generic env, provider translation, and app
    runtime binding. They retain the original Nextcloud cookie after IAM logout:
    the LLNG matrix covers browser logout; Casdoor session revocation uses its
    separate native protocol probes.
    NetBird is included in the registration/runtime contract;
    its browser-only dashboard callback remains outside this curl-based session
    probe while the module is marked experimental.

    LLNG must use its own deployment and is tested independently with
    `server-identity-app-llng-e2e.yml`:

    ```sh
    DOCKER_HOST=unix:///run/anas-llng-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_llng_ \
    ANAS_TEST_DOMAIN=llng.nas.test \
    ANAS_TEST_ENTRY_IP=10.253.0.2 \
      ./test-env/scripts/server-llng-login-matrix-e2e.sh
    ```

    Both matrices assert that the bootstrap `admin` is absent from `APP_all` and
    each `APP_*`. Its `Admins` membership alone grants IAM access, keeping
    application-access groups free of redundant administrator membership.

17. Parameter in-place capability E2E

    Against the prepared isolated Samba DC, Lego, and Nextcloud deployment,
    this changes and restores all eight Samba password-policy settings plus
    Nextcloud language/locale while requiring stable container IDs. It also
    starts disposable LAM and Samba FS containers to prove profile rewriting,
    `smbcontrol all reload-config`, and ACL reconciliation work online. Finally,
    it verifies that Docker route labels and Lego's PID 1 environment cannot be
    changed in place.

    ```sh
    ANAS_TEST_DOCKER_HOST=unix:///run/anas-anchor-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_anchor_ \
      ./test-env/scripts/server-parameter-inplace-e2e.sh
    ```

    Run this only against the isolated test daemon. The script restores live
    values and removes its disposable containers on both success and failure.

18. Samba-backed IAM password-policy E2E (run separately per IAM)

    These tests use temporary directory users and the real browser-facing
    password-change endpoints. They verify provider policy/guidance state,
    minimum-length and confirmation preflight, AD complexity handling, a
    successful Samba writeback (`pwdLastSet` changes and the new credential
    authenticates), safe user error mapping, and cleanup. The retired Authentik case historically also
    requires the synchronized user's local password to remain unusable and
    probes every safe LDAP error category without exposing its diagnostic and
    verifies that history/minimum-age values remain explicitly guidance-only.
    For LLNG, history and minimum age are guidance-only because its delegated
    LDAP reset does not reliably enforce user-change semantics. LLNG does not
    currently route Samba's must-change-at-next-login state into a forced
    password-change flow, so the test and module do not claim that capability.

    The scripts do not require the preceding credential to fail immediately:
    Samba can intentionally accept it during its configured old-password grace
    period. `pwdLastSet` plus authentication with the new credential is the
    stable writeback assertion.

    The scripts temporarily set the isolated domain's minimum password age to
    zero so one disposable account can cover multiple successful writes in one
    run.
    A trap restores the deployed value and removes the account. Never run them
    against a production domain.

    LLNG deployment (`server-llng-password-policy-e2e.yml`):

    ```sh
    DOCKER_HOST=unix:///run/anas-llng-docker.sock \
    ANAS_TEST_CONTAINER_PREFIX=anas_llng_ \
    ANAS_TEST_DOMAIN=llng.nas.test \
    ANAS_TEST_ENTRY_IP=10.253.0.2 \
      ./test-env/scripts/server-llng-password-policy-e2e.sh
    ```

19. Base-domain/Samba-domain separation runtime E2E

    WP4 has two dedicated new-install fixtures. Both include Samba DC, Samba
    FS, LAM, Nextcloud, and the extra application consumers required by the
    existing IAM login matrix. The LLNG fixture also includes Eturnal so one
    fresh first activation covers the current TURN credential barrier:

    - `server-domain-separation-llng-ad-zone-e2e.yml` uses
      `BASE_DOMAIN=nas.test.example`, `SAMBA_DC_DOMAIN=test.example`, and
      resolves `auto` to `ad_zone`.
    - `server-domain-separation-llng-e2e.yml` uses
      `BASE_DOMAIN=apps.example.test`, `SAMBA_DC_DOMAIN=ad.example.test`, and
      resolves `auto` to `separate_zone`.

    Import and apply one fixture to a fresh workspace attached to the matching
    dedicated test network namespace and isolated Docker socket. Do not reuse a
    workspace or seed it with a historical lock/Secret Store: this E2E validates
    only a current-version new installation, not compatibility or migration from
    an earlier release. From the repository root, create the LLNG AD-zone daemon
    with the fixture's exact network and Docker ranges:

    ```sh
    sudo env \
      ANAS_TEST_NETNS=anas-domain-auth-e2e \
      ANAS_TEST_HOST_VETH=anas-dsa-h \
      ANAS_TEST_PEER_VETH=anas-dsa-p \
      ANAS_TEST_HOST_ADDR=10.252.10.1/24 \
      ANAS_TEST_NS_ADDR=10.252.10.2/24 \
      ANAS_TEST_NS_GATEWAY=10.252.10.1 \
      ANAS_TEST_NS_SUBNET=10.252.10.0/24 \
      ANAS_TEST_DOCKER_SOCKET=/run/anas-domain-auth-e2e-docker.sock \
      ANAS_TEST_DOCKER_ROOT=/data/anas-domain-auth-e2e-docker \
      ANAS_TEST_DOCKER_EXEC_ROOT=/run/anas-domain-auth-e2e-docker \
      ANAS_TEST_DOCKER_CONFIG="$PWD/test-env/server-docker-daemon.json" \
      ANAS_TEST_DOCKER_UNIT=anas-domain-auth-e2e-docker.service \
      ANAS_TEST_DOCKER_PID_FILE=/run/anas-domain-auth-e2e-docker.pid \
      ANAS_TEST_CONTAINERD_UNIT=anas-domain-auth-e2e-containerd.service \
      ANAS_TEST_CONTAINERD_SOCKET=/run/anas-domain-auth-e2e-containerd.sock \
      ANAS_TEST_CONTAINERD_ROOT=/data/anas-domain-auth-e2e-containerd \
      ANAS_TEST_CONTAINERD_STATE=/run/anas-domain-auth-e2e-containerd \
      ANAS_TEST_CONTAINERD_NAMESPACE=anas-domain-auth-e2e \
      ANAS_TEST_CONTAINERD_PLUGINS_NAMESPACE=anas-domain-auth-e2e-plugins \
      ANAS_TEST_DOCKER_BIP=172.30.10.1/24 \
      ANAS_TEST_DOCKER_ADDRESS_POOL=172.31.0.0/16 \
      ./test-env/scripts/server-isolated-docker.sh start
    ```

    Create the LLNG daemon separately with the `10.252.11.0/24` fixture:

    ```sh
    sudo env \
      ANAS_TEST_NETNS=anas-domain-llng-e2e \
      ANAS_TEST_HOST_VETH=anas-dsl-h \
      ANAS_TEST_PEER_VETH=anas-dsl-p \
      ANAS_TEST_HOST_ADDR=10.252.11.1/24 \
      ANAS_TEST_NS_ADDR=10.252.11.2/24 \
      ANAS_TEST_NS_GATEWAY=10.252.11.1 \
      ANAS_TEST_NS_SUBNET=10.252.11.0/24 \
      ANAS_TEST_DOCKER_SOCKET=/run/anas-domain-llng-e2e-docker.sock \
      ANAS_TEST_DOCKER_ROOT=/data/anas-domain-llng-e2e-docker \
      ANAS_TEST_DOCKER_EXEC_ROOT=/run/anas-domain-llng-e2e-docker \
      ANAS_TEST_DOCKER_CONFIG="$PWD/test-env/server-docker-daemon.json" \
      ANAS_TEST_DOCKER_UNIT=anas-domain-llng-e2e-docker.service \
      ANAS_TEST_DOCKER_PID_FILE=/run/anas-domain-llng-e2e-docker.pid \
      ANAS_TEST_CONTAINERD_UNIT=anas-domain-llng-e2e-containerd.service \
      ANAS_TEST_CONTAINERD_SOCKET=/run/anas-domain-llng-e2e-containerd.sock \
      ANAS_TEST_CONTAINERD_ROOT=/data/anas-domain-llng-e2e-containerd \
      ANAS_TEST_CONTAINERD_STATE=/run/anas-domain-llng-e2e-containerd \
      ANAS_TEST_CONTAINERD_NAMESPACE=anas-domain-llng-e2e \
      ANAS_TEST_CONTAINERD_PLUGINS_NAMESPACE=anas-domain-llng-e2e-plugins \
      ANAS_TEST_DOCKER_BIP=172.30.11.1/24 \
      ANAS_TEST_DOCKER_ADDRESS_POOL=172.33.0.0/16 \
      ./test-env/scripts/server-isolated-docker.sh start
    ```

    After preparing the LLNG AD-zone test daemon:

    ```sh
    export DOCKER_HOST=unix:///run/anas-domain-auth-e2e-docker.sock
    go run ./cmd/anas init /data/anas-domain-auth-e2e -y
    go run ./cmd/anas config import \
      test-env/server-domain-separation-llng-ad-zone-e2e.yml \
      -w /data/anas-domain-auth-e2e
    go build -o /tmp/anas-domain-e2e ./cmd/anas
    sudo ip netns exec anas-domain-auth-e2e \
      sudo -u "$USER" -- env HOME="$HOME" \
        DOCKER_HOST=unix:///run/anas-domain-auth-e2e-docker.sock \
        /tmp/anas-domain-e2e apply -w /data/anas-domain-auth-e2e \
          --update-lock --no-snapshot -y
    ```

    Apply the LLNG fixture with the matching namespace, socket, and workspace:

    ```sh
    export DOCKER_HOST=unix:///run/anas-domain-llng-e2e-docker.sock
    go run ./cmd/anas init /data/anas-domain-llng-e2e -y
    go run ./cmd/anas config import \
      test-env/server-domain-separation-llng-e2e.yml \
      -w /data/anas-domain-llng-e2e
    go build -o /tmp/anas-domain-e2e ./cmd/anas
    sudo ip netns exec anas-domain-llng-e2e \
      sudo -u "$USER" -- env HOME="$HOME" \
        DOCKER_HOST=unix:///run/anas-domain-llng-e2e-docker.sock \
        /tmp/anas-domain-e2e apply -w /data/anas-domain-llng-e2e \
          --update-lock --no-snapshot -y
    ```

    Run `apply` inside the fixture's network namespace so the runner discovers
    the interface, subnet, gateway, and resolver from that namespace rather
    than from the physical host. The fixture pins only its isolated container
    and network prefixes plus the entry, Samba FS, and bridge addresses under
    `global:`. Do not reuse those test addresses in a production workspace or
    run the fixture outside its matching namespace/socket.

    The probe wrapper never starts or removes containers. Its `core` level is
    read-only: it checks the selected requested/resolved DNS mode and persisted
    zone ownership, AD and application A/SRV records, Realm/Base DN/RootDSE,
    Samba FS `net ads testjoin`/`wbinfo -t`/`kinit`, LDAPS service-alias
    hostname and chain verification, service-account bind, Samba FS AD DNS
    registration, Nextcloud cron CA installation, LLNG signing-key projection and
    LDAP trust-bundle visibility, and the deployed LAM, Nextcloud, and IAM
    directory/Web split. For the LLNG fixture, the probe additionally verifies
    that both private-key projections reached the live LLNG config and that
    Eturnal's generated runtime credential matches `TURN_SECRET`; the documented
    setup reaches this probe through one fresh `apply`, without a prewarm or
    manual restart. `contracts` (the default) also
    runs the existing IAM runtime-contract probe:

    ```sh
    ANAS_TEST_DOCKER_SOCKET=/run/anas-domain-auth-e2e-docker.sock \
      ./test-env/scripts/server-domain-separation-e2e.sh \
      llng-ad-zone contracts

    ANAS_TEST_DOCKER_SOCKET=/run/anas-domain-llng-e2e-docker.sock \
      ./test-env/scripts/server-domain-separation-e2e.sh \
      llng-separate-zone contracts
    ```

    `full` explicitly opts into the existing state-changing probes: the
    provider login matrix and LAM probe create disposable AD accounts and clean
    them on exit, while the Nextcloud probe rotates the isolated workspace's
    managed break-glass credential. It therefore requires the exact workspace
    that owns the running deployment:

    ```sh
    ANAS_TEST_WORKSPACE=/data/anas-domain-auth-e2e \
    ANAS_TEST_DOCKER_SOCKET=/run/anas-domain-auth-e2e-docker.sock \
      ./test-env/scripts/server-domain-separation-e2e.sh \
      llng-ad-zone full
    ```

    Override `ANAS_TEST_CONTAINER_PREFIX` and `ANAS_TEST_ENTRY_IP` only when the
    corresponding server fixture was changed in the same way. The wrapper
    still enforces the isolated-Docker data-root guard before touching runtime
    state.

    Keep init, import, apply, and all probes under the same non-root workspace
    owner; root is used only to enter the network namespace. When finished,
    stop the deployment before tearing down its daemon. The stop helper must
    receive the same scope identifiers used at start:

    ```sh
    sudo ip netns exec anas-domain-auth-e2e \
      sudo -u "$USER" -- env HOME="$HOME" \
        DOCKER_HOST=unix:///run/anas-domain-auth-e2e-docker.sock \
        /tmp/anas-domain-e2e stop -w /data/anas-domain-auth-e2e
    sudo env \
      ANAS_TEST_NETNS=anas-domain-auth-e2e \
      ANAS_TEST_HOST_VETH=anas-dsa-h \
      ANAS_TEST_NS_SUBNET=10.252.10.0/24 \
      ANAS_TEST_DOCKER_UNIT=anas-domain-auth-e2e-docker.service \
      ANAS_TEST_CONTAINERD_UNIT=anas-domain-auth-e2e-containerd.service \
      ANAS_TEST_CONTAINERD_SOCKET=/run/anas-domain-auth-e2e-containerd.sock \
      ./test-env/scripts/server-isolated-docker.sh stop

    sudo ip netns exec anas-domain-llng-e2e \
      sudo -u "$USER" -- env HOME="$HOME" \
        DOCKER_HOST=unix:///run/anas-domain-llng-e2e-docker.sock \
        /tmp/anas-domain-e2e stop -w /data/anas-domain-llng-e2e
    sudo env \
      ANAS_TEST_NETNS=anas-domain-llng-e2e \
      ANAS_TEST_HOST_VETH=anas-dsl-h \
      ANAS_TEST_NS_SUBNET=10.252.11.0/24 \
      ANAS_TEST_DOCKER_UNIT=anas-domain-llng-e2e-docker.service \
      ANAS_TEST_CONTAINERD_UNIT=anas-domain-llng-e2e-containerd.service \
      ANAS_TEST_CONTAINERD_SOCKET=/run/anas-domain-llng-e2e-containerd.sock \
      ./test-env/scripts/server-isolated-docker.sh stop
    ```

20. Credential inventory and rotation E2E

    Runs a built ANAS process through Eturnal's real credential declaration and
    Hook in a temporary one-module root while using the deterministic Docker
    command boundary. The temporary copy removes only the unrelated Traefik
    dependency, whose local-admin HTTPS verification has its own E2E. It covers
    a transient missing-config startup window, runtime drift repaired through
    native `eturnalctl reload` without a container restart,
    ordinary config apply/rollback removal before target `up` (including the
    exact previous and target immutable deployment artifact directories),
    value-free inventory, single/`--all`/`--force` dry-runs, stopped-runtime and
    confirmation guards, injected candidate failure with previous-runtime
    restoration, successful generation promotion, live credential projection,
    and rejection of rollback across a committed generation:

    ```sh
    ./test-env/scripts/test-credential-rotation-e2e.sh
    ```

    This test is local, creates only `.anas-test/runtime/credential-rotation-e2e`,
    and never uses SSH or a server Docker socket. Do not copy or run it on `ln`;
    validate `ln` separately with direct `anas credential` smoke commands.

21. Vikunja release-gate E2E

    Run `server-vikunja-e2e.sh` only with the dedicated Vikunja Docker socket
    and data root. Its `api` mode covers project/task/comment/attachment CRUD
    and CalDAV; `webhook` starts the no-log HMAC receiver inside the isolated
    network namespace and checks wrong-signature rejection. When either mode
    creates an API token from `ANAS_TEST_JWT`, its exit trap deletes that token;
    a supplied `ANAS_TEST_API_TOKEN` remains caller-owned. `build-runtime`
    accepts the `ANAS_TEST_*_REGISTRY`, package mirror, GOPROXY, and GitHub
    download-proxy variables matching the Vikunja Dockerfile so cross-builds
    use the same configured sources as the deployed image. Run
    `server-vikunja-oidc-e2e.sh llng`
    for the provider-specific curl authorization-code matrix. The real-browser
    release gates are separate and must also pass:

    ```sh
    npm run e2e:vikunja-llng-browser
    ```

    The retained LLNG browser suite use five isolated contexts for direct `APP_vikunja`,
    `APP_all`, `Admins`, no-application-group, and disabled-directory-user
    cases. They disable screenshot, trace, and video artifacts and write only a
    sanitized mode-0600 JSON report. Use the OIDC script's `setup` mode to create disposable accounts without pre-creating JIT
    users, then use `cleanup` with the same suffix after the browser run.

    `upgrade` makes the fixed-version boundary reproducible. It first verifies
    that a historical deployment with stale credential generations is rejected
    with `credential_store_mismatch` without changing the active deployment or
    object counts. It then rolls back to an explicitly supplied compatible
    deployment, checks `data_touched=false`, revision metadata, health and the
    database object-count vector, and rolls forward to the original deployment.
    Run the script inside the dedicated network namespace and supply deployment
    IDs from that disposable workspace only:

    ```sh
    ANAS_TEST_WORKSPACE=/data/anas-vikunja-e2e \
    ANAS_TEST_ANAS_CMD=/tmp/anas-vikunja-e2e \
    ANAS_TEST_UPGRADE_DEPLOYMENT=<current-r4-id> \
    ANAS_TEST_ROLLBACK_DEPLOYMENT=<compatible-r3-id> \
    ANAS_TEST_INCOMPATIBLE_ROLLBACK_DEPLOYMENT=<stale-credential-r3-id> \
      ./test-env/scripts/server-vikunja-e2e.sh upgrade
    ```

    The cleanup trap attempts to return to `ANAS_TEST_UPGRADE_DEPLOYMENT` if a
    failure occurs after the compatible rollback. Raw JSON and stderr reports
    are mode `0600`; they contain IDs and error codes, never Secret values.

    `restore` is the disaster-recovery gate, not another restart probe. It
    seeds a project, task, comment, attachment, user API token, and webhook;
    takes and verifies a Btrfs snapshot backup; restores it into a generated
    empty workspace below `ANAS_TEST_RESTORE_ROOT`; starts that workspace; and
    compares the active deployment, Secret Store digest, database object-count
    vector, attachment bytes, OIDC issuer/subject, API-token access, and webhook
    configuration. It then performs a fresh OIDC login against the restored
    IAM/application data, returns to the source workspace, removes the seed,
    and deletes the generated backup, workspace, and source snapshot. Supply a
    disposable user's mode-0600 shell session artifact and its path explicitly:

    ```sh
    set -a
    source /path/to/vikunja-restore-session.env
    set +a
    ANAS_TEST_WORKSPACE=/data/anas-vikunja-e2e \
    ANAS_TEST_ANAS_CMD=/tmp/anas-vikunja-e2e \
    ANAS_TEST_RESTORE_ROOT=/data/anas-vikunja-test-restore-e2e \
    ANAS_TEST_OIDC_SESSION_FILE=/path/to/vikunja-restore-session.env \
      ./test-env/scripts/server-vikunja-e2e.sh restore
    ```

    The session artifact must define `ANAS_TEST_USERNAME`,
    `ANAS_TEST_PASSWORD`, and `ANAS_TEST_JWT`; the script sources the shell
    escaping and never treats it as a Docker env file. On Btrfs mounts without
    `user_subvol_rm_allowed`, cleanup uses passwordless sudo only for the exact
    generated `run.*` and automatic snapshot paths.

    `npm run e2e:vikunja-browser` is the separate Chromium gate for the actual
    UI login and logout behavior. Store its sanitized report under the ignored
    `test-env/reports/` tree, disable screenshots/traces, and never transform a
    shell-escaped session file into Docker `--env-file` input by copying lines;
    source it in the server shell and write only the decoded disposable
    username/password to a mode-0600 browser env file.
    The Vikunja browser test matches only an exact visible logout label and
    excludes the username trigger, including when a disposable username itself
    contains `logout`. It dispatches the click without waiting for the
    deliberately unreachable IAM navigation, then independently asserts local
    storage cleanup and the Vikunja logout request.

    `load` creates eight temporary projects so eight workers never race
    Vikunja's per-project task-index allocator. It first seeds 125 tasks per
    project (1k total), then extends each project to 1,250 tasks (10k total),
    recording write throughput, 20-sample API p50/p95/max, and a no-stream
    container CPU/memory sample at idle, 1k, and 10k. It deletes all eight
    projects and its generated API token on exit. Because a 10k run can outlive
    a JWT, pass `ANAS_TEST_PASSWORD` and `ANAS_TEST_OIDC_SESSION_FILE` as well
    as `ANAS_TEST_JWT`; token cleanup refreshes the disposable OIDC session
    before retrying deletion if the first delete receives an expired-session
    response. For the Chromium first-screen gate required by `VIK-R-027`, set
    `ANAS_TEST_LOAD_HOLD_FILE` so the server script keeps the 10k fixture until
    `<hold-file>.release` exists, then run `npm run e2e:vikunja-load-browser`
    through the test-server SSH tunnel. The browser test performs a fresh OIDC
    login, records navigation/first-screen/API timings, and verifies the
    authenticated `/api/v2/tasks` response reports exactly 10,000 tasks. Always
    create the release file even after a browser failure so the server script
    deletes its projects and API token.

## Full Run

```sh
./test-env/scripts/test-all.sh
```

The full run performs static, render, upgrade-render, Compose config, build,
smoke, and runtime upgrade tests in that order.

`test-parameters.sh` requires the inventory to contain the exact 16
`hot_reload` and 12 `reconcile` parameters with an effect, an in-place
capability classification, and a runtime case. `test-parameter-effects.sh`
then runs every one of those 28 parameters through the real CLI, importer,
hooks, renderer, deployment diff, and activation flow with a deterministic
Docker command boundary. It checks the rendered runtime value, affected-module
Compose `down → up` ordering, absence of redundant `--force-recreate`, absence
of `build`, same-value container idempotency, and
configuration/deployment recovery after an injected activation failure. The
server E2E above complements that deterministic matrix by testing the actual
upstream in-place mechanisms and stable container IDs observed on an isolated
Docker daemon on an authorized target.

## Test Server Cleanup

Images pulled or built on a test server do not need to be removed after a test
run. Keep them for reuse by later runs unless disk space must be reclaimed.
Cleanup should still remove test containers, networks, and other temporary
runtime resources. Do not run a global `docker image prune` as routine test
cleanup.

## Matrix

- `min.yml`: minimal reverse-proxy baseline.
- `full.yml`: broad coverage of current modules.
- `matrix-auth.yml`: identity and account management, with LLNG explicitly
  bound to MariaDB; the wider fixtures keep PostgreSQL consumer coverage. Run
  it as a container smoke test with
  `ANAS_TEST_CONFIG=test-env/configs/matrix-auth.yml ANAS_TEST_WORKSPACE=.anas-test/runtime/matrix-auth ./test-env/scripts/test-smoke.sh`.
- `matrix-storage.yml`: Samba domain and file service.
- `matrix-object-storage.yml`: Traefik and the VersityGW S3-compatible POSIX gateway.
- `matrix-apps.yml`: user-facing application stack.
- `matrix-network.yml`: network, certificate, DNS, TURN, VPN, and RADIUS modules.
- `matrix-db.yml`: database modules.

The removed `openldap` and `phpldapadmin` modules are not part of this matrix.

## Upgrade Validation

Fast lock compatibility checks are based on module lock fixtures:

- `upgrades/supported/previous-patch.lock.yml`: one-step older versions.
- `upgrades/supported/mixed-old.lock.yml`: mixed older versions across modules.
- `upgrades/rejected/future-downgrade.lock.yml`: a future version that must be
  rejected as a downgrade.

`test-upgrade-render.sh` is safe for fast validation because it only runs
`plan` and `render`. `test-upgrade.sh` runs the worktree on both sides of an
older-lock injection and verifies compatibility signals:

- required containers are running;
- persisted host data markers remain present;
- PostgreSQL responds to `pg_isready`;
- MariaDB, Samba DC, and Nextcloud still see their mounted data directories;
- `module.lock.yml` records current module versions after the upgrade.

For module-specific migrations, add assertions to
`scripts/test-upgrade-probes.sh`. Prefer direct service probes, such as SQL,
LDAP, HTTP health endpoints, or file checks inside mounted volumes, over log
string matching.

Real release-to-release tests are registered in `upgrades/catalog.yml` and
validated with `go run ./cmd/check-upgrade-tests`. Core suites extract a Git
tag, build that historical CLI, let it create a workspace and deployment, and
then advance the same workspace with the worktree CLI. Module suites use
`scripts/server-module-upgrade-e2e.sh` with explicit old/new binaries and
Module roots on an isolated Docker daemon; they seed old persisted data, upgrade,
verify, roll back to the immutable old deployment, and reapply the new one.
The old endpoint pulls its published `version-rN` images instead of rebuilding
floating Dockerfile inputs; only the worktree endpoint is built during the run.
An exact-version historical compatibility helper may temporarily repair test
namespace topology for a known old release, but it is retired before current
code starts and records evidence that the immutable old artifact was unchanged.
Each old/new `anas` must have the `anas-helper` built from the same source beside
it; the runner rejects either endpoint before image builds when that pair is absent.
The runner must share the explicitly selected ANAS test network namespace with
that daemon. It leaves mode-`0600` JSON, JUnit, and Markdown evidence beside the
removed workspace at `${workspace}.reports`.

`scripts/ci/module-upgrade-fixture-compatibility.sh REF` validates the catalog
against that exact release before testing CLI config imports. It always tests
the new endpoint. Only a suite whose entire target list is absent from `REF`
and has validated current `no_prior_release` entries reports the old endpoint
as `not_applicable`; it never reports an old upgrade pass. Any existing target
requires the old CLI import too, so a mixed first-release/existing suite cannot
bypass that check. `module-upgrade-fixture-compatibility-test.sh` covers endpoint
selection and catalog failure after partial output. These checks do not replace
real installation, data upgrade, rollback, recovery or IAM session acceptance.

If the dedicated Docker client config declares a build proxy, its `noProxy`
must include `localhost`, `127.0.0.1`, `10.0.0.0/8`, `172.16.0.0/12`, and
`192.168.0.0/16` (or `*`). Docker injects client proxy settings into created
containers as well as builds; without these exclusions, Traefik can send a
private Docker backend request to the outbound build proxy. The Module upgrade
runner checks this boundary before creating the old stack. Internal HTTPS probes
also use direct connections even when the runner process has proxy variables.
