# ANAS, Module, and container releases

ANAS has two release paths. Core binaries are released from the dedicated `anas-release` branch with an automatically
incremented or explicitly selected SemVer. Module
bundles, derived container images, and pinned upstream mirrors are released together from
`image-release`. The [Chinese release guide](../../developer/release.md) is the normative, detailed
runbook.

## Changelogs

Both release lines process changelogs; the rules are in the [changelog standard](/en/developer/changelog-standard). Three points matter at release time:

- **Unreleased content lives in `master.md`** — under `docs/changelog/` for Core and `modules/<name>/changelog/` for Modules, in Chinese and English. Whoever merges a branch back into `master` summarizes the user-visible changes it introduces; individual commits are not required to carry entries.
- **The release pipeline performs the rename; do not rename locally.** The target filename depends on the release identity: a Module's `revision` is computed in `prepare` and the Core version by `scripts/ci/anas-release-version.sh`, neither of which exists before the release branch is pushed. The pipeline renames the file, recreates an empty `master.md`, and pushes the result back to `master`.
- **Tidy up before pushing the release branch.** Read through the entries accumulated this round, merge duplicates, make wording consistent, and drop entries that were changed and then reverted. Entries summarized independently by separate branches are not guaranteed to be coherent.

A release aborts and creates no tags when a component in the batch has no entries and was not classified as a repackage. Modules repackaged only because `shared_contexts`, the packager, or catalog entries changed are classified automatically and need no manual entry or waiver.

## ANAS Core

The first automatic `.github/workflows/anas-release.yml` publication is `0.1.0`. Later automatic
releases use the latest stable `vMAJOR.MINOR.PATCH` tag as the version source of truth and increment
patch by default. `scripts/ci/anas-release-version.sh` owns this calculation and has an isolated
fixture test.

Only the `anas-release` branch triggers an automatic Core publication. A push changing
`cmd/anas/`, `cmd/anas-helper/`, `internal/`, `install.sh`, `go.mod`, `go.sum`, or the Core release build and installer
test scripts starts the workflow. Neither a `master` push nor the
Module/container workflow triggers a Core release, so the two release paths advance independently.
Every run pins the triggering commit SHA, so a later branch update cannot change a queued build.

Development lands on `master`. Promote the selected, tested `master` commit to `anas-release` by PR
or fast-forward when Core is ready to publish:

```bash
git fetch origin
git switch anas-release
git merge --ff-only origin/master
git push origin anas-release
```

Create `anas-release` once from a verified `master` commit. It is a release gate rather than a
development branch and must not be synchronized back into `master`. If `master` contains commits
that are not ready, merge an explicit candidate into `anas-release` by PR instead of advancing it to
all of `master`.

An automatic run succeeds without publishing when the latest Core tag already identifies the
target commit or no Core input changed since the previous stable Core tag. Runs are serialized and
an immutable tag can never be replaced.

For explicit control, manually dispatch `ANAS release` from `anas-release`. Leave `version` empty to use
the selected `patch`, `minor`, or `major` increment, or provide an exact SemVer. Stable versions
cannot move backwards and a tag that identifies another commit cannot be reused:

```bash
# First release resolves to 0.1.0 when no Core tag exists.
gh workflow run anas-release.yml --ref anas-release -f version= -f bump=patch -f prerelease=false

# Request an exact release.
gh workflow run anas-release.yml --ref anas-release -f version=0.2.0 -f bump=patch -f prerelease=false
```

The publishing run executes `go test ./...`, cross-compiles static Linux binaries for `amd64` and
`arm64`, creates `anas_linux_amd64.tar.gz`, `anas_linux_arm64.tar.gz`, and `SHA256SUMS`, then
publishes an immutable GitHub Release. Each archive contains `anas`, `anas-helper`, and
`release.json`; the build runs `anas version --json` natively or through QEMU and compares its
version, commit, and release-commit timestamp with both the manifest and release decision.
`.github/workflows/anas-cnb-release.yml` verifies that CNB's
tag identifies the same commit. A new tag starts CNB's trusted `tag_push`; a historical repair uses
a temporary same-name branch and `branch.create`. The CNB pipeline downloads and verifies the exact
GitHub assets, then creates the Release and attachments with its short-lived token. CNB does not
rebuild the binaries. GitHub performs a final read-only OpenAPI and SHA-256 verification, failing on
any mismatch.

Repair or backfill an existing release idempotently with:

```bash
gh workflow run anas-cnb-release.yml \
  --ref anas-release \
  -f tag=v0.1.0 \
  -f commit=
```

An empty `commit` is resolved from the immutable tag. A temporary CNB repair branch is removed only
after verification succeeds. Repository-level `cnb-sync.yml` still mirrors all refs after the
complete Core workflow succeeds.

Release ldflags embed the version, source commit, and deterministic release-commit timestamp rather
than the wall-clock start of CI. Release builds expose that identity through:

```bash
anas version
anas version --json
```

Core archives do not embed Modules; Modules have independent versions and OCI identities.

## Module and container transaction

`.github/workflows/container-images.yml` handles the complete release transaction. The catalogs are:

- `.github/modules.json`: every first-party Module artifact repository, supported hook platform, and
  shared build context;
- `.github/images.json`: ANAS-derived image builds;
- `.github/mirrors.json`: unchanged upstream images pinned by digest.

Every standard run selects all Modules marked `status: release`, including unchanged versions, and their images and mirrors. Existing fixed tags are verified and missing copies are restored. Targeted recovery accepts only a release Module.

A pull request targeting `image-release` calculates candidate revisions and builds validation
artifacts without publishing. A push to `image-release` commits generated metadata, publishes to
GHCR and CNB, verifies both sides, creates successful-release tags, and fast-forwards the released
commit to `master` only after every required artifact succeeds.

## Release identity and context

Each Module release is `<version>-r<revision>`. New Modules and version changes keep the declared
revision. New versions usually start at `1`, but tested candidates may retain a higher revision;
gaps are allowed. For the same version, a change to
the Module runtime directory, its declared shared contexts, its modules/images/mirrors catalog
entries, or the established packager implementation uses the greater of the declared revision and
the last successful revision plus one. Repeated calculation keeps that result: a tested r12 after
released r7 stays r12, while a declaration still at r7 advances to r8. With unchanged runtime context,
the successful baseline revision is retained; editing only the revision does not trigger a release. README files,
Module/Contract technical documentation, Contract `documentation.yml`, localization inventory,
tests, caches, and local build residue do not increment it. The calculator normalizes the top-level
manifest revision and catalog-owned Compose image tags because they are generated results, then
regenerates parameter-table machine columns, all four bilingual Module documents, the global Module
catalogs, configuration statistics, architecture tables, localization summaries, and the inventory
golden. New parameters must already have reviewed bilingual Purpose text in all four tables; release
automation never invents that meaning. The workflow stages the generator's complete
`--print-managed-files` set, commits it with manifest/Compose/localization revision projections, then
requires a clean worktree and a second `--check`. A YAML service-level check verifies every reference
to a catalog-owned image; a tag in a comment cannot satisfy an active service reference.

Version strings accept unquoted, single-quoted, and double-quoted YAML forms. Quotes are not part
of the release identity or image tag; revisions must remain positive integers. Current files and
the successful baseline use the same parsing rule, leaving correct existing projections unchanged.

The Bot pushes this prepared commit to `image-release` before artifacts are built, and every build
uses that exact commit. A failed build therefore leaves the candidate commit available for an
idempotent retry but creates no successful-release tag and does not update `master`. After all
artifacts succeed, the workflow fast-forwards `master` and synchronizes the Git refs to CNB. Branch
divergence fails; the workflow never force-pushes.

Preview or verify the result locally:

```bash
bash scripts/ci/module-revisions.sh --base <successful-release-sha> --print
bash scripts/ci/module-revisions.sh --base <successful-release-sha> --check
bash scripts/ci/module-revisions-test.sh
```

Successful publication records:

```text
image-release/<run>-<attempt>
module-release/<run>-<attempt>
module/<name>/<version>-r<revision>
```

## Module bundles

One reproducible bundle contains `package.yml`, `module.yml`, Compose, runtime/build files,
providers/assets, runtime Contract schemas, hook source, and precompiled Linux `amd64` and `arm64`
hooks. A command-bearing Module also carries its command source and precompiled executor for both platforms. It excludes README, Module/Contract technical documentation, Contract `documentation.yml`,
localization inventory, tests, caches, and host build residue.

```bash
go run ./cmd/package-module \
  --module nextcloud \
  --platform all \
  --output dist/nextcloud.tar.gz
```

Artifacts are published without `latest`:

```text
ghcr.io/anas-project/anas-module-<name>:<version>-r<revision>
oci.cnb.cool/anas.dev/anas/anas-module-<name>:<version>-r<revision>
```

CNB serves Module bundles and the stable catalog at oci.cnb.cool. Container images remain on docker.cnb.cool. Upgrade Core before refreshing Modules if the CN source still uses the old catalog.

The active `modules` list contains only current releases. Historical entries stay in `retained_modules` for version lookup and recovery, keeping obsolete contracts out of new workspaces.

Both registries must expose the expected artifact/layer media types and the same manifest digest.
The discovery catalog keeps an immutable `sha-<release-commit>` snapshot and a mutable `stable`
pointer; historical versions remain authoritative in each Module repository's standard tag list.

## Container linkage

When an owned image build context changes, CI builds the new image and copies it from GHCR to CNB.
When only Module metadata, Compose, a hook, or shared hook input changed, CI reuses the previous fixed
image manifest under the new Module revision tag instead of rebuilding identical content. Module
packaging begins only after every referenced fixed image exists in both registries.

Pinned upstream mirrors use `anas-mirror-<software>:<fixed-version>`. They are validated against the
catalog digest, copied unchanged, and restored from either registry when only one side exists. Each
mirror must be referenced by an active Compose service for a registered Module or by an effective
`FROM` instruction in that Module's registered derived-image Dockerfile; comments and plain text do
not count as references.

## Source profiles

```yaml
module_source: official       # GHCR primary, CNB fallback
# module_source: official-cn  # CNB primary, GHCR fallback
# module_source: cn           # alias for official-cn
```

`official-cn`/`cn` automatically persists `global.chinese_speedup: true` when the user did not set
it. Explicit `false` wins, allowing CNB Module retrieval without changing runtime image/download
defaults. The CLI lists Registry tags, installs verified bundles into the content-addressed cache,
and records OCI/content digests in the lock. Local Module roots remain development overrides.

## First publication

The upgrade catalog validates `no_prior_release` against the successful release
baseline. A Module counts as never published when no `module/<name>/<version>-rN`
tag is reachable from that baseline, even if its manifest is already in the
baseline tree. A published Module must register an upgrade from its newest
published release. A published Module whose current `status` is not `release`
is not published: the catalog keeps its last published release and the gate
asks for no upgrade case until it returns to `release`. The config fixture gate always tests the current endpoint. It marks
the old endpoint as not applicable only when every target in a suite is absent
from that exact baseline and its first-release entry validates; this is never
an upgrade pass. Mixed new/existing targets still require the old CLI import.
Keep existing modules on an IAM topology supported at both endpoints rather
than skipping them to introduce a new IAM. This check does not replace real
installation, data upgrade, rollback, recovery or session acceptance.

```bash
bash scripts/ci/module-upgrade-fixture-compatibility-test.sh
bash scripts/ci/module-upgrade-fixture-compatibility.sh image-release/46-2
```

Create `image-release` once from `master`, then dispatch **Module and container artifacts** from that
ref with `module=all`. Later releases merge the intended `master` state into `image-release`.
Single-Module manual dispatches are repair operations and do not advance the global successful base.

Publishing requires repository/package write permission and `CNB_REGISTRY_TOKEN` for CNB
artifacts. The GitHub `CNB_TOKEN` needs CNB repository-code read/write and Release read access for
ref synchronization and verification; a trusted CNB build receives short-lived `repo-release:rw`
for Release creation and attachment upload. The workflow never force-pushes.
