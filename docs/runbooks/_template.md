# Runbook: <AlertName>

**Severity:** page | warn
**Dashboard:** <Grafana link>
**Owner:** <team or on-call rotation>

## What it means
One or two sentences: what is broken, and the user impact.

## Check first (5 minutes)
1. `kubectl -n warden get pods`: anything crash-looping?
2. Grafana → <dashboard>: when did it start? Did it match a deploy (`argocd app history warden`)?
3. Logs: `{app="warden-gateway"} |= "error"` in Loki around the start time.

## Common causes and fixes
| Cause | How to confirm | Fix |
|---|---|---|
| Bad deploy | Started right after a sync | `argocd app rollback warden <id>` or `git revert` + push |
| ... | ... | ... |

## Escalate / last resort
...

## After the incident
Write `docs/incidents/YYYY-MM-DD-<name>.md`: timeline, root cause, what went well, what to change. Blameless.
