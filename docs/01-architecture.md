# 01 — Architecture

## System diagram

```mermaid
flowchart LR
    U[User browser] -->|HTTPS| WEB[web: Next.js :3000]
    WEB -->|HTTPS + SSE| GW
    SDK[Any OpenAI SDK] -->|HTTPS + SSE| GW

    subgraph Warden
      GW[gateway :8080]
      ADM[gateway admin :8081]
      TH[toolhub :9090 gRPC]
      SB[sandboxd :9091 gRPC]
      EG[egress-proxy :3128]
      WK[worker]
    end

    GW -->|gRPC mTLS| TH
    TH -->|gRPC mTLS| SB
    SB --> C1[(gVisor container)]
    SB --> C2[(gVisor container)]
    C1 -->|HTTP proxy only| EG
    C2 -->|HTTP proxy only| EG
    EG -->|allow-listed domains| NET((Internet))

    GW --> R[(Redis)]
    GW --> PG[(Postgres + pgvector)]
    GW -->|publish events| N[(NATS JetStream)]
    TH -->|publish audit| N
    N --> WK --> PG

    GW -->|HTTPS keep-alive| P1[Groq]
    GW --> P2[Gemini]
    GW --> P3[OpenRouter]
    GW --> P4[Ollama]
    GW --> P5[Mock]

    GW & TH & SB & WK -->|OTLP| OT[OTel Collector]
    OT --> TEMPO[Tempo] & PROM[Prometheus] & LOKI[Loki]
    TEMPO & PROM & LOKI --> GRAF[Grafana]
```

## Components

| Component | Language | Responsibility | State |
|---|---|---|---|
| **web** | TypeScript / Next.js | Chat UI, render blocks, admin dashboard | IndexedDB (chat history) |
| **gateway** | Go | Public API, auth, rate limit, budget, guardrails, cache, routing, provider calls, streaming, render parsing, agent tool loop | Stateless (state lives in Redis and PG) |
| **gateway admin** | Go (same binary, port 8081) | Manage tenants, keys, budgets, policies; health; metrics | — |
| **toolhub** | Go | Tool registry, policy checks, approvals, MCP client, dispatch to sandbox or built-in tool | Stateless |
| **sandboxd** | Go | Warm pool of gVisor containers, exec with limits, cleanup | Local container state |
| **egress-proxy** | Go (small) | Forward proxy for sandboxes. Domain allow-list, blocks private IPs and cloud metadata | Config only |
| **worker** | Go | Consumes NATS events, batch-writes usage, audit and request logs to PG, updates quotas | — |
| **Postgres** | — | Tenants, keys, policies, request log, audit log, semantic cache vectors | Durable |
| **Redis** | — | Rate-limit buckets, budget counters, exact cache, key cache, provider quota counters | Ephemeral, rebuildable |
| **NATS JetStream** | — | Async event bus, keeps logging off the hot path | Durable stream (24 h) |

## Request lifecycle (chat completion with streaming)

```
 #  Step                       Where     Budget   Notes
 1  TLS + HTTP parse           ingress   —        Caddy / ingress-nginx terminates TLS
 2  Request ID + trace span    gateway   0.1 ms   X-Request-ID, W3C traceparent
 3  Auth (API key)             gateway   0.5 ms   prefix lookup → in-memory LRU → Redis → PG
 4  Rate limit                 gateway   1 ms     Redis Lua token bucket (1 round trip)
 5  Budget pre-check           gateway   (par.)   Redis GET, runs in parallel with step 4
 6  Input guardrails (fast)    gateway   1 ms     regex PII + injection heuristics, in-process
 7  Input guardrails (deep)    gateway   ≤300 ms  ONLY if fast score ≥ threshold; Ollama classifier
 8  Exact cache lookup         gateway   1 ms     Redis GET, only when cacheable
 9  Semantic cache lookup      gateway   ≤15 ms   embed + pgvector ANN, only when enabled
10  Route selection            gateway   0.05 ms  in-memory: alias → candidates → health/quota filter
11  Provider call              gateway   model    pooled HTTP/2 client; stream tokens
12  Stream processing          gateway   per-chunk output guard (secret scan) + render block parser
13  Tool call? → toolhub       toolhub   ~5 ms    policy check, then sandbox exec; loop back to 11
14  Send SSE chunks            gateway   —        flush each chunk immediately
15  Emit usage event           gateway   async    NATS publish (non-blocking, buffered)
16  Worker persists            worker    async    batched inserts every 1 s or 500 rows
```

Steps 3–6 and 8 add up to the **< 20 ms p99** overhead target. Step 7 runs only on suspicious input, step 9 only when enabled.

### Sequence (happy path, streaming)

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant R as Redis
    participant P as Provider
    participant N as NATS
    C->>G: POST /v1/chat/completions (stream=true)
    G->>R: auth cache + rate limit + budget (pipelined)
    R-->>G: ok
    G->>G: fast guardrails, route
    G->>P: POST (stream)
    loop tokens
      P-->>G: chunk
      G->>G: output guard + render parser
      G-->>C: data: {chunk}
    end
    G-->>C: data: [DONE]
    G-)N: usage event (async)
```

### Tool-call loop

1. Model returns `tool_calls`.
2. Gateway sends each call to toolhub `Execute(tenant, tool, args)`.
3. toolhub checks policy: `allow` / `deny` / `require_approval`, plus argument constraints.
4. If `require_approval`: gateway emits SSE `event: warden.approval`, waits up to 120 s for `POST /v1/approvals/{id}`.
5. toolhub runs a built-in tool, an MCP server tool, or sandbox exec through sandboxd.
6. The result is truncated to 16 KB, scanned for secrets, and appended as a `tool` message.
7. Back to the provider call. Max **8 iterations** and **60 s** of total tool time per request.

## Latency rules

1. **No synchronous DB writes on the hot path.** Everything goes through NATS.
2. **Pipeline Redis calls**: auth, rate limit and budget in one round trip where possible.
3. **Cache API keys in memory**: LRU, 60 s TTL, invalidated by a NATS `keys.revoked` event.
4. **Keep provider connections warm**: shared `http.Transport` per provider, `MaxIdleConnsPerHost=100`, HTTP/2.
5. **Flush every SSE chunk.** Never buffer the whole response (except render blocks; see 04).
6. **Deep checks are conditional**: the slow classifier runs only when fast heuristics flag the input.
7. **Warm sandbox pool**: N containers pre-started per runtime image.
8. **Timeouts everywhere**: connect 2 s, first byte 15 s, idle chunk 30 s, total 120 s.

## Failure modes and behaviour

| Failure | Detection | Behaviour |
|---|---|---|
| Provider 5xx / timeout | HTTP status, timeout | Retry once on the next candidate (only before the first byte is sent to the client). Circuit breaker opens after 5 failures in 30 s |
| Provider 429 / quota exhausted | 429 status, quota counter | Mark provider exhausted until reset time, route to the next one |
| All providers down | Empty candidate list | `503` with `error.code = no_provider_available` |
| Redis down | Ping / errors | Rate limit **fails open** with local in-memory limiter, cache disabled, alert fires. Budget **fails closed** if `budget.strict=true` |
| Postgres down | Errors | Hot path unaffected (keys cached). Admin API returns 503. Worker retries with backoff, NATS buffers |
| NATS down | Publish error | Events go to an in-memory ring buffer (10k), then dropped with a counter metric. Never block the request |
| toolhub / sandboxd down | gRPC error | Tool call returns an error result to the model ("tool unavailable"). The request continues |
| Sandbox runaway | Timeout, cgroup OOM | Kill the container, return a `timeout` / `oom` tool result |
| Guardrail classifier slow | 300 ms timeout | Configurable: `fail_open` (default dev) or `fail_closed` (default prod) |
| Stream breaks mid-response | Read error | Send SSE `event: error` and close. No retry, because partial output was already sent |

## Multi-tenancy

- Every API key belongs to one **tenant**. Every Redis key, cache entry, vector and log row is scoped by `tenant_id`.
- Semantic cache is **never shared across tenants**.
- Tool policies are per tenant. Sandboxes are never reused across tenants (or across requests by default).

## Configuration sources

| Source | Contents |
|---|---|
| `config/gateway.yaml` | Listen addresses, timeouts, guardrail thresholds, cache settings |
| `config/providers.yaml` | Providers, models, aliases, prices, quota limits, priorities |
| `config/tools.yaml` | Built-in tools, MCP servers, default policies |
| Env vars | Secrets (`GROQ_API_KEY`, `DATABASE_URL`...) and overrides (`WARDEN_*`) |
| Postgres | Tenants, keys, per-tenant budgets and policies (managed via the admin API) |
