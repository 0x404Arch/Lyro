---
description: Create an implementation plan for a Lyro feature
---

Create a detailed implementation plan for the following feature.

Feature:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant project documentation.
2. Inspect the existing code before proposing changes.
3. Use Explorer to understand the affected packages.
4. Consult Oracle for architecture and design decisions.
5. Identify relevant skills and specialist agents.
6. Coordinate findings through the Orchestrator.

### Planning Requirements

Define:

- Problem statement.
- Feature requirements.
- Scope and non-goals.
- Existing components that can be reused.
- Components and packages that need modification.
- New interfaces, structs, and functions.
- Data flow and execution sequence.
- External API requirements, if applicable.
- Error handling and edge cases.
- Testing strategy.
- Security and performance considerations.

### Architecture Guidelines

- Follow the existing project architecture.
- Prefer simple, maintainable Go implementations.
- Keep business logic independent of CLI presentation.
- Use interfaces at meaningful integration boundaries.
- Avoid unnecessary abstractions and dependencies.
- Respect context cancellation for network operations.
- Do not introduce TUI functionality unless explicitly requested.

### Expected Output

1. Feature overview.
2. Proposed architecture.
3. Files to create or modify.
4. Implementation steps in dependency order.
5. Testing plan.
6. Risks and trade-offs.
7. Acceptance criteria.

### Constraints

- Planning only.
- Do not modify files.
- Do not implement the feature.
- Ask for clarification if a critical requirement is ambiguous.

Wait for approval before implementation.
