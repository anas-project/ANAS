# Unreleased

### Fixed

- Add superuser password rotation by credential, module and deployment scope; keep administrator and application passwords out of process arguments.
- Fix one-second readiness handshakes misclassifying an available database during password probes under emulation or host load.
- Preserve unavailable status for read-only credential command timeouts so the existing ready barrier retries cold startup; timed-out password mutations still fail the transaction.
