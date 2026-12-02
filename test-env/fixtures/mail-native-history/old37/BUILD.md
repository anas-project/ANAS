# Historical schema37 source fixture

This is a public source asset for an isolated historical fixture, not a Mail runtime package. Do not place the old test ELF or any private runtime plan/credential/DSN/data in this directory.

## Fixed input

- Full source:1611 regular leaves,16,995,837 uncompressed file bytes.
- Archive:`source-sha256-4468fa6a41f24053cdef15c2f1e7442c9b167f6d4694a95991bab60be9bdbf5f.tar.gz`
- Archive SHA256:`4468fa6a41f24053cdef15c2f1e7442c9b167f6d4694a95991bab60be9bdbf5f`
- Original source manifest SHA256:`cfe8c6cd41f166596cc89d4b37611632f6d56f7c5fa04277248fa41825a2d5c9`
- Original selected2413 inputs and5 compiler tools:`selected-and-tools.json` (exact originalSHA `ff3c4f0e6166cbc8a9fc4eccff24c8cf92b614a887dceb3cdec20093df5c3e85`).
- Existing old Linux ELF (separate immutable acceptance artifact):SHA256 `783036562a5685aa620bf6be0844714f4f8004169725c1efad0e8de34e00f757`,35,543,981 bytes. It is deliberately absent from this source archive and the formal Mail package.

## Verify and reconstruct

Use an empty private directory. Reject unsafe/duplicate/nonregular archive members before extraction. The exact archive member set is source/<each relative leaf in source-manifest.json>; verify all1611 SHA256/size/mode values and the exact leaf set, including the old-only modules/mail/service/native_history_prepare37_test.go. The separate *.go.txt repository companion must equal this archived leaf. Never combine the source with the current39 tree or selectively discard historical files.

This archive was produced with lexically sorted paths, PAX regular members, original0600/0644 source modes, mtime/uid/gid=0, empty user/group and gzip filename, gzip mtime=0. The archive has been extracted once and every member compared with the original immutable source. Normalized archive header metadata does not change source bytes.

## Original offline compile record

Original host toolchain:go1.26.10.darwin-arm64. The5 exact tool hashes are in selected-and-tools.json. Target:GOOS=linux,GOARCH=amd64,CGO_ENABLED=0. Original explicit environment:GOTOOLCHAIN=local,GOPROXY=off,GOSUMDB=off,GOWORK=off,GOENV=off; GOROOT and GOMODCACHE point to the exact original distribution/cache. Original script removes MAIL_* and ANAS_TEST_* variables before compile.

From the extracted source root, the original compile-only commands are:

```text
<exact-go> list -mod=readonly -deps -test -json ./modules/mail/service
<exact-go> test -mod=readonly -vet=off -c -o <new-output>/linux-service.test ./modules/mail/service
```

Each original command had120 seconds. They do not run the Go tests. The actual original compile returned0 in5.113103 seconds. Original result SHA256:`70eb0d9011247893e0fee9ea889142981db88bd63a80de09f8a521d5522dbc8f`; original compiler script SHA256:`ea84a7972a427691fd0d067b158e448c0a732daebf5d57aa36278c8530f56bd0`. This asset creation performs neither command.

The original selected roots divide into577 repository inputs,1317 toolchain files,518 module-cache files and1 compiler-generated Go-build-cache input. Relative paths within the repository are the archive leaves; the original selected record retains absolute host roots as historical evidence. For a new build, verify the exact toolchain/modules and record a new actual selected closure, including its generated test input. Do not substitute current39 cached source.

Source-byte reproducibility is established by the complete source asset. Identical ELF bytes at a relocated path are not promised: the original command did not explicitly use -trimpath and inherited environment was not a complete hermetic build specification. Any newly compiled ELF is a separate artifact requiring full source/selected/tool/result verification, never an implicit replacement for783036. A durable location for the existing old acceptance ELF must be explicitly recorded before runtime staging.

## Scope

Only the old37 preparer selector executes this source in its own isolated historical phase. Current39 normal migration and the original full service native parent use their own final39 input/ELF. This source asset proves no native/PG/public runtime outcome, and never authorizes a scope launch.
