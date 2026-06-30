# EV Charge Point API

A small RESTful service that manages and queries EV charge points: create
(idempotent), fetch by id, and radius search. Storage backend is pluggable —
Postgres or an embedded SQLite file — selected by config.

## Architecture

Three layers, separated by interfaces declared on the consumer side, wired by
constructor injection. Dependencies point **inward** to the service core:

```
                    ┌─ internal/repository/postgres (pgx)
cmd/api ─ internal/handler ─▶ internal/service ◀─┤
            (chi, HTTP)        (domain + rules)   └─ internal/repository/sqlite (modernc, no CGO)
                                     ▲
                                     └─ internal/spatial (S2 distance + bound, golang/geo)
```

- **`internal/service`** — the core. Owns the domain entity (`ChargePoint`),
  validation, the `ErrNotFound` sentinel, business operations, and the `Repo`
  port it depends on. Imports neither transport nor storage.
- **`internal/repository/{postgres,sqlite}`** — two storage adapters, each
  implementing `service.Repo`. Both reuse `internal/spatial` for the radius
  search. Selected at startup by `DB_DRIVER`.
- **`internal/handler`** — chi router, request decoding, response/error
  rendering, HTTP metrics. **Imports only `service`.**
- **`cmd/api`** — composition root: config, logger, the chosen adapter, wiring,
  graceful shutdown.

The `handler` depends on `service.ChargePointService`, the `service` depends on
`service.Repo`; both interfaces live with their consumer, so an adapter can grow
without breaking the layer above. `nil` dependencies panic at construction time.

## Quickstart

### SQLite (no Docker)

```bash
make run-sqlite          # builds, runs on :8080 against ./evcp.db (self-migrating)

curl -s localhost:8080/chargepoints -d '{
  "name":"Aldi Düsseldorf",
  "location":{"latitude":51.22,"longitude":6.77},
  "status":"AVAILABLE"
}' | jq
curl -s localhost:8080/chargepoints/<id> | jq
curl -s 'localhost:8080/chargepoints/nearby?lat=51.22&lon=6.77&radius=10' | jq
```

### Postgres (Docker)

```bash
make up                  # postgres → migrate → api on :8080
```

## REST API

Full contract: [`api/openapi.yaml`](api/openapi.yaml).

```
POST /chargepoints            → 201 / 400 / 500        idempotent on external_id
GET  /chargepoints/{id}       → 200 / 400 / 404 / 500
GET  /chargepoints/nearby     → 200 / 400 / 500        ?lat&lon&radius(km)
GET  /healthz                 → 200
GET  /metrics                 → prometheus exposition
```

`ChargePoint` body:

```json
{ "id":"…uuid…", "external_id":"OP-001", "name":"Aldi Düsseldorf",
  "location":{"latitude":51.22,"longitude":6.77}, "status":"AVAILABLE",
  "created_at":"…","updated_at":"…" }
```

`/nearby` items additionally carry `distance_km` and are sorted nearest-first.
Error body: `{ "code":"not_found", "message":"…", "request_id":"…" }`.
Internal errors are logged, never echoed into the body.

## Idempotency (and why no 409)

`external_id` is an **optional natural key** from the source system. When set, it
is `UNIQUE` and **Create is idempotent on it, first-write-wins**: the adapter
runs `INSERT … ON CONFLICT (external_id) DO NOTHING` and, on a conflict, returns
the **already-stored row unchanged**. The first create for an external_id
establishes the resource; every repeat returns that same row (same id) and never
mutates it.

Two properties fall out of first-write-wins:

- **Invariant result.** A repeat returns the same resource *regardless of its
  own payload* — strict idempotency, not "upsert with last write".
- **No overwrite.** A repeat cannot clobber an existing record, so there is no
  write-integrity risk from re-submission.

And a repeated create returns **`201` with the resource, never a
`409 Conflict`**. A 409 would turn create into an *existence oracle*: an attacker
could enumerate which `external_id`s exist by probing for conflicts. Returning
the same successful result regardless of prior state removes that signal.
Anonymous creates (no `external_id`) are never deduplicated — each inserts a new
row (NULLs don't collide in a unique index).

## Validation

| Reason (`code`)     | When                                            |
|---------------------|-------------------------------------------------|
| `missing_name`      | empty / whitespace-only `name`                  |
| `invalid_status`    | `status` not in `AVAILABLE\|OCCUPIED\|OFFLINE`  |
| `lat_out_of_range`  | `latitude` outside `[-90, 90]`                  |
| `lon_out_of_range`  | `longitude` outside `[-180, 180]`               |

Normalisation: `name` trimmed; empty `status` defaults to `AVAILABLE`; blank
`external_id` becomes null. Validation lives in the service tier; the handler
maps a `ValidationError` to `400` with the reason as `code`. CHECK constraints
in both schemas enforce the same invariants as a backstop.

## The /nearby query & performance

`Nearby` runs a **bounding-box prefilter** in SQL (indexed on
`(latitude, longitude)`) and then an **exact great-circle distance** filter in
Go, sorting by distance. Both come from `internal/spatial`, a thin wrapper over
**S2** (`github.com/golang/geo/s2`): the box is `Cap.RectBound()` (correct on the
sphere, incl. pole/antimeridian) and the distance is the S2 angle. The box only
needs recall; the distance pass trims it to the precise circle.

With **1M charge points** the box bounds the scanned set to the points in the
lat/lon rectangle, so a small radius stays fast; a huge radius degrades toward a
scan. See Trade-offs for the production answer (PostGIS).

## Configuration

Every knob is a CLI flag and an env var via `kouhin/envflag` (`--db-dsn` ⇄
`DB_DSN`; CLI wins). See `./bin/api -h` / [`.env.example`](.env.example).

| Variable                | Default     | Notes                              |
|-------------------------|-------------|------------------------------------|
| `DB_DRIVER`             | `postgres`  | `postgres` or `sqlite`             |
| `DB_DSN`                | —           | required for `postgres`            |
| `DB_MAX_CONNS`/`DB_MIN_CONNS` | `10`/`1` | postgres pool                   |
| `DB_CONNECT_TIMEOUT`    | `5s`        | postgres startup budget            |
| `DB_PATH`               | `evcp.db`   | sqlite file path (or `:memory:`)   |
| `LOG_LEVEL`/`LOG_FORMAT`| `info`/`json` |                                  |
| `HTTP_ADDR`             | `:8080`     |                                    |
| `HTTP_REQUEST_TIMEOUT`  | `5s`        | per-request budget (→ 504)         |
| `HTTP_READ/WRITE_TIMEOUT` | `5s`/`10s` |                                   |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s`       | graceful shutdown                  |

Postgres schema is applied out-of-band (golang-migrate, `migrations/`); the
binary never migrates at startup. SQLite self-initialises its schema on open —
fitting a single-file, no-Docker deployment.

## Metrics

| Metric                                   | Tier    | Labels                       |
|------------------------------------------|---------|------------------------------|
| `chargepoint_operation_total`            | service | `operation`, `result`        |
| `chargepoint_operation_duration_seconds` | service | `operation`                  |
| `http_requests_total`                    | handler | `method`, `route`, `status`  |
| `http_request_duration_seconds`          | handler | `method`, `route`, `status`  |

`route` is the chi pattern (`/chargepoints/{id}`), not the raw URL, to bound
label cardinality.

## Testing

```bash
make test       # unit tests, no docker (incl. real SQLite adapter)
make test-it    # adds postgres integration tests (testcontainers)
make cover      # coverage (excludes cmd/* and generated mocks)
make bench      # haversine / bounding-box benchmarks
make generate   # regenerate gomock mocks
```

- Mocks for `service.Repo` and `handler.ChargePointService` are generated with
  **uber-go/mock** (`mockgen`, see the `//go:generate` directives); tests drive
  them via `EXPECT()` rather than hand-written stubs.
- `internal/service` — validation table (every reason + ±90/±180 boundaries),
  propagation, metric emission, nil-dep panics.
- `internal/spatial` — S2-backed distance (known pairs) and bounding-box recall.
- `internal/repository/sqlite` — full adapter behaviour against a real temp-file
  database (no build tag): create/get/idempotency/nearby.
- `internal/repository/postgres` — constructor/pool guards, plus
  `integration_test.go` (`-tags integration`, testcontainers Postgres seeded
  from `migrations/`): create → get → idempotent re-create → nearby.
- `internal/handler` — every status code, validation 400s, malformed JSON, bad
  UUID, `/nearby` param parsing, `nearby` winning over `{id}`, error
  non-leakage, `request_id`, request-timeout 504, nil-dep panics.

## Trade-offs

Deliberately out of scope:

- **PostGIS `geography` + GiST `ST_DWithin`** — the production answer for radius
  search at scale (a true spherical index instead of a bbox scan). The model
  swaps in cleanly behind `service.Repo`. The math already uses S2, so the
  no-extension alternative is natural: store an **S2 cell id** column with a
  btree index and range-scan covering cells. Left out to keep this
  self-contained.
- **Authorization** — there is no auth. First-write-wins create means a repeat
  cannot overwrite an existing record, so re-submission is safe; but *updating*
  a charge point (a future `PUT`) would need an auth layer to guard who may
  write. Out of scope here.
- **Batch import** — an earlier `POST /chargepoints/batch` was dropped as beyond
  the brief; single create is already idempotent, and a batch endpoint over the
  same `service.Repo` would be a thin addition if needed.
- **Update / delete endpoints** — not requested; the model supports them.
- **In-memory adapter** — SQLite (`:memory:` or a file) already gives a
  zero-Docker backend, so a separate in-memory adapter would be redundant.
