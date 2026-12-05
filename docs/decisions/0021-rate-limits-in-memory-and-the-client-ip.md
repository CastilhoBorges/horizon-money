# ADR-0021: Rate limits in memory, per IP and per account, and the client IP behind trusted proxies

## Status
Accepted

## Date
2026-11-30

## Context
Product spec §6.7 rate-limits log-in, sign-up, password changes and token creation, per IP and per
account. It left the algorithm to the builder. Two facts shape the choice:
- an install is one process (`docker compose up`);
- the install usually sits behind a reverse proxy or a tunnel such as Cloudflare Tunnel. The server then
  sees the proxy's address on every connection, and `X-Forwarded-For` is whatever the client sent unless
  a trusted proxy appended it.

The design is `docs/specs/2026-11-30-accounts-api-design.md` §7 and §8.

## Decision
- **The limits live in the use cases, behind `port.RateLimiter`**, so every door shares them. A door
  passes the client IP in the use case's input. The values are constants in `internal/domain`:

  | What | Counted per | Limit |
  |---|---|---|
  | Sign-up attempts that pass validation | client IP | 5 per hour |
  | Log-in attempts | client IP | 20 per 10 minutes |
  | Log-in failures | account (email, ignoring case) | 5 per 15 minutes |
  | Wrong current password | account | 5 per 15 minutes |
  | Token creation | account | 10 per hour |

- **Only failures count.** A log-in or a password change spends one event before the password is checked
  and gives it back when the password is right. Successes never lock anyone out, and concurrent guesses
  cannot all slip past an empty budget while they wait for a hash. The window is short, because anyone
  can lock out an email by failing on purpose.
- **An IPv6 client counts by its /64**, which one host usually holds whole, so rotating addresses inside
  it buys no new budget.
- **A refusal is `auth.rate_limited`** (429), with `Retry-After` in seconds.
- **The adapter keeps token buckets in memory**, one per key, which can give an event back. It remembers
  at most 10,000 keys. When it is full, a new key first pushes out every budget that has refilled, which
  loses nothing, and otherwise the one used longest ago.
- **The client IP** is the connection's address, unless that address is in `TRUSTED_PROXIES`.
  - Then `X-Forwarded-For` is read from the right, past every trusted proxy, and the first other
    address is the client.
  - Entries further left came from the client and are never believed.
  - A malformed entry stops the walk at the last proxy.

## Alternatives considered
- **Counters in Postgres.** They would survive restarts and be shared by replicas, but they cost a write
  per attempt, and one install runs one process.
- **Trusting `X-Forwarded-For` always.** It works behind a proxy, but any client could then pick its own
  IP, dodge the per-IP limits, or spend someone else's budget.
- **Locking an account after N failures until an admin unlocks it.** It is stronger against guessing,
  but it hands anyone a way to lock out any user.

## Consequences
- A restart refills every budget.
- Several replicas would each count on their own. That needs a shared store, and a new ADR, if Horizon
  Money ever runs more than one process per install.
- Without `TRUSTED_PROXIES`, everyone behind one proxy shares the per-IP budgets: one client spending 20
  bad log-ins every 10 minutes then blocks every log-in on the install. The per-account limits still hold.
  `.env.example` shows how to set it for a proxy on the host, in the compose network, and for Cloudflare
  Tunnel.
- To push out a spent budget, an attacker must keep 10,000 others spent at once, which the per-IP limits
  make cost thousands of networks. Past that scale, a shared store is the answer.
