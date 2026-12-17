# 10 — Observability

## Three pillars

| Pillar | Tool | Question it answers |
|---|---|---|
| Metrics | Prometheus (via OTel Collector) | "Is it healthy? How fast? How much?" |
| Traces | Tempo | "Where did this specific request spend its time?" |
| Logs | Loki | "What exactly happened, and in what order?" |

Link them: every log line has `trace_id`, and Grafana jumps from a slow trace to its logs and from a metric spike to example traces (exemplars).

## Span tree for one request

```
gateway.request  (POST /v1/chat/completions)            1,912 ms
├── gateway.auth                                           0.3 ms
├── gateway.ratelimit                                      0.8 ms
├── gateway.budget                                         0.7 ms
├── guard.input                                            0.9 ms
├── cache.lookup                                           0.6 ms
├── router.select                                          0.04 ms
├── provider.call  (groq, gpt-oss-20b)                 1,880 ms   attrs: ttft_ms=190
│   └── tool.execute (run_python)                        410 ms
│       └── sandbox.exec                                 380 ms   attrs: exit_code, oom
├── render.parse                                           0.5 ms
└── events.publish                                         0.1 ms
```

Use OpenTelemetry **GenAI semantic conventions** for provider spans: `gen_ai.system`, `gen_ai.request.model`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`. Check the current OTel docs for exact attribute names, because they are still evolving.

Sampling: 100 % in dev. In prod, use tail sampling in the Collector that keeps all errors, all requests slower than 5 s, and 10 % of the rest.

## Metrics catalog

| Metric | Type | Labels | Purpose |
|---|---|---|---|
| `warden_gateway_requests_total` | counter | `status`, `model_alias`, `provider`, `cache` | Traffic and errors |
| `warden_gateway_request_duration_seconds` | histogram | `provider`, `stream` | End-to-end latency |
| `warden_gateway_overhead_seconds` | histogram | `stage` (`auth`,`ratelimit`,`guard`,`cache`,`route`,`total`) | **Main SLO metric** |
| `warden_gateway_ttft_seconds` | histogram | `provider`, `model` | Time to first token |
| `warden_tokens_total` | counter | `provider`, `model`, `direction` (`in`/`out`), `tenant` | Usage |
| `warden_cost_micros_total` | counter | `tenant`, `provider`, `kind` (`real`/`shadow`) | Spend and savings |
| `warden_ratelimit_decisions_total` | counter | `result` (`allow`/`deny`/`fallback`) | Limiter behaviour |
| `warden_budget_rejections_total` | counter | `tenant` | Budget hits |
| `warden_cache_lookups_total` | counter | `kind` (`exact`/`semantic`), `result` | Hit rate |
| `warden_provider_breaker_state` | gauge | `provider` (0=closed, 1=half, 2=open) | Provider health |
| `warden_provider_quota_remaining` | gauge | `provider`, `model` | Free-tier headroom |
| `warden_provider_fallbacks_total` | counter | `from`, `to`, `reason` | Failover events |
| `warden_guard_flags_total` | counter | `rule`, `action` (`flag`/`redact`/`block`) | Guardrail activity |
| `warden_render_blocks_total` | counter | `type`, `result` (`valid`/`invalid`/`repaired`) | Render quality |
| `warden_tool_calls_total` | counter | `tool`, `decision`, `status` | Tool usage |
| `warden_sandbox_exec_seconds` | histogram | `image`, `status` | Sandbox latency |
| `warden_sandbox_pool_available` | gauge | `image` | Warm pool health |
| `warden_events_published_total` / `_dropped_total` | counter | `subject` | Event bus health |

**Cardinality rule:** never use `request_id`, `key_id` or raw prompt text as a label. `tenant` is fine only while tenants number fewer than about 1,000.

## Dashboards (`deploy/compose/grafana/dashboards/`)

1. **Overview**: RPS, error rate, p50/p95/p99 latency, overhead p99 against the SLO line, active streams.
2. **Providers**: per-provider RPS, errors, TTFT, breaker state, quota remaining, fallbacks.
3. **Cost and usage**: tokens and real vs shadow cost per tenant and model; "money saved by cache and free tiers".
4. **Security**: guard flags by rule, blocked requests, tool denials, approvals, egress denials.
5. **Tools and sandbox**: exec latency, pool size, OOM and timeout counts.
6. **Render**: block validity rate by type.

## SLOs

| SLO | Target | Window | SLI |
|---|---|---|---|
| Availability | 99.5 % | 30 d | non-5xx (excluding `no_provider_available` caused by all free tiers being exhausted) / total |
| Gateway overhead | 99 % of requests < 20 ms | 30 d | `warden_gateway_overhead_seconds{stage="total"}` |
| TTFT added | 99 % < 10 ms | 30 d | ttft(warden) − ttft(provider) |

## Alerts (Prometheus rules → Grafana alerting → email/Discord webhook)

| Alert | Condition | Severity |
|---|---|---|
| HighErrorRate | 5xx > 5 % for 5 min | page |
| OverheadSLOBurn | fast burn: 14.4× the error-budget rate over 1 h | page |
| AllProvidersDown | `sum(breaker_state==0) == 0` for 1 min | page |
| ProviderQuotaLow | quota remaining < 10 % | warn |
| RedisDown | `up{job="redis"} == 0` for 1 min | page |
| EventsDropping | `rate(warden_events_dropped_total[5m]) > 0` | warn |
| SandboxPoolEmpty | `warden_sandbox_pool_available == 0` for 2 min | warn |
| AuditWriteFailing | worker audit insert errors > 0 for 5 min | page |

Every page-level alert links to a runbook in `docs/runbooks/`.
