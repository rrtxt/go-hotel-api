# go-hotel-api

A hotel search API in Go, built as a lab for one question: **how do you scale a read-heavy endpoint when the database is the bottleneck?**

Searching for a hotel looks like a simple read. It isn't. "Which hotels in these cities have a price for every night of my stay, sorted by average price?" touches thousands of hotels and tens of thousands of price rows per request. This repo takes that query from falling over at 10 req/s to serving 200 req/s with zero errors on a laptop. Each step is measured with k6, Prometheus and `pg_stat_statements`, and written up.

| | First cached load run | Latest load run |
| --- | --- | --- |
| Failed requests at up to 200 req/s | 26.9% | **0 of 39,914** |
| Search p95 | 5.04 s | **20 ms** |
| Redis memory | 1 GB, full, evicting | **33 MB** |

**The story:** [docs/cache-story.md](docs/cache-story.md) covers what was tried, what worked, and what made things worse.
**The evidence:** [docs/loadtest/](docs/loadtest/README.md) has one report per test run, with thresholds, per-stage tables, resource usage and query stats.

---

## What's been tried

| Date | Change | Result (`load` profile, up to 200 req/s) | Report |
| ---- | ------ | ------ | ------ |
| 10 Oct | Baseline, no cache | Couldn't sustain 10 req/s; 53% errors in the smoke test | [smoke](docs/loadtest/2026-10-10-smoke.md) |
| 13 Nov | Faster queries + Redis cache keyed by the exact search | Knee at ~40 req/s, 26.9% errors. Redis full at 1 GB, 60% hit rate | [smoke](docs/loadtest/2026-11-13-smoke.md), [load](docs/loadtest/2026-11-13-load.md) |
| 14 Nov | Singleflight on cache misses | **Worse**: 34.6% errors. Reverted | [load](docs/loadtest/2026-11-14-load.md) |
| 14 Nov | City list kept in API memory | 19.6% errors; hotel pages starved for DB connections | [load](docs/loadtest/2026-11-14-load.md) |
| 18 Dec | Cache per (city, night) in compact binary, plus a DB bulkhead and request deadlines | 0.35% errors, search p95 26 ms, Redis 33 MB | [load](docs/loadtest/2026-12-18-load.md) |
| 18 Dec | TTL jitter (±20%) + one-query price endpoint | **0 errors**, search p95 20 ms | [load](docs/loadtest/2026-12-18-load-2.md) |


## How the read path works now

```mermaid
flowchart LR
    client[Client] --> api[Go API]
    api -->|city names, hotel names<br/>in memory, refreshed every minute| mem[(API memory)]
    api -->|one MGET per search| redis[(Redis<br/>prices per city per night)]
    api -->|misses only, max 12 at once| pg[(PostgreSQL)]
```

A search for `location=jakarta&check_in=2027-01-10&check_out=2027-01-13`:

1. **Cities are matched in memory.** All city names are loaded at startup and refreshed every minute, so a search never needs a DB connection just to resolve the location.
2. **Prices come from Redis, one entry per city and night.** The key is `hotel:night-prices:v1:<city_id>:<date>`, and each entry holds every priced hotel in that city for that night, as varint pairs of hotel id gap and price in cents. One `MGET` fetches all the nights a search needs. A 3-night and a 4-night stay that overlap share entries, which is why the whole working set fits in about 33 MB.
3. **Only missing nights go to Postgres**, in one query, and are written back in one pipeline. Entries live 5 min ± 20%. The jitter stops entries written together from all expiring together.
4. **The stay is composed in Go.** The API intersects the nights, sums the prices, filters, sorts, pages, and adds names from the in-memory hotel list.
5. **The database is fenced off.** Search queries may hold at most 12 of the 25 pool connections and wait at most 1 s for one, then get a 503. Every request has a 5 s deadline. A search burst fails fast instead of making hotel pages wait.

Hotel detail and price endpoints read Postgres directly. They're cheap primary-key lookups.

## Stack

- **API:** Go 1.26, Gin, sqlx + lib/pq, go-redis v9, Prometheus client
- **Data:** PostgreSQL 17 (with `pg_stat_statements`), Redis 8
- **Load and observability:** k6, Prometheus, Grafana, cAdvisor, postgres-exporter, redis-exporter
- Everything runs in Docker Compose with CPU and memory limits (API 2 CPU, Postgres 2 CPU, Redis 1 CPU), so runs are comparable.

## Quick start

Requires Docker, Go 1.26 (for the seeders) and `make`.

```sh
make docker-up      # build the API and start postgres, redis, migrations and monitoring
make docker-seed    # 514 cities, 70,000 hotels, ~25M nightly prices (takes a while)
```

| Service | URL |
| ------- | --- |
| API | http://localhost:8088 |
| Grafana | http://localhost:3000 (dashboards: Hotel API, k6, PostgreSQL) |
| Prometheus | http://localhost:9090 |
| Postgres | `localhost:55432` |
| Redis | `localhost:56379` |

Try a search:

```sh
curl "http://localhost:8088/search?location=jakarta&check_in=2027-01-10&check_out=2027-01-13&limit=5"
```

Stop everything with `make docker-down`.

## Load testing

```sh
make loadtest profile=smoke   # 30 s at up to 10 req/s
make loadtest profile=load    # 7 min, ramping to 200 req/s
make loadtest profile=stress  # 5.5 min, ramping to 800 req/s
```

- **Traffic mix:** 80% search, 15% hotel detail, 5% hotel prices.
- **Thresholds:** < 1% errors; p95 < 500 ms for search and < 100 ms for the hotel endpoints.
- **Date mix:** `dates=realistic` (the default) clusters check-ins on the next few weeks and on weekends, like real traffic. `dates=uniform` spreads them evenly, which is the worst case for a cache.

To make runs comparable, the reports use this order:
1. Restart Postgres.
2. Flush Redis and reset its stats, and reset `pg_stat_statements`.
3. Run `smoke`.
4. Reset Redis and `pg_stat_statements` again.
5. Run `load`.

See [docs/loadtest/README.md](docs/loadtest/README.md) for the exact commands and the report template.

## Running the API without Docker

Create a `.env` with your database and Redis settings, run the migrations, and start the server:

```sh
make migrate-up     # needs golang-migrate
go run ./cmd/http
```

| Variable | Default | Purpose |
| -------- | ------- | ------- |
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, `DB_SSLMODE` | — | PostgreSQL connection |
| `DB_MAX_OPEN_CONNS` / `DB_MAX_IDLE_CONNS` | 25 / 25 | Connection pool size |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_DB`, `REDIS_PASSWORD` | `localhost`, `6379`, `0`, — | Redis connection |
| `SERVER_PORT` | `8080` | HTTP port |
| `SERVER_MODE` | `debug` | Gin mode; `release` turns off request logging |
| `REQUEST_TIMEOUT` | `5s` | Deadline for every request |
| `SEARCH_TIMEOUT` | `5s` | Deadline for a search |
| `SEARCH_MAX_DB_QUERIES` | `12` | Search queries allowed at once; keep it below the pool size |
| `SEARCH_QUEUE_TIMEOUT` | `1s` | How long a search waits for a query slot before a 503 |

## API

| Method | Path | Description |
| ------ | ---- | ----------- |
| `GET` | `/search` | Search hotels. Query: `location` (substring of a city name), `check_in`, `check_out` (YYYY-MM-DD, up to 30 nights), `min_price`, `max_price`, `sort` (`price_asc` / `price_desc`), `page`, `limit` (≤ 100) |
| `GET` `POST` | `/cities` | List or create cities |
| `GET` `PUT` `DELETE` | `/cities/:id` | Read, update or delete a city |
| `GET` `POST` | `/hotels` | List or create hotels |
| `GET` `PUT` `DELETE` | `/hotels/:id` | Read, update or delete a hotel |
| `GET` `PUT` | `/hotels/:id/prices` | List prices in a date range (`from`, `to`), or set one price for a range |
| `GET` `PUT` `DELETE` | `/hotels/:id/prices/:date` | Read, set or delete one night's price |
| `GET` | `/healthz` | Health check (pings Postgres) |
| `GET` | `/metrics` | Prometheus metrics |

Search results can lag writes: a price change, or a hotel moving city, shows up in search within about 6 minutes (the cache TTL of 5 min ± 20%), and new, renamed or deleted cities and hotels within a minute. That's the trade-off the cache makes.

## Project layout

```
cmd/http/            API entry point
cmd/seed/            seeders for cities, hotels and prices
db/migrations/       SQL migrations
internal/cache/      in-memory city and hotel lists, Redis night-price cache
internal/service/    business logic, including search composition and the DB bulkhead
internal/repository/ SQL queries
internal/handler/    HTTP handlers
internal/middleware/ request deadlines
internal/metrics/    Prometheus metrics
loadtest/k6/         k6 scenario
deploy/              Prometheus and Grafana provisioning
docs/                the write-up and one report per load-test run
```

## What's next

- Run the `stress` profile to find the next knee. At 200 req/s the API's CPU (0.88 of 2 cores) is the busiest resource, ahead of Postgres.
- Profile the cache-hit path, which decodes and sorts every hotel in the matched cities to return one page.
- Add latency histogram buckets below 5 ms. The hotel endpoints now sit entirely in the lowest bucket.
