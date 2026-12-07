---
description: Write and execute tests for Lyro
---

Create or execute tests for the following scope.

Test scope:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant project documentation.
2. Inspect the implementation being tested.
3. Identify existing tests and test conventions.
4. Use Tester as the primary testing agent.
5. Coordinate with Programmer if implementation changes are required.

### Testing Strategy

Use Go's standard testing package unless the project already uses an established alternative.

Cover relevant cases:

- Happy paths.
- Invalid inputs.
- Empty or missing values.
- Boundary conditions.
- Network failures.
- Timeout and cancellation.
- Malformed external API responses.
- Unexpected provider responses.
- Error propagation.
- Regression scenarios.

### Testing Guidelines

- Prefer table-driven tests where appropriate.
- Use `t.Parallel()` only when tests are safe to run concurrently.
- Avoid depending on live external APIs in unit tests.
- Use mocks or HTTP test servers for external integrations.
- Keep test fixtures deterministic.
- Test observable behavior rather than private implementation details.
- Do not weaken assertions merely to make tests pass.

### Validation

Run:

1. Relevant package tests.
2. `go test ./...`
3. `go test -race ./...` where supported.
4. `go vet ./...` where applicable.

### Expected Output

- Tests created or modified.
- Behaviors covered.
- Commands executed.
- Passing and failing tests.
- Untested scenarios.
- Bugs discovered.

If a test exposes a production-code bug, report it and recommend a fix. Do not silently hide or skip failing tests.
