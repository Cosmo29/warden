# 03 — Repository structure

```
warden/
├── README.md
├── LICENSE
├── CONTRIBUTING.md
├── SECURITY.md
├── Makefile
├── go.mod / go.sum
├── .golangci.yml
├── .env.example               # never commit .env
├── buf.yaml / buf.gen.yaml
├── sqlc.yaml
│
├── cmd/                       # one main package per binary
│   ├── gateway/main.go
│   ├── toolhub/main.go
│   ├── sandboxd/main.go
│   ├── egress-proxy/main.go
│   ├── worker/main.go
│   └── wardenctl/main.go      # CLI: create tenant, issue key, etc.
│
├── internal/                  # private Go packages
│   ├── config/                # typed config loading and validation
│   ├── server/                # HTTP server setup, middleware chain, graceful shutdown
│   ├── middleware/            # requestid, recover, logging, otel, cors
│   ├── auth/                  # API key parsing, hashing, lookup, LRU cache
│   ├── ratelimit/             # Redis token bucket (Lua) + local fallback
│   ├── budget/                # cost estimation, Redis counters
│   ├── guard/                 # guardrails: pii, injection, secrets, classifier
│   ├── cache/                 # exact (Redis) + semantic (pgvector)
│   ├── router/                # aliases, candidates, health, quota tracking
│   ├── provider/              # Provider interface + adapters
│   │   ├── provider.go
│   │   ├── openai_compat/     # Groq, OpenRouter, Ollama share this
│   │   ├── gemini/
│   │   └── mock/
│   ├── chat/                  # the /v1/chat/completions handler, tool loop
│   ├── stream/                # SSE writer, chunk pipeline
│   ├── render/                # render block parser + schema validation
│   ├── tools/                 # toolhub client (gateway side)
│   ├── toolhub/               # toolhub server: registry, policy, MCP, dispatch
│   ├── sandbox/               # sandboxd: pool, docker runtime, limits
│   ├── egress/                # egress proxy logic
│   ├── events/                # NATS publisher with ring-buffer fallback, event types
│   ├── store/                 # sqlc generated code + repo wrappers
│   ├── admin/                 # admin API handlers
│   ├── telemetry/             # OTel setup, metric definitions
│   └── testutil/              # shared test helpers, fixtures
│
├── proto/warden/v1/           # gRPC definitions
│   ├── toolhub.proto
│   └── sandbox.proto
├── gen/                       # generated code (buf) — committed
│
├── db/
│   ├── migrations/            # 0001_init.up.sql / .down.sql ...
│   └── queries/               # sqlc query files
│
├── config/
│   ├── gateway.example.yaml
│   ├── providers.example.yaml
│   └── tools.example.yaml
│
├── schemas/render/            # JSON Schemas for render blocks (shared with web)
│   ├── chart.v1.json
│   ├── table.v1.json
│   ├── card.v1.json
│   ├── steps.v1.json
│   └── code.v1.json
│
├── sandbox-images/            # Dockerfiles for sandbox runtimes
│   ├── python/Dockerfile
│   └── node/Dockerfile
│
├── web/                       # Next.js app
│   ├── app/
│   │   ├── (chat)/page.tsx
│   │   ├── admin/             # dashboard pages
│   │   └── api/               # BFF routes (proxy to gateway with server-side key)
│   ├── components/
│   │   ├── chat/
│   │   └── blocks/            # ChartBlock, TableBlock, CardBlock, StepsBlock, CodeBlock
│   ├── lib/
│   │   ├── sse.ts             # SSE parser
│   │   └── render-types.ts    # generated from schemas/render
│   └── tests/
│
├── evals/                     # promptfoo configs + datasets
│   ├── promptfooconfig.yaml
│   ├── datasets/
│   └── redteam/
├── loadtest/                  # k6 scripts
│   └── chat_stream.js
│
├── deploy/
│   ├── compose/               # docker-compose.yml + grafana provisioning
│   ├── docker/                # Dockerfiles for each service
│   ├── helm/warden/           # Helm chart
│   ├── argocd/                # Argo CD Application manifests
│   └── terraform/             # server provisioning
│
├── docs/                      # this documentation
└── .github/workflows/
    ├── ci.yml                 # lint, test, build
    ├── eval.yml               # evals on PRs touching prompts/router/guard
    └── release.yml            # build + push images, bump Helm values
```

## Ports

| Service | Port | Protocol | Exposure |
|---|---|---|---|
| web | 3000 | HTTP | public (via ingress) |
| gateway | 8080 | HTTP/1.1 + h2c | public (via ingress) |
| gateway admin | 8081 | HTTP | internal only |
| toolhub | 9090 | gRPC (mTLS) | internal |
| sandboxd | 9091 | gRPC (mTLS) | internal |
| egress-proxy | 3128 | HTTP CONNECT | sandbox network only |
| Postgres | 5432 | — | internal |
| Redis | 6379 | — | internal |
| NATS | 4222 | — | internal |
| Ollama | 11434 | HTTP | internal |
| Grafana | 3001 | HTTP | internal (port-forward) |
| OTel Collector | 4317 / 4318 | OTLP gRPC / HTTP | internal |

## Metrics port

Each Go service exposes `/metrics` on its admin/internal port (gateway :8081, toolhub :9190, sandboxd :9191, worker :9192).
