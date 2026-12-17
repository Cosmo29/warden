# 02 — Tech stack

Exact versions are pinned in `go.mod`, `package.json` and compose files. Check each library's latest stable release when adding or upgrading a dependency.

| Layer | Tech | Why |
|---|---|---|
| **Gateway language** | Go 1.24+ | Fast, small memory, great concurrency, used by real proxies (Caddy, Traefik) |
| HTTP router | `go-chi/chi/v5` | Thin wrapper over `net/http` with standard middleware |
| Config | `knadh/koanf` (YAML + env) | Layered config, typed structs |
| Validation | `go-playground/validator/v10` | Validate config and request structs |
| Logging | `log/slog` (stdlib) | Structured JSON logs, no dependency |
| Postgres driver | `jackc/pgx/v5` + `pgxpool` | Fastest Go PG driver, connection pool |
| SQL codegen | `sqlc` | Type-safe queries from SQL |
| Migrations | `golang-migrate` | Versioned up/down migrations |
| Redis | `redis/go-redis/v9` | Pipelining, Lua scripts |
| Circuit breaker | `sony/gobreaker/v2` | Battle-tested breaker |
| NATS | `nats-io/nats.go` (JetStream) | Async event bus |
| Tracing / metrics | OpenTelemetry Go SDK + `otelhttp` | Vendor-neutral standard |
| Metrics export | Prometheus client (via OTel or `client_golang`) | Grafana dashboards |
| gRPC | `google.golang.org/grpc` + `buf` | Fast internal calls, schema-first |
| JSON Schema | `santhosh-tekuri/jsonschema/v6` | Validate render blocks and tool args |
| Docker API | `docker/docker/client` | sandboxd creates containers |
| Sandbox runtime | gVisor (`runsc`) | Userspace kernel; strong isolation without KVM |
| MCP | Official MCP Go SDK (`modelcontextprotocol/go-sdk`) | Connect to MCP tool servers |
| Vector search | `pgvector` extension + `pgvector-go` | Semantic cache inside Postgres |
| Embeddings | `nomic-embed-text` via Ollama | Free, local, 768-dim |
| **Frontend** | Next.js 15 (App Router) + React 19 + TypeScript | Standard, streams well |
| Styling | Tailwind CSS + shadcn/ui | Quick, clean UI |
| Charts | Recharts | Renders chart blocks |
| Markdown | `react-markdown` + `remark-gfm` + `rehype-highlight` | Renders text blocks |
| Client storage | `idb` (IndexedDB) | Chat history in the browser |
| Web tests | Vitest + Testing Library + Playwright | Unit and end-to-end |
| **AI providers** | Groq (free), Gemini AI Studio (free), OpenRouter `:free`, Ollama (local), Mock | $0 AI spend, real failover |
| **Data** | Postgres 17 + pgvector | One DB for relational data and vectors |
| Cache / counters | Redis 7 (or Valkey) | Sub-ms counters |
| Event bus | NATS 2.x JetStream | Lightweight, simple to run |
| **Observability** | OTel Collector, Prometheus, Tempo, Loki, Grafana | Full free stack |
| **Testing** | `testing` + `testify`, Testcontainers-go, k6, Promptfoo | Unit, integration, load, evals |
| Lint | `golangci-lint`, ESLint, `buf lint` | Code quality in CI |
| **DevOps** | Docker, Docker Compose, Make, `air` (live reload) | Local dev |
| CI | GitHub Actions | Free for public repos |
| Registry | GitHub Container Registry (ghcr.io) | Free image hosting |
| **Cloud** | k3d (local), k3s (server) | Real Kubernetes, lightweight |
| Packaging | Helm | Templated k8s manifests |
| GitOps | Argo CD | Git push becomes a deploy |
| IaC | Terraform (OpenTofu also fine) | Servers as code |
| TLS | cert-manager + Let's Encrypt | Automatic certificates |
| Internal mTLS | cert-manager internal CA | Service-to-service auth |
| Secrets | Sealed Secrets or SOPS + age | Encrypted secrets in git |
| Exposure | Cloudflare Tunnel | Public demo without opening ports |
| Hosting | Oracle Cloud Always Free (ARM) or Hetzner (~€4–5) | Cheap always-on server |
| **Stretch** | Firecracker, vLLM, KEDA | microVM sandboxes, self-hosted inference |

## Why not X?

| Alternative | Why not (for v1) |
|---|---|
| LiteLLM / Portkey as the gateway | Large multi-provider proxies; Warden keeps a smaller Go core with explicit latency and security controls |
| Python/FastAPI gateway | Viable, but slower with a weaker concurrency model for a proxy. Python is used for evals and scripts |
| Kafka | Heavy to operate. NATS JetStream covers the event-bus needs |
| Separate vector DB (Qdrant) | pgvector is sufficient and avoids another service |
| Service mesh (Istio/Linkerd) | Overkill for v1; mTLS is handled with cert-manager |
| Firecracker first | Requires KVM, which most low-cost VMs lack. gVisor first, Firecracker as a stretch goal |

## Development environment (Windows)

- Use **WSL2 Ubuntu 24.04** for everything (Go, Docker Engine, make). Keep the repo inside the WSL filesystem (`~/code/warden`), not under `/mnt/c`, because file I/O there is much slower.
- Install **Docker Engine inside WSL2** (not only Docker Desktop) so the gVisor `runsc` runtime can be used for sandboxes.
- Editor: VS Code with the WSL extension, or any editor running inside WSL.
- Ollama: install on Windows (uses the GPU if available) and reach it from WSL at `http://host.docker.internal:11434` or the Windows host IP. Alternatively, run it inside WSL.
