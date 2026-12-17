# Contributing to Warden

Thanks for your interest in contributing.

## Development setup

Setup instructions and conventions live in [`docs/`](docs/). Before starting, read:

- [`docs/01-architecture.md`](docs/01-architecture.md)
- [`docs/06-conventions.md`](docs/06-conventions.md)
- [`docs/07-testing-and-evals.md`](docs/07-testing-and-evals.md)

## Workflow

1. Open an issue describing the problem or feature before starting significant work.
2. Create a short-lived branch from `main`, for example `feat/sse-writer` or `fix/rate-limit-lua`.
3. Add or update tests for your change.
4. Run the test and lint targets before opening a pull request.
5. Keep pull requests focused and describe what changed, why, and how it was tested.
6. Use conventional commit messages: `feat(gateway): ...`, `fix(ratelimit): ...`, `docs: ...`, `test: ...`, `chore: ...`.

## Design changes

Significant architectural decisions are recorded as ADRs in [`docs/adr/`](docs/adr/) using the template in [`docs/adr/0000-template.md`](docs/adr/0000-template.md). Please open an issue or draft ADR before implementing a large design change.

## Security

Do not open public issues for security vulnerabilities. Follow [`SECURITY.md`](SECURITY.md).
