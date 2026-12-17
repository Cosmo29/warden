# 06 — Conventions

## Go

**Layout**
- `cmd/<svc>/main.go` stays tiny: load config, build dependencies, call `run(ctx)`. All logic lives in `internal/`.
- One package per concept. No `utils`, `common` or `helpers` packages.
- Define interfaces **where they are used** (consumer side), and keep them small.

**Context and lifecycle**
- `ctx context.Context` is the first parameter of anything that does I/O.
- `main` creates a root context cancelled on SIGINT/SIGTERM (`signal.NotifyContext`).
- Graceful shutdown: stop accepting → wait for in-flight requests (max 25 s) → flush the NATS buffer → close pools.
- Every goroutine is started through an `errgroup.Group` or has an explicit stop channel. No fire-and-forget goroutines.

**Errors**
- Wrap: `return fmt.Errorf("load key %s: %w", prefix, err)`.
- Use sentinel errors for expected cases (`auth.ErrKeyNotFound`) and check them with `errors.Is`.
- HTTP handlers map domain errors to API errors in **one place**: `internal/server/errors.go`.
- Never `panic` in request code. Recover middleware catches panics, logs the stack and returns 500.

**Logging (`log/slog`)**
- JSON handler in prod, text handler in dev.
- Standard fields: `request_id`, `tenant_id`, `key_id`, `provider`, `model`, `duration_ms`, `err`.
- Levels: `Debug` (dev only), `Info` (lifecycle, one line per request), `Warn` (degraded, such as fallback used), `Error` (needs a human).
- **Never log**: API keys, prompt or response content (unless `WARDEN_LOG_PROMPTS=true`), tool args before redaction.

**Config**
- Precedence: defaults < YAML file < env vars (`WARDEN_GATEWAY__LISTEN=:8080`; a double underscore marks nesting).
- Secrets come only from env or files mounted by k8s Secrets.
- `config.Validate()` runs at startup. On invalid config the process exits non-zero with a clear message.

**HTTP**
- Server timeouts: `ReadHeaderTimeout 5s`, `IdleTimeout 120s`. No `WriteTimeout` on streaming routes; use per-request context deadlines instead.
- Request body limit: 1 MB via `http.MaxBytesReader`.
- Middleware order: recover → request-id → otel → logging → cors → auth → rate limit → handler.

**Concurrency**
- Protect shared maps with `sync.RWMutex`, or use `sync.Map` only when profiling justifies it.
- Use channels for ownership transfer and mutexes for shared state.
- Always run `go test -race`.

**Testing**
- Table-driven tests. Name them `TestThing_Condition_Expected`.
- Unit tests must not touch the network. Use interfaces and fakes.
- Integration tests use the build tag `//go:build integration` and Testcontainers.
- Golden files for SSE output go in `testdata/`.

## TypeScript / web

- `strict: true`, no `any` (use `unknown` and narrow it).
- Server Components by default. `"use client"` only for interactive parts.
- The browser never sees a Warden API key. The web app calls its own `/api/chat` route, which adds the key on the server (BFF pattern).
- Render block types are generated from `schemas/render`. Never hand-write them.
- Components: one per file, PascalCase. Hooks start with `use`.

## Protobuf / gRPC

- `buf lint` with the default rules. Package `warden.v1`.
- Never reuse or renumber fields. Deprecate instead.
- Every RPC has a deadline set by the caller.

## SQL

- Migrations are append-only: never edit an applied migration. Every `up` has a `down`.
- All queries live in `db/queries/*.sql` (sqlc). No ORM.
- Every query that filters by tenant must use an index that starts with `tenant_id`.

## Git

- Trunk-based: short branches such as `feat/sse-writer`, PR into `main`.
- Conventional commits: `feat(gateway): add SSE writer`, `fix(ratelimit): ...`, `docs: ...`, `test: ...`, `chore: ...`.
- PRs describe what changed, why, and how it was tested, with screenshots or benchmarks for UI and performance work.
- CI must be green before merge. Squash merge.
- Tag releases at each milestone.

## Naming

| Thing | Style | Example |
|---|---|---|
| Go package | short lowercase | `ratelimit` |
| Env var | `WARDEN_` + upper snake | `WARDEN_REDIS_URL` |
| Metric | `warden_<area>_<what>_<unit>` | `warden_gateway_overhead_seconds` |
| Span | `<component>.<operation>` | `gateway.auth`, `provider.call` |
| Redis key | `area:sub:{id}` | `rl:{key_id}` |
| NATS subject | `warden.<area>.<event>` | `warden.request.completed` |
| Docker image | `ghcr.io/<you>/warden-<svc>` | `warden-gateway` |
