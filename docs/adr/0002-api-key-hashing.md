# ADR-0002: Hash API keys with SHA-256, not Argon2/bcrypt

- **Status:** accepted
- **Date:** project start

## Context
Every request is authenticated by an API key. The auth budget is < 0.5 ms (p99 overhead target < 20 ms). Keys must never be stored in plain text.

## Options considered
1. **Argon2id / bcrypt**: designed for low-entropy human passwords; deliberately slow (10–100 ms). That would break the latency budget on cache misses and add CPU cost under load.
2. **SHA-256 of a high-entropy random secret**: microseconds. Brute force is infeasible because the secret has about 190 bits of entropy from `crypto/rand`. There is no dictionary to attack, unlike passwords.
3. **HMAC-SHA256 with a server-side pepper**: like option 2, plus a stolen DB alone can't be used to verify guesses. Adds key-management work.

## Decision
Option 2 for v1: `sha256(secret)`, looked up by a plain-text prefix, compared in constant time. Moving to option 3 later is easy (version the hash format).

## Consequences
- Auth costs microseconds, and the in-memory LRU removes even that on hot keys.
- Passwords (if human logins are added later) **must** use Argon2id. This decision applies to machine keys only.
