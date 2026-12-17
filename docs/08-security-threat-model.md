# 09 — Security threat model

Method: STRIDE per component plus the OWASP Top 10 for LLM applications. Reviewed regularly and after major architecture changes.

## Assets

| Asset | Why it matters |
|---|---|
| Provider API keys | Abuse burns quota or money, and gets your account banned |
| Warden API keys | Impersonate a tenant |
| User prompts and responses | Can contain PII or business secrets |
| Host machines | A sandbox escape means full compromise |
| Audit and request logs | Evidence. Must be complete and tamper-resistant |

## Trust boundaries

```
Internet ──▶ [ingress/TLS] ──▶ gateway ──▶ providers (third party)
                                  │
                                  ├──▶ toolhub ──▶ MCP servers (semi-trusted)
                                  │       └──▶ sandboxd ──▶ sandbox (UNTRUSTED code)
                                  │                          └──▶ egress-proxy ──▶ Internet
                                  └──▶ Redis / Postgres / NATS (trusted, internal)
```

**Model output is untrusted input.** Treat every tool call the model asks for the way you'd treat a request from an anonymous user.

## Threats and mitigations

| # | Threat | Component | Mitigation |
|---|---|---|---|
| T1 | Stolen Warden key | gateway | Hashed at rest, prefix lookup, revocation via NATS within 1 s, per-key RPM, scopes, `last_used_at` |
| T2 | Brute-forcing keys | gateway | 190-bit secrets; rate limit unauthenticated requests per IP |
| T3 | Provider key leak | config/logs | Env/k8s Secret only; log redaction filter for `sk-`, `gsk_`, `AIza` patterns; never returned by the API |
| T4 | Direct prompt injection | guard | Heuristic scorer + classifier; policy does not depend on the model "obeying" |
| T5 | Indirect injection (via tool results) | toolhub/guard | Tool results are wrapped in delimiters and labelled untrusted; scanned; dangerous tools need approval after any untrusted content enters the context ("taint" flag) |
| T6 | Data exfiltration through tools | egress-proxy | Domain allow-list per tenant/tool; block private IPs, link-local and the metadata IP; log every CONNECT |
| T7 | Sandbox escape | sandboxd | gVisor runtime; non-root user; read-only rootfs; `no-new-privileges`; drop all capabilities; seccomp default; no Docker socket; cgroup CPU/mem/pids limits; fresh container per request |
| T8 | Resource exhaustion (DoS) | all | Body limit 1 MB; max tokens; max tool iterations 8; tool time 60 s; sandbox limits; budgets |
| T9 | Tool poisoning (malicious MCP tool description) | toolhub | Hardcoded MCP server allow-list in config; pin by version/hash; descriptions length-limited and scanned; tools are off unless a policy allows them |
| T10 | PII sent to third-party providers | guard | Regex + Luhn redaction before the provider call; tenant setting `pii_mode: redact|block|allow`; `warden/local` for sensitive tenants |
| T11 | Secret leaked in output | guard | Streaming secret scanner (rolling 256-char window) on output; redact in place |
| T12 | Cross-tenant data access | all | `tenant_id` on every key/row/vector; tests that assert isolation; no shared sandboxes |
| T13 | Cache poisoning | cache | Cache scoped per tenant + model class; never cache responses with tool calls or guard flags |
| T14 | Admin API exposure | admin | Separate port, never on the public ingress; admin token; k8s NetworkPolicy |
| T15 | Internal traffic sniffing / spoofing | gRPC | mTLS between gateway, toolhub and sandboxd; NetworkPolicies |
| T16 | Supply chain (deps, images) | CI | `govulncheck`, `npm audit`, Trivy image scan, Dependabot, pinned base image digests, distroless images |
| T17 | Log tampering / missing audit | worker | Append-only tables (no UPDATE grants for the app role); JetStream durability; audit write failure raises an alert |
| T18 | SSRF via `web_fetch` | tools | The same egress-proxy rules as sandboxes; resolve DNS and check IPs **after** resolution (defeats DNS rebinding) |

## Sandbox hardening checklist (Docker + gVisor)

```text
--runtime=runsc
--user 65534:65534
--read-only --tmpfs /work:rw,size=256m,noexec=false --tmpfs /tmp:rw,size=64m
--cap-drop ALL --security-opt no-new-privileges
--memory 512m --memory-swap 512m --cpus 1 --pids-limit 128
--network warden-sandbox   # internal network; only route = egress-proxy
-e HTTP_PROXY=http://egress-proxy:3128 -e HTTPS_PROXY=http://egress-proxy:3128
no volume mounts except the per-run workdir; never mount /var/run/docker.sock
hard timeout enforced by sandboxd (context + docker kill)
```

## Guardrail design principle

Guardrails **reduce** risk but don't replace authorization. The security guarantee comes from **policy + sandbox + egress control**, which hold even if the model is fully compromised. Guardrails are an extra layer, not the foundation.
