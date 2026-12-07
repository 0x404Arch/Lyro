---
description: Perform a code quality and architecture review
---

Review the following implementation or code changes.

Review scope:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant architecture documentation.
2. Inspect the affected source files.
3. Compare the implementation against the intended requirements.
4. Use Reviewer as the primary review agent.
5. Consult Oracle for significant architectural concerns.
6. Use Tester when additional validation is required.

### Review Categories

#### Correctness
- Does the implementation satisfy the requirements?
- Are there logical errors or incorrect assumptions?
- Are edge cases handled?

#### Architecture
- Are package boundaries respected?
- Is business logic separated from infrastructure?
- Are interfaces introduced at appropriate boundaries?
- Is there unnecessary coupling?

#### Go Best Practices
- Is error handling correct?
- Is context propagation handled properly?
- Are resources closed appropriately?
- Are goroutines and shared state managed safely?
- Are exported APIs documented where appropriate?

#### Security
- Are secrets protected?
- Is input validated?
- Are HTTP requests and external responses handled safely?
- Are there unsafe assumptions about third-party APIs?

#### Performance
- Are there unnecessary network requests?
- Are operations blocking unnecessarily?
- Is memory usage reasonable?
- Are timeouts and cancellation supported?

#### Testing
- Are important paths covered?
- Are failure scenarios tested?
- Are tests deterministic?
- Are mocks and test fixtures appropriate?

### Review Rules

- Be critical and evidence-based.
- Do not modify files.
- Do not report stylistic preferences as critical bugs.
- Do not invent issues.
- Include file paths and line references wherever possible.

### Expected Output

Classify findings as:

- Critical
- High
- Medium
- Low
- Informational

For each finding provide:

1. Location.
2. Problem.
3. Why it matters.
4. Recommended fix.

Finish with:

- Overall assessment.
- Blocking issues.
- Recommended actions.
- Approval recommendation.
