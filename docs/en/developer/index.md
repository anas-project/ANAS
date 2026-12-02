# Developer Guide

Identify the layer before making a change:

- the runner owns the Go CLI, resolution, planning, state, and lifecycle;
- a module is an independently released service unit with Compose, `module.yml`, and optional hooks;
- a contract defines stable communication across modules;
- a resource is persistent state managed through provider operations.

Read [repository layout](repository-layout.md), [module development](module-development.md), the
[normative Capability development standard](/developer/capability-development) (currently in Chinese), the
[Module design and release checklist](module-design-checklist.md), the
[Module upstream upgrade SOP](module-upgrade-sop.md), the
[Module upgrade checklist](module-upgrade-checklist.md), [testing](testing.md),
[ANAS, Module, and container releases](release.md), the
[documentation standard](documentation-standard.md), the
[requirement authoring standard (Chinese)](/developer/requirement-authoring) — how a traceable
requirement matrix is produced, what makes a statement a requirement, and how verification methods
are chosen — and the [architecture overview](/en/architecture/). The detailed Chinese design documents remain normative
while English translations are completed.

Modules that access personal or public files should read the [Samba FS file-access standard](samba-fs-file-access.md).
