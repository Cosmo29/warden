# Warden

AI infrastructure layer. Every prompt goes from the AI app, through Warden, to the AI model:

1. **Security**: auth, rate limits, budgets, prompt-injection and PII checks
2. **Processing**: cache, model routing, fallback
3. **Tool access**: policy check, then sandboxed execution
4. **Formatting**: structured output (text, table, chart)
5. **Monitoring**: traces, metrics, cost

Goal: add under 20 ms of overhead.

Status: planning.

```
User → AI App (chat UI) → WARDEN (security · processing · tools · formatting · monitoring) → AI Models
```

## Documentation

Design specs and build tasks live in `docs/`:

| File | What it covers |
|---|---|
| `docs/00-vision.md` | Problem, goals, non-goals, success metrics |
| `docs/01-architecture.md` | Components, request flow, latency budget, failure modes |
| `docs/02-tech-stack.md` | Every technology and why |
| `docs/03-repo-structure.md` | Folder layout, ports, service names |
| `docs/04-api-spec.md` | HTTP API, SSE stream format, render blocks, errors |
| `docs/05-data-model.md` | Postgres schema, Redis keys, NATS subjects |
| `docs/06-conventions.md` | Code style, errors, logging, config, git |
| `docs/07-testing-and-evals.md` | Unit, integration, load, eval and red-team testing |
| `docs/08-security-threat-model.md` | Threats and mitigations |
| `docs/09-observability.md` | Metrics, traces, logs, dashboards, SLOs |
| `docs/adr/` | Architecture Decision Records |
| `docs/runbooks/` | Operational runbooks |

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
