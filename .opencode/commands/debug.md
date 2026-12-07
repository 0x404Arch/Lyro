---
description: Investigate and fix a Lyro bug or unexpected behavior
---

Investigate the following bug or unexpected behavior.

Bug report:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant documentation.
2. Reproduce the issue if possible.
3. Inspect the relevant source code and execution flow.
4. Use Explorer to investigate the affected components.
5. Use Oracle if the root cause involves architectural decisions.
6. Use Programmer to implement an approved fix.
7. Use Tester to validate the fix.
8. Coordinate through the Orchestrator.

### Investigation

Determine:

- Expected behavior.
- Actual behavior.
- Reproduction steps.
- Relevant logs and error messages.
- Affected packages and functions.
- Root cause.
- Conditions under which the issue occurs.
- Potential side effects of a fix.

### Fix Guidelines

- Fix the root cause rather than masking symptoms.
- Prefer the smallest correct change.
- Avoid unrelated refactoring.
- Preserve existing behavior outside the affected scope.
- Add regression tests.
- Handle errors explicitly.
- Do not introduce unnecessary dependencies.

### Validation

After implementing the fix:

1. Run the relevant tests.
2. Run `go test ./...`.
3. Run `go vet ./...` where applicable.
4. Build the application.
5. Verify that the original issue is resolved.

### Expected Output

- Root cause.
- Files affected.
- Fix implemented.
- Regression tests added.
- Validation results.
- Remaining risks.

Do not claim the bug is fixed unless the relevant behavior has been verified.
