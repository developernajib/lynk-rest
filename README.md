# lynk-rest

A production-ready Go + React boilerplate for converting a Laravel
application: **REST + JSON** over a hardened stdlib HTTP server, **MySQL**
with sqlc and `BIGINT AUTO_INCREMENT` ids, Laravel-style validation errors
(422 with a field map), and the full lynk security and eventing stack
underneath: argon2id auth with rotating refresh tokens, ABAC policies in
CEL, transactional outbox to NATS JetStream, an audit ledger, leader-leased
jobs, OpenTelemetry, Docker, CI, and supply-chain scanning.

Derived from [lynk](../lynk) (the gRPC + PostgreSQL + UUIDv7 parent). One
deployable `services/app` carries the edge middleware AND the modular
monolith (the Laravel shape); a separate worker binary runs relays,
consumers, and jobs.

## Quick start

```bash
scripts/rename-module.sh github.com/you/yourapp   # make it yours first
make infra-up                                     # mysql + redis + nats
make migrate-up
make db-seed                                      # dev admin (prints password once)
make dev                                          # terminal 1: API on :8080
make dev-worker                                   # terminal 2
cd frontend && npm install && npm run dev         # terminal 3: UI on :5173
```

## API surface

| Area | Endpoints |
|---|---|
| Auth | POST /api/v1/auth/register · login · refresh · logout · password/forgot · password/reset · email/request · email/verify |
| Account | GET /api/v1/me · PUT /api/v1/me/password |
| API keys | POST/GET /api/v1/api-keys · DELETE /api/v1/api-keys/{id} · POST /api/v1/api-keys/validate |
| Notes (example module) | POST/GET /api/v1/notes · GET/PUT /api/v1/notes/{id} |
| ABAC | POST /api/v1/authz/check · GET/PUT /api/v1/admin/policies · DELETE /api/v1/admin/policies/{name} |
| Admin | PUT /api/v1/admin/users/{id}/role · GET /api/v1/admin/audit-log |

Errors: `{"error":{"code":"...","message":"..."}}`; validation failures:
`422 {"message":"validation failed","errors":{"field":["..."]}}`.

## Docs

`docs/` was inherited from lynk and still describes the parent (gRPC,
PostgreSQL, UUIDs). The architecture concepts (modules, DDD layers, outbox,
extraction discipline, security controls) all still apply; transport and
database specifics differ as described above. A rewritten doc set for this
variant is pending.
