# Progress

Tick each task when it's merged with CI green **and** you've written its note in `docs/notes/`.

## P0 — Setup
- [ ] P0-T01 Machine setup
- [x] P0-T02 Repo skeleton
- [x] P0-T03 Makefile
- [x] P0-T04 Compose infrastructure
- [x] P0-T05 Hello gateway
- [ ] P0-T06 CI
- [ ] P0-T07 ADR-0001

## P1 — Gateway MVP
- [ ] P1-T01 Typed config
- [ ] P1-T02 Middleware chain
- [ ] P1-T03 DB and migrations
- [ ] P1-T04 API keys + wardenctl
- [ ] P1-T05 Provider interface + mock
- [ ] P1-T06 SSE writer
- [ ] P1-T07 OpenAI-compatible adapter
- [ ] P1-T08 Gemini adapter
- [ ] P1-T09 Chat handler
- [ ] P1-T10 Web chat UI
- [ ] P1-T11 Phase review → v0.1.0

## P2 — Reliability and observability
- [ ] P2-T01 OpenTelemetry
- [ ] P2-T02 Metrics
- [ ] P2-T03 Dashboards
- [ ] P2-T04 Rate limiter
- [ ] P2-T05 Budgets
- [ ] P2-T06 Router v1
- [ ] P2-T07 Breaker, retry, fallback
- [ ] P2-T08 NATS + worker
- [ ] P2-T09 Key revocation broadcast
- [ ] P2-T10 Admin API
- [ ] P2-T11 Load test + benchmark
- [ ] P2-T12 Chaos day → v0.2.0

## P3 — Security, tools, sandbox
- [ ] P3-T01 Fast guardrails
- [ ] P3-T02 Classifier + output scan
- [ ] P3-T03 gRPC contracts
- [ ] P3-T04 toolhub policy engine
- [ ] P3-T05 Gateway tool loop
- [ ] P3-T06 Approvals
- [ ] P3-T07 sandboxd
- [ ] P3-T08 Egress proxy
- [ ] P3-T09 MCP client
- [ ] P3-T10 Red-team suite → v0.3.0

## P4 — Render, cache, routing, evals
- [ ] P4-T01 Render schemas
- [ ] P4-T02 Stream block parser
- [ ] P4-T03 Render prompt + integration
- [ ] P4-T04 Web block components
- [ ] P4-T05 Exact cache
- [ ] P4-T06 Semantic cache
- [ ] P4-T07 Smart router
- [ ] P4-T08 Evals in CI
- [ ] P4-T09 Admin dashboard → v0.4.0

## P5 — Cloud
- [ ] P5-T01 Prod Dockerfiles
- [ ] P5-T02 k3d + raw manifests
- [ ] P5-T03 Helm chart
- [ ] P5-T04 sandboxd on k8s
- [ ] P5-T05 Terraform
- [ ] P5-T06 Argo CD
- [ ] P5-T07 TLS + exposure
- [ ] P5-T08 Internal mTLS
- [ ] P5-T09 Secrets
- [ ] P5-T10 Cluster observability
- [ ] P5-T11 Backups + restore
- [ ] P5-T12 Runbooks → v1.0.0

## P6 — Launch
- [ ] P6-T01 Repo Analyst demo
- [ ] P6-T02 Demo hardening
- [ ] P6-T03 README + write-up + video
- [ ] P6-T04 Interview prep
