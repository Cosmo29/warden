# 05 — Data model

## Postgres

All IDs are ULIDs stored as `text` (sortable, URL-safe). All timestamps are `timestamptz`. Money is stored as **integer micro-dollars** (`1 USD = 1_000_000`) to avoid floating-point errors.

### Migration 0001_init

```sql
CREATE TABLE tenants (
  id          text PRIMARY KEY,
  name        text NOT NULL UNIQUE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  disabled_at timestamptz
);

CREATE TABLE api_keys (
  id           text PRIMARY KEY,
  tenant_id    text NOT NULL REFERENCES tenants(id),
  name         text NOT NULL,
  env          text NOT NULL CHECK (env IN ('live','test')),
  prefix       text NOT NULL UNIQUE,          -- 8 chars, lookup key
  secret_hash  bytea NOT NULL,                -- sha256(secret)
  scopes       text[] NOT NULL DEFAULT '{chat}',
  rpm          int NOT NULL DEFAULT 60,       -- requests per minute
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at   timestamptz
);
CREATE INDEX ON api_keys (tenant_id);
```

### Migration 0002_usage

```sql
CREATE TABLE budgets (
  tenant_id          text PRIMARY KEY REFERENCES tenants(id),
  daily_micros       bigint,                 -- NULL = unlimited
  monthly_micros     bigint,
  strict             boolean NOT NULL DEFAULT true,
  updated_at         timestamptz NOT NULL DEFAULT now()
);

-- Partitioned by month: easy retention (drop old partitions).
CREATE TABLE requests (
  id                 text NOT NULL,
  tenant_id          text NOT NULL,
  key_id             text NOT NULL,
  created_at         timestamptz NOT NULL,
  model_requested    text NOT NULL,
  provider           text,
  model              text,
  status             int NOT NULL,           -- HTTP status
  error_code         text,
  stream             boolean NOT NULL,
  cache              text NOT NULL,          -- miss|hit-exact|hit-semantic|bypass
  prompt_tokens      int NOT NULL DEFAULT 0,
  completion_tokens  int NOT NULL DEFAULT 0,
  cost_micros        bigint NOT NULL DEFAULT 0,
  shadow_cost_micros bigint NOT NULL DEFAULT 0,
  latency_ms         int NOT NULL,
  overhead_ms        int NOT NULL,
  ttft_ms            int,
  tool_calls         int NOT NULL DEFAULT 0,
  guard_flags        text[] NOT NULL DEFAULT '{}',
  tags               jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);
-- The worker creates next month's partition ahead of time.
CREATE INDEX ON requests (tenant_id, created_at DESC);
```

### Migration 0003_tools

```sql
CREATE TABLE tool_policies (
  id          text PRIMARY KEY,
  tenant_id   text NOT NULL REFERENCES tenants(id),
  tool        text NOT NULL,                 -- e.g. "run_python", "mcp:github/*"
  effect      text NOT NULL CHECK (effect IN ('allow','deny','require_approval')),
  constraints jsonb NOT NULL DEFAULT '{}',   -- JSON Schema applied to the args
  priority    int NOT NULL DEFAULT 100,      -- lower = evaluated first
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, tool)
);

CREATE TABLE tool_audit (
  id           text NOT NULL,
  tenant_id    text NOT NULL,
  request_id   text NOT NULL,
  created_at   timestamptz NOT NULL,
  tool         text NOT NULL,
  args_hash    bytea NOT NULL,               -- sha256 of canonical args (args may be sensitive)
  args_preview text,                         -- first 512 chars, redacted
  decision     text NOT NULL,                -- allowed|denied|approved|rejected|expired
  decided_by   text,                         -- policy id or "human:<who>"
  status       text,                         -- ok|error|timeout|oom
  duration_ms  int,
  sandbox_id   text,
  PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);
CREATE INDEX ON tool_audit (tenant_id, created_at DESC);
```

### Migration 0004_semantic_cache

```sql
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE semantic_cache (
  id          text PRIMARY KEY,
  tenant_id   text NOT NULL,
  model_class text NOT NULL,                 -- 'fast'|'smart'|concrete model
  embedding   vector(768) NOT NULL,          -- nomic-embed-text
  prompt_hash bytea NOT NULL,
  response    jsonb NOT NULL,                -- full chat.completion object
  created_at  timestamptz NOT NULL DEFAULT now(),
  expires_at  timestamptz NOT NULL,
  hits        int NOT NULL DEFAULT 0
);
CREATE INDEX ON semantic_cache USING hnsw (embedding vector_cosine_ops);
CREATE INDEX ON semantic_cache (tenant_id, model_class, expires_at);
```

Query: `ORDER BY embedding <=> $1 LIMIT 1` filtered by tenant, class and not expired. Accept only if `1 - distance >= 0.95` (tunable).

## Redis keys

| Key | Type | TTL | Purpose |
|---|---|---|---|
| `key:{prefix}` | hash | 300 s | Cached API key record (tenant_id, hash, rpm, scopes, revoked) |
| `rl:{key_id}` | hash `{tokens, ts}` | 120 s | Token bucket (Lua script) |
| `bud:d:{tenant}:{yyyymmdd}` | int (micros) | 48 h | Daily spend counter |
| `bud:m:{tenant}:{yyyymm}` | int (micros) | 35 d | Monthly spend counter |
| `cache:x:{tenant}:{sha256}` | string (JSON) | 1 h (config) | Exact response cache |
| `quota:{provider}:{model}:{window}` | int | until reset | Used requests in the provider's free-tier window |
| `cb:{provider}` | string | — | Optional: shared breaker state (v1 keeps breakers in-process) |
| `appr:{approval_id}` | hash | 120 s | Pending approval; the gateway waits on `appr:done:{id}` via pub/sub |

### Token bucket Lua (reference)

```lua
-- KEYS[1]=bucket  ARGV: capacity, refill_per_ms, now_ms, cost
local b = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local cap, rate, now, cost = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3]), tonumber(ARGV[4])
local tokens = tonumber(b[1]) or cap
local ts = tonumber(b[2]) or now
tokens = math.min(cap, tokens + (now - ts) * rate)
local allowed = tokens >= cost
if allowed then tokens = tokens - cost end
redis.call('HSET', KEYS[1], 'tokens', tokens, 'ts', now)
redis.call('PEXPIRE', KEYS[1], 120000)
local wait_ms = allowed and 0 or math.ceil((cost - tokens) / rate)
return {allowed and 1 or 0, math.floor(tokens), wait_ms}
```

Learning note: the Lua script runs **atomically** inside Redis. Without it, two gateway replicas could both read `tokens=1` and both allow a request (a race condition).

## NATS subjects (JetStream stream `WARDEN`, 24 h retention)

| Subject | Producer | Consumer | Payload |
|---|---|---|---|
| `warden.request.completed` | gateway | worker → `requests` | RequestEvent |
| `warden.tool.audit` | toolhub | worker → `tool_audit` | ToolAuditEvent |
| `warden.keys.revoked` | admin | all gateways (core NATS, not JetStream) | `{prefix}` |
| `warden.cache.store` | gateway | worker → `semantic_cache` | prompt, embedding, response |
| `warden.provider.health` | gateway | gateways (optional gossip) | `{provider, state}` |

Events are JSON with a `v` field for schema version. Consumers must ignore unknown fields.
