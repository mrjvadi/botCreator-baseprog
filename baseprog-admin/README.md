# baseProg Admin

A standalone operations panel for [baseProg](../baseProg) — status monitoring, a
live event feed, and control (agent trigger/pause/resume, and
create/list/revoke of the customer gateway's API keys) for its fleet of
services.

This is its own Go module, its own repo, its own deployment. It has
**no Go import of any baseProg code** and **no direct Redis/Mongo
connection of its own** — the only thing it needs to reach the whole
platform is one NATS server URL. That boundary isn't a nice-to-have,
it's the entire design: this panel could point at any baseProg
deployment that shares a NATS server with it and just work.

## Running it

```
cp .env.example .env   # then set NATS_URL (tls://...), ADMIN_API_KEYS (32+ random
                       # chars per key), BASEPROG_BUS_IDENTITY_DIR (admin-panel seed)
go run ./cmd/admin
```

or via Docker:

```
docker compose up -d --build
```

Open `http://localhost:8091` (or whatever `ADMIN_ADDR` you set; localhost
by default) and enter one of the keys from `ADMIN_API_KEYS` once. The key
is exchanged for a server-side session in an HttpOnly, Secure,
SameSite=Strict cookie (LAW-BASEPROG-ADMIN-19): it is never stored by the
page, sent on panel API calls, or put in a URL — SSE uses the cookie too.
Mutations need the per-session CSRF token, repeated failed logins lock
out, sessions expire (idle and absolute) and logout is server-side. An
operator entry may carry a role: `key:operator` (admin) or
`key:operator:readonly` (server rejects mutations). A sample, short, or
missing operator key or bus identity aborts startup and deploy
(LAW-BASEPROG-AUTH-08).

## How it talks to baseProg

All over NATS, nothing else:

| What | How |
|---|---|
| Service up/down + latency | `svc.v1.{service}.{cheap-endpoint}` request-reply (a probe call) |
| Currency provider health detail | Same probe, `currency`'s reply is rich enough to show directly |
| Live event feed | Subscribes to every `events.*`/`*.v1` subject services actually publish |
| Run an agent now / pause / resume it | Publishes `{"service":..,"agent":..}` to `admin.trigger` / `admin.pause` / `admin.resume` |
| List / create / revoke a customer API key | NATS request-reply on `admin.keys.list` / `admin.keys.create` / `admin.keys.revoke` |

The other side of all of this lives in baseProg's `cmd/server/main.go`
(the `admin.*` subscriptions) and `internal/platform/apikeys` (the
Redis-backed key store). If that process isn't running, or isn't
reachable on the configured `NATS_URL`, this panel still starts fine —
every action just fails or times out gracefully (status shows
"unreachable", trigger/pause/resume/keys calls return an error), same as
any other NATS client talking to a down service.

## Two separate keyspaces, on purpose

- `ADMIN_API_KEYS` (this repo) — who may open **this dashboard**.
- The customer gateway's API keys (managed *through* this dashboard, but
  living in baseProg's Redis) — who may call baseProg's public HTTP API.

They're unrelated on purpose: an operator credential and a paying
customer's API key are different concerns that happen to reuse the same
`key:plan` format. Revoking a customer key here has no effect on who can
log into this panel, and vice versa.

## Security note: per-identity bus credential

The panel connects only as the `admin-panel` NKey identity over TLS
(LAW-BASEPROG-INTERNAL-12). Every admin/internal message carries a
signed delegation envelope (operator and role from the panel
session, scope equal to the subject); the panel mounts only its
admin-panel identity bundle and startup rejects any other seed in
it. The NATS server ACL allows `admin.*` publish only to this
identity, and replies/events must be signed by the expected identity
or they are rejected. There is no shared admin/internal token.
Provisioning the credential, certificates, and the dedicated bus
network on the production server is an explicit owner operation
(baseProg `scripts/bus-provision.sh`); until it is proven there,
publication on the shared bus/network stays closed.

## Deploying

`scripts/deploy.sh` syncs this repo to the same production server
baseProg runs on (its own directory, its own container — independent of
baseProg's own deploy) and brings the `admin` service up via
`docker-compose.yml` + `docker-compose.server.yml`. It requires a
pre-seeded `.env` on the server (see `.env.example`) and never writes
secrets itself, same convention as baseProg's own deploy script.
