# Repository instructions

## Scope and execution

- Server roles: `nans.lan` (SSH `nan@nans.lan`) is the test server; the user
  authorizes the server operations needed for end-to-end testing. `ln` is a
  production server running real workloads. Run Mail Module acceptance on
  `nans.lan`; this test authorization does not extend to changes on `ln`.
  Record test-server host snapshots for diagnosis, but do not block Mail
  acceptance merely because unrelated host services restart or change PID.
  Keep actual business assertions, failure evidence, and test-resource cleanup.
- Execute clear implementation requests directly. Resolve routine, reversible
  implementation details using repository conventions. Ask when missing
  information materially changes scope, product behavior, or external effects,
  or when the design confirmation rule below applies. Complete independent
  authorized work first.
- For review or proposal requests, deliver findings and recommendations without
  applying implementation changes unless requested.
- Preserve unrelated working-tree changes. When the user explicitly requests
  "git 提交", commit this task's changes and merge its working branch into master.
  If the branch includes unrelated work, explain the scope conflict first.
- Prefer the simplest design that meets current requirements, correctness, and
  safety needs. Reuse existing code and keep added components, layers,
  configuration, and operational steps to a minimum. Do not build general
  frameworks for speculative future needs or sacrifice readability merely to
  reduce line count. Explain any new dependency.
- When a simple approach cannot meet a concrete requirement and the proposed
  design substantially increases the effort to understand or maintain it, obtain
  user confirmation before finalizing or implementing that part. Explain why the
  simple approach is insufficient, what complexity is added, the benefits and
  costs, and the recommended choice. Examples include a new standalone service,
  keeping data in multiple places synchronized, or multi-stage execution with
  failure recovery. Continue independent work while awaiting confirmation. Do
  not ask again for an explicitly confirmed design whose scope has not changed.
- If the current or proposed design is highly complex, obtain user confirmation
  before implementing it, even when no additional complexity is introduced.
  State the complexity level (low, medium, or high) and explain the assessment
  using concrete factors such as component count, dependencies, data flow,
  failure handling, and maintenance effort. For a highly complex design, explain
  the main sources of complexity and any feasible simpler alternative so the
  user can make an informed choice. Do not ask again if the user has explicitly
  confirmed the design and its scope and complexity have not materially changed.

## Requirements and documentation

- Keep detailed technical rules in the development standards; this file records
  cross-cutting working principles rather than duplicating those rules.
- Deliver research reports under docs/research/ as Markdown unless another
  format is explicitly requested. Put repository reviews and dated assessments
  under dev-docs/reviews/ using YYYY-MM-DD-topic.md filenames.
- Read dev-docs/requirements/index.md and dev-docs/plans/index.md before opening
  documents under them. Follow the relevant topic plan for implementation;
  acceptance criteria belong to the paired requirement matrix with stable IDs.
- Keep milestone checklists and blockers current. After changing requirements,
  milestone status, or document membership, regenerate the affected indexes with
  npm run docs:requirement-status and npm run docs:plan-status.
  Validate with docs:check-requirements, docs:check-requirement-status,
  and docs:check-plan-status as applicable.
- Changes to modules/, cmd/, internal/, or web/ that affect behavior must update
  the relevant documentation in the same change. Follow the documentation
  standard for source generation and bilingual pages; edit generator inputs,
  not generated mirrors.

## Verification and review

- Run relevant tests and required repository gates. Once they pass, repeat or
  broaden validation only when changes, failures, or unresolved risks justify it.
- Verify old review findings against current call paths. Distinguish observed
  defects, design debt, and unverified hypotheses. Report checks that failed or
  were not run; do not infer real-host acceptance from unit tests.
- Keep research and proposed architecture separate from implemented behavior.
- Record acceptance conclusions, tested source/artifact baselines, results by
  requirement ID, blockers, and next actions in the paired plan. Requirements
  define criteria; plans carry execution results. Do not create duplicate
  acceptance reports under reviews/.
- Acceptance succeeds only when every applicable criterion in the confirmed
  scope passes. Failed, blocked, and unexecuted criteria prevent completion and
  archiving. Reopen a completed plan when later verification fails an existing
  criterion, preserving the historical passing baseline.
- Fix failures against existing requirements without asking to add them again.
  Ask the user before adding newly discovered criteria, resolving material
  ambiguities, or narrowing acceptance scope; do not silently waive failures.
- Keep raw logs, screenshots, execution JSON, and retries outside tracked Git
  files. Preserve evidence locations and essential artifact/checksum summaries
  in plans. A Git-ignored local copy is not a shared durable archive. Remove
  reviews only after useful conclusions are absorbed and evidence is preserved.


## Responses

- Default to concise Chinese answers, leading with the result. Include material
  findings, verification limits, and outstanding agreed work.
- Use familiar, precise names in replies, proposals, documentation, and new
  naming. Common technical terms such as idempotency (幂等) need no explanation.
  Explain uncommon domain terms, coined names, and unfamiliar abbreviations in
  plain language at first use; add an example when useful. Avoid dressing up
  simple concepts with complex names. Preserve exact existing code and interface
  names, explaining them when needed.
- End final responses with a concise "下一步"; if no action is needed, say so.
