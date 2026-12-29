# Unreleased

### Added

- The console now has an “Open” link to this Module's web interface. It appears after the next deployment.

### Changed

- Apply capacity and user policy defaults when omitted. Correct memory, disk and file retrieval rate units.
- Use the same pinned Gopeed v2 UI and engine. Provision a private instance on first access, enforce per-user and aggregate transfer limits, and preserve download state across stops and restores.
- Status, access recovery and seeding management follow the system theme. Opening the seeding page does not start the engine. Load the service explicitly.
