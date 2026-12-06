# Baked Runner image acceptance

The immutable-image gate also requires `rootless-oci-exec-limits`. It runs a digest-pinned BusyBox
container as the actual agent through the rootless socket, exercises create and exec, and reads the
effective CPU, memory, PID and no-new-privileges controls inside that container. It never patches the
guest service. The `cgroup-control` replay is explicitly diagnostic and cannot replace this gate.
The diagnostic sleep container is force-removed with zero stop grace inside the unchanged
20-second cleanup deadline; an unconfirmed removal fails the gate. The independent one-job
matrix must still confirm payload execution and resource reclamation.

The image gate also requires `runner-config-readable`, executed as `runner-agent`. Root-only binary
and API probes did not catch the original 0700 public configuration parent. Older binaries missing
this required subtest cannot satisfy the current gate.
It now also requires `rootless-user-session`, which queries the real engine user's systemd manager
after the API is ready. This covers the user bus needed by rootless container DNS helpers; it does not
replace the separate real-workflow/container-start matrix.

`server-forgejo-onejob-e2e.py` is the separate real-workflow matrix, pinned to Forgejo
17.0.1 and PostgreSQL. Run it only inside the identified disposable VM with distribution
PostgreSQL server tools (`pg_config`, `initdb`, `pg_ctl`, `psql`) and the ordinary `postgres`
account installed beforehand. It creates its own peer-authenticated, Unix-socket-only cluster,
using the ordinary `anas-test` Forgejo account, and stops that cluster during cleanup.
It never connects to a host database or installs prerequisites itself. The report must be a
new child of `/home/anas-test/verification`. It exercises normal completion, intentional failure,
controller SIGTERM cancellation after payload starts, SIGKILL and preserved-state restart,
and a queued unapproved repository. Every case checks state, instance, root-disk and registration
inventories. It does not prove recovery after loss of controller state or Forgejo web/UI cancellation.
Payload progress uses the Forgejo 17.0.1 run/jobs API followed by the single-job API, which populates
steps. Date-time values are validated and normalized; ambiguous jobs, wrong identities and malformed
timestamps fail observation. Forgejo 17 optional dates may be explicit null: these normalize to zero
and cannot prove payload start or completion; a missing date field still fails. No database tables or Runner token columns are inspected.
The prior 15.0.7/SQLite results remain historical; the updated fixture needs new native acceptance.

The synthetic Forgejo endpoint resides on the disposable execution host, so normal and idle
fixtures explicitly declare `internet_lan_host` egress with no ingress. This fixture placement
is separate from the production Module endpoint behind Traefik and does not establish the
production default-network gate. `--waiting-ttl` instead declares internet-only egress,
checks that a TCP-only probe to the synthetic endpoint times out, and observes a real unclaimed
job for the production 600-second waiting TTL. It requires unchanged creation time, complete
resource reclamation, persisted retry backoff and 30 seconds without recreation. It does not
shorten the clock or edit controller state. Run each mode with fresh private runtime paths.

`--container-build` runs a separate real workflow with a digest-pinned amd64 Docker CLI
image. With no Secrets, checkout or privileged options, it builds a scratch image from a
local marker, inspects its label, copies the marker back from a stopped container and checks
exact bytes. `--org-scope` selects a fixed test organization instead of the repository scope.
Organization reclamation uses the organization Runner endpoint directly; the default repository
list does not include organization registrations. The unauthorized personal repository must
still receive no Runner. This mode reports its
scope and build coverage explicitly and does not claim the crash matrix or Core switch test.

The optional `--idle-baseline` mode creates no workflows. It records a 60-second Forgejo baseline
with Actions disabled, restarts that same private server with Actions enabled, observes two actual
controller reconciliation cycles, then samples the controller for at least 1800 seconds. The native
process writes only queue request timestamps while forwarding the original HTTP requests unchanged.
The gate checks RSS <=128 MiB, average single-core CPU <=1% (including reaped CLI child CPU), no queue
request interval below 10 seconds, and empty Runner/instance/root-disk inventories throughout. Raw
resource samples and timestamp-only queue observations are retained separately from configuration
and credentials. This mode requires the current native controller test executable and enough owner
time for the 30-minute gate; failed reconciliation logs also fail the observation; normal workflow timeouts remain unchanged.
The job image is a
verified amd64 BusyBox manifest pinned by digest at the reachable ECR public registry, not a mutable
Docker Hub tag. External registry reachability is separate from Incus isolation and image acceptance.
The current fixture uses the production controller's bounded stdin trust projection. It does not
push a certificate into the guest or run update-ca-certificates there. Only the one-job process receives
a temporary CA bundle; guest system roots and the engine/workflow trust are unchanged. TLS validation
and Incus fences remain mandatory. This requires a newly baked recipe containing the fixed input helper;
older image/fixture results do not establish the new public-trust path.

These are explicit administrator tests inside a **disposable QEMU VM** whose
cloud-init instance ID matches `anas-runner-bake-<six lowercase letters/digits>`.
They reject the physical business host, another instance ID and any VM with a
Docker socket/data root. Do not use existing business Docker as the execution
environment. Record its physical-host baseline separately before and after the VM.

## Real copy-generator regression

Generate the actual default recipe with the repository release tool, then run
the following only inside that identified VM with distribution-provided
distrobuilder and squashfs-tools already installed:

```sh
sudo python3 test-env/scripts/test-distrobuilder-copy-native.py \
  --vm-id anas-runner-bake-abc123 \
  --recipe /absolute/generated-runner-recipe.yml \
  --report-root /absolute/new-copy-report
```

This uses a tiny synthetic rootfs to isolate the copy-path bug. The old bare
`forgejo-runner` source must fail, and the generated `sources/forgejo-runner`
source must produce exactly the frozen input bytes in a real squashfs image.
Both controls are required. This is **not** a complete Runner image, Debian
bootstrap, signature validation or one-job result.

## Real resolver-hook regression

The generated recipe must not replace the build chroot's resolver. With the
same disposable-VM guard and a new report directory, run:

```sh
sudo python3 test-env/scripts/test-distrobuilder-resolver-native.py \
  --vm-id anas-runner-bake-abc123 \
  --recipe /absolute/generated-runner-recipe.yml \
  --report-root /absolute/new-resolver-report
```

The old post-files `ln -sf` must fail, while the new guest tmpfiles rule must
pack successfully and create the expected resolver symlink when applied to the
extracted test root. This synthetic rootfs does not establish guest DNS or a
complete Runner image.

## Actual baked-image smoke

### Debian bootstrap trust on the build VM

The Debian debootstrap recipe needs the build distribution's official
`debian-archive-keyring` package **before** invoking `incus-image-artifacts build`.
Installing Ubuntu's own keyring, enabling HTTPS, or comparing hashes from the
same download is not a substitute. This applies to Ubuntu release builders too;
the default recipe still bootstraps Debian. Install the prerequisite only inside
the explicitly identified disposable build VM, not on the physical Docker host.

The release CLI checks the fixed root-owned, non-writable, single-link keyring
and rejects verification-skipping or ambiguous Debian source declarations before
reserving a build revision. The actual bootstrap signature verification must
still succeed: a file-presence check or a zero builder exit is not that evidence.
A regular `.gpg` file and the official package's exact relative
`.gpg -> debian-archive-keyring.pgp` sibling alias are supported. The latter is
opened through the verified directory descriptor, with no-follow checks on the
regular target and identity rechecks on the alias. Absolute, parent-directory,
different-name or chained links, writable targets and additional hardlinks are
not accepted. Do not manually replace package files to bypass the preflight.
A reported skipped-signature warning cannot become a successful release merely
because later hooks or image packing complete. Failed output and an empty export
stream are not candidates for the image or one-job gates.

### Runtime staging and execution

Before creating runtime directories or changing the daemon, the harness checks that `/run` has space for
both measured image parts plus 16 MiB of headroom. Retaining previous runtime copies can otherwise exhaust
the VM's tmpfs even when its disk has ample free space. This check does not reserve capacity against other
processes. Staging files and private inputs still require owner-controlled teardown; the final
`owned_baked_image_daemon_resources_removed` event refers only to the Incus objects, not those files or the VM.

The failure diagnostic also filters `systemctl list-jobs` to the fixed Podman/network-online boot dependency
names. This distinguishes a queued service from a completed launch; it does not prove the cause of a failed
engine or turn the failed smoke test into success.

First complete a real `incus-image-artifacts build` and `export` into a fresh
private directory. Keep the independently recorded build fingerprint, tool and
Runner input digests, original recipe and immutable archive. A cancelled attempt
is not an image and must not be silently retried with the same revision.

Compile `internal/computeclient` tests for native Linux amd64, the actual Incus
Provider and `cmd/test2json`. The gate requires an empty Incus daemon in that
disposable VM, with `dnsmasq-base` and a btrfs-capable kernel. Run:

```sh
sudo python3 test-env/scripts/server-incus-runner-image-e2e.py \
  --vm-id anas-runner-bake-abc123 \
  --provider /absolute/provider \
  --tests /absolute/computeclient.test \
  --test2json /absolute/test2json \
  --exported-image /absolute/exported-image \
  --expected-fingerprint '<independently recorded 64-hex bake fingerprint>' \
  --report-root /absolute/new-runner-report
```

It checks real split-file hashes, supplies them at the Provider's fixed private
runtime paths, and requires actual import, repeated ensure and inspect. The
product shared client then creates and starts the baked image under a restricted
container lease. The real Runner binary, one-job flags and access by
`runner-agent` to a rootless Podman API must all work. `runner_events_passed` requires one run and one
pass for every fixed parent/subtest in the expected package, followed by one package terminal pass.
It rejects missing runs, duplicate passes, another package, out-of-order completion, malformed events,
any skip/failure and a nonzero process exit. An older set-of-pass-labels check is not equivalent; the
pure validator may also be applied to original archived JSONL without changing that evidence.
Test code does not override the Provider's
declared profile or grant devices. The current container profile explicitly permits inner OCI namespaces;
the native `provider-namespace-fence` subtest requires that policy and also rejects privileged/raw/host
disk/character-device requests through the restricted client. This is a declared capability change, not
a claim that all kernel permissions stayed identical to the earlier blocked-nesting profile.

This uses the supported explicit-fingerprint configuration, not a forged signed
catalog. It neither creates a real Forgejo job nor replaces the full one-job,
cancel/crash/registration cleanup matrix. Cleanup refuses unknown instances or
images and removes only the fixed test objects; private runtime credentials and
the disposable VM still need owner-controlled teardown after reports are saved.
The September 22 recovery completed the actual `lab-r4` bake, archive, export
and repeat-build reuse. Its Provider import and restricted-container boot
passed, as did the real Runner 13.2.0 and one-job CLI checks. The rootless engine
API check exited 125, so the overall baked-image smoke **failed**. The recorded
archive is retained for byte-identical restoration; do not rebuild that revision
or relax project/device restrictions to mask the unresolved failure. See the
[recovery review](https://github.com/anas-project/ANAS/blob/9a6921a1/dev-docs/reviews/2026-09-22-incus-runner-build-recovery.md).

## Real scoped Forgejo API, independently of image boot

`server-forgejo-runner-api-e2e.py` uses the same exact disposable QEMU identity
but must run as the ordinary `anas-test` user, not root. It starts a fresh
loopback-only Forgejo with SQLite (version given by `--forgejo-version`;
the guest needs `git`), generates a temporary credential outside
argv, and runs the production client's repository/organization API tests:

```sh
python3 test-env/scripts/server-forgejo-runner-api-e2e.py \
  --vm-id anas-runner-bake-abc123 \
  --forgejo /absolute/verified-forgejo-17.0.1 \
  --forgejo-version 17.0.1 \
  --tests /absolute/actions-controller.test \
  --test2json /absolute/test2json \
  --report-root /absolute/new-forgejo-api-report
```

Port 13000 must be free. The script refuses pre-existing report/state paths and
checks that registrations are absent after the test. It stops its own process
and removes temporary credential/configuration files; the disposable database
and logs remain private until the VM owner collects non-secret reports and
tears down the VM. This API gate passed with the final nullable-array-compatible
client. It is not a real workflow, the production database matrix, a controller
crash test or a signed release.

## Engine-readiness diagnostics and token-admission tests

The native image gate now retries actual rootless API reads within 35 seconds,
with a three-second deadline per command, rather than assuming service readiness
from the guest entrypoint's existence. On failure it makes two fixed read-only
observations: selected `anas-podman.service` properties and up to 40 journal
lines. Only bounded enums, integers and fixed diagnostic labels are logged;
raw journal text is never printed. Labels describe observations, not proven
causes, and cannot override a failed or missing native pass event. This gate
can run against restored immutable `lab-r4` without altering its image or policy.

Run the separate, unprivileged starter admission checks with:

```sh
python3 -m unittest discover -s test-env/scripts -p 'test_forgejo_runner_start.py'
```

The test executes the actual starter file, intercepts the first filesystem
effect, and uses the installed coreutils timeout with mocked service commands.
It verifies unread token input, failed/rootful/malformed results, delayed
readiness, a real timed-out probe, and the existing active-job behavior. No
Docker, Incus, root privileges, network or real /run writes are required. The
test is included in CI. Passing it does not establish real engine/one-job
operation or rebuild the archived candidate. This continuation's native rerun
remains pending because SSH to the selected physical host did not complete.
