# 04 — API specification

Base URL: `https://warden.example.com` (local: `http://localhost:8080`).

## Authentication

```
Authorization: Bearer wdn_<env>_<prefix>_<secret>
```

- `env`: `live` or `test`.
- `prefix`: 8 chars `[a-z0-9]`, stored in plain text and used for lookup.
- `secret`: 32 chars base62 (about 190 bits of entropy).
- Stored as `sha256(secret)`. Fast hashing is safe here because the secret is long and random; see ADR-0002. Compare with `subtle.ConstantTimeCompare`.

## Common headers

| Header | Direction | Meaning |
|---|---|---|
| `X-Request-ID` | in/out | Client may send one; otherwise gateway generates a ULID. Always echoed back |
| `traceparent` | in/out | W3C trace context |
| `X-Warden-Cache` | in | `on` / `off` / `semantic`: override cache behaviour |
| `X-Warden-Render` | in | `v1` turns on render blocks (see below) |
| `X-Warden-Cache-Status` | out | `hit-exact`, `hit-semantic`, `miss`, `bypass` |
| `X-Warden-Provider` | out | Provider that served the request (non-stream responses) |
| `X-RateLimit-Limit` / `-Remaining` / `-Reset` | out | Rate-limit state |
| `Retry-After` | out | Seconds, on 429 |

---

## `POST /v1/chat/completions`

OpenAI-compatible. Supported fields:

```jsonc
{
  "model": "warden/auto",          // alias or "provider/model", e.g. "groq/openai/gpt-oss-20b"
  "messages": [
    {"role": "system", "content": "..."},
    {"role": "user", "content": "..."}
  ],
  "stream": true,
  "temperature": 0.2,
  "max_tokens": 1024,
  "tools": [ /* OpenAI tool schema; client-side tools, passed through */ ],
  "tool_choice": "auto",
  "response_format": {"type": "json_object"},

  // Warden extensions (all optional)
  "warden": {
    "managed_tools": ["run_python", "web_fetch"],  // server-side tools run by Warden
    "render": "v1",                                // same as X-Warden-Render
    "tags": {"feature": "repo-analyst"},           // free-form labels for analytics
    "max_tool_iterations": 8
  }
}
```

### Model aliases (`config/providers.yaml`)

| Alias | Meaning |
|---|---|
| `warden/auto` | Router picks fast or smart from prompt complexity |
| `warden/fast` | Cheapest and fastest healthy model |
| `warden/smart` | Strongest healthy model |
| `warden/local` | Ollama only (never leaves your machine) |
| `mock/echo`, `mock/lorem`, `mock/slow`, `mock/fail` | Mock provider behaviours for tests |

### Non-stream response

Standard OpenAI `chat.completion` object, plus:

```jsonc
"warden": {
  "request_id": "01JF...",
  "provider": "groq",
  "model": "openai/gpt-oss-20b",
  "cache": "miss",
  "latency_ms": {"total": 840, "overhead": 6, "ttft": 210},
  "cost_usd": 0.0,
  "shadow_cost_usd": 0.00042,        // what it would cost at reference paid prices
  "guard": {"input_flags": [], "redactions": 1},
  "blocks": [ /* render blocks, when render=v1 */ ]
}
```

### Stream response (SSE)

`Content-Type: text/event-stream`. Standard chunks use unnamed events, so OpenAI SDKs work:

```
data: {"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Hel"}}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"lo"}}]}

data: [DONE]
```

Warden extension events use **named events**. Standard OpenAI SDKs ignore them; the Warden web app uses them:

| Event | When | Data |
|---|---|---|
| `warden.meta` | First, before any content | `{"request_id","provider","model","cache"}` |
| `warden.block` | A render block finished and passed validation | A render block object |
| `warden.tool` | Managed tool started or finished | `{"id","name","status":"running|ok|error|denied","duration_ms","summary"}` |
| `warden.approval` | Tool needs human approval | `{"approval_id","tool","args","expires_at"}` |
| `warden.usage` | Last, before `[DONE]` | `{"prompt_tokens","completion_tokens","cost_usd","latency_ms":{...}}` |
| `error` | Fatal error mid-stream | Error object (see below), then the stream closes |

Example:

```
event: warden.meta
data: {"request_id":"01JF...","provider":"groq","model":"openai/gpt-oss-20b","cache":"miss"}

data: {"choices":[{"delta":{"content":"Here is the comparison:\n"}}]}

event: warden.block
data: {"id":"b1","type":"chart","version":1,"spec":{...}}

event: warden.usage
data: {"prompt_tokens":120,"completion_tokens":300,"cost_usd":0,"latency_ms":{"total":1900,"overhead":7,"ttft":180}}

data: [DONE]
```

Rules:
- Flush after every event.
- Send a comment heartbeat (`: ping\n\n`) every 15 s when idle, to keep proxies from closing the connection.
- If the client disconnects, cancel the upstream provider request through context.

---

## Render protocol v1

**Goal:** charts, tables and cards without slowing down text streaming.

**How it works:** when render is on, Warden adds a system instruction that tells the model it may embed blocks in fenced code blocks with a special language tag:

````
Here's the data you asked for.

```warden:chart
{"chart":"bar","title":"Model speed (tokens/s)","x":"model","y":["tps"],
 "data":[{"model":"gpt-oss-20b","tps":820},{"model":"gemma","tps":410}]}
```

gpt-oss-20b is about twice as fast.
````

**Gateway behaviour (streaming):**
1. A streaming parser watches the text. Normal text passes straight through to the client with no added delay.
2. When it sees a line starting with ```` ```warden:<type> ````, it stops forwarding and buffers until the closing fence (max 32 KB).
3. It parses the JSON and validates it against `schemas/render/<type>.v1.json`.
4. Valid → emit `event: warden.block`, and emit a placeholder text token `[[block:b1]]` in the text stream so the UI knows where to place it.
5. Invalid → emit the raw content as a normal ```` ```json ```` code block in the text (graceful fallback) and increment `warden_render_blocks_total{result="invalid"}`.
6. Non-stream mode: after validation fails, one **repair** call is allowed ("Fix this JSON to match the schema: ..."), using `warden/fast`.

Clients that don't send `X-Warden-Render: v1` receive plain text and no extra events.

### Block types

| Type | Spec fields (summary) |
|---|---|
| `chart` | `chart`: `bar|line|area|pie|scatter`, `title`, `x`, `y[]`, `data[]` (≤ 500 rows), `unit?` |
| `table` | `title?`, `columns[]: {key,label,type:string|number|date|link}`, `rows[]` (≤ 200) |
| `card` | `title`, `subtitle?`, `fields[]: {label,value}`, `status?: ok|warn|error|info` |
| `steps` | `title?`, `items[]: {label, status: done|running|pending|failed, detail?}` |
| `code` | `language`, `code`, `filename?` |

Full schemas live in `schemas/render/*.v1.json`. They are the source of truth, and TypeScript types are generated from them (`make gen`).

---

## `GET /v1/models`

Lists aliases and concrete models available to this key, with health:

```json
{"object":"list","data":[{"id":"warden/fast","object":"model","owned_by":"warden","warden":{"healthy":true,"candidates":["groq/openai/gpt-oss-20b","gemini/gemini-flash-lite"]}}]}
```

## `POST /v1/approvals/{approval_id}`

```json
{"decision": "approve" | "deny", "reason": "optional"}
```

Returns `204`. Returns `404` if the approval is unknown or expired, `409` if already decided.

## Health

| Endpoint | Port | Meaning |
|---|---|---|
| `GET /healthz` | 8080 | Process alive (no dependency checks) |
| `GET /readyz` | 8080 | Redis reachable, config loaded, at least one provider healthy |
| `GET /metrics` | 8081 | Prometheus |

---

## Admin API (port 8081, internal only, `Authorization: Bearer <ADMIN_TOKEN>`)

| Method | Path | Purpose |
|---|---|---|
| POST | `/admin/tenants` | Create tenant `{name}` |
| GET | `/admin/tenants` | List |
| POST | `/admin/tenants/{id}/keys` | Issue key `{name, env, rpm, scopes[]}` → returns the full key **once** |
| DELETE | `/admin/keys/{id}` | Revoke (publishes `keys.revoked`) |
| PUT | `/admin/tenants/{id}/budget` | `{daily_usd, monthly_usd, strict}` |
| GET/PUT | `/admin/tenants/{id}/policies` | Tool policies |
| GET | `/admin/usage?tenant=&from=&to=&group_by=model|provider|day` | Aggregates for dashboards |
| GET | `/admin/requests?tenant=&limit=` | Recent request log |
| GET | `/admin/audit?tenant=&limit=` | Tool audit log |
| GET | `/admin/providers` | Provider health, breaker state, quota left |

---

## Error format

Same shape as OpenAI, so SDKs surface it correctly:

```json
{"error":{"message":"Rate limit exceeded","type":"rate_limit_error","code":"rate_limited","param":null,"request_id":"01JF..."}}
```

| HTTP | `code` | When |
|---|---|---|
| 400 | `invalid_request` | Bad JSON or failed validation |
| 401 | `invalid_api_key` | Missing, unknown or revoked key |
| 403 | `forbidden` | Key lacks scope or model access |
| 403 | `guardrail_blocked` | Input blocked by guardrails (`param` = rule id) |
| 402 | `budget_exceeded` | Tenant budget exhausted (strict mode) |
| 413 | `request_too_large` | Body > 1 MB or messages > configured token cap |
| 429 | `rate_limited` | Token bucket empty |
| 502 | `provider_error` | Upstream failed after retries |
| 503 | `no_provider_available` | All candidates unhealthy or exhausted |
| 504 | `provider_timeout` | Upstream timed out |
| 500 | `internal_error` | Bug. Always logged with a stack trace |
