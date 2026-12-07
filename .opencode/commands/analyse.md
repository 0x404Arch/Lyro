---
description: Analyze the Lyro codebase without modifying files
---

Perform a read-only analysis of the Lyro project.

User context: 
$ARGUMENTS

### Workflow

1. Read `AGENTS.md`.
2. Inspect the repository structure and existing implementation.
3. Review relevant agent definitions and skills.
4. Use the Explorer agent for repository investigation.
5. Consult Oracle for architectural concerns.
6. Coordinate through the Orchestrator.

### Analyze

- Project structure and package responsibilities.
- Existing Go implementation and code quality.
- Architecture alignment with HLD and LLD.
- Dependencies, configuration, and environment setup.
- CLI entry point and Cobra command structure.
- YouTube URL parsing and metadata integration.
- Genius search and lyrics retrieval integration.
- Error handling, logging, and context propagation.
- Test coverage and missing test cases.
- Security and maintainability concerns.

### Constraints

- Do not modify, create, or delete files.
- Do not install dependencies.
- Do not start implementation.
- Do not assume an API supports functionality without verifying it.

### Expected Output

1. Current project status.
2. Existing architecture.
3. Missing components.
4. Architecture gaps.
5. Technical risks and unresolved decisions.
6. Recommended implementation sequence.
7. Suggested next command.

Keep findings specific to the actual repository. Do not invent implementation details.
