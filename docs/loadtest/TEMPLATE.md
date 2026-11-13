# Load Test Report — `<TESTID>`

> Copy this file to `docs/loadtest/YYYY-MM-DD-<profile>.md` before filling it in.
> Values already filled in come from the repo at the time the template was written. Check them against
> `docker-compose.yml`, `loadtest/k6/search.js` and `db/migrations/` and update anything that changed.
> Replace every `___` with a value.

| Field        | Value                                    |
| ------------ | ---------------------------------------- |
| Test ID      | `___` (k6 `TESTID` tag)                  |
| Date         | ___                                      |
| Author       | ___                                      |
| Git commit   | `___` (`git rev-parse --short HEAD`)     |
| Profile      | smoke / load / stress                    |
| Script       | `loadtest/k6/search.js`                  |
| Verdict      | ✅ PASS / ❌ FAIL (all thresholds met?)   |

## Summary

- **Max sustained throughput:** ___ req/s with p95 < ___ ms and error rate < ___ %
- **Breaking point / knee:** ___ req/s (latency or errors start climbing)
- **Main bottleneck:** ___ (API CPU / DB pool / Postgres CPU / slow query / I/O)
- **Compared to previous run:** ___ (link to previous report, better/worse by ___)

---

## 1. System Design (Current State)

### 1.1 Architecture

```mermaid
flowchart LR
    k6[k6 load generator] -->|HTTP| api[api: Go / Gin]
    api -->|database/sql, pool 25| pg[(PostgreSQL 17)]
    k6 -.->|remote write| prom[Prometheus]
    prom -.->|scrape /metrics| api
    prom -.->|scrape| pgexp[postgres-exporter] -.-> pg
    prom -.->|scrape| cadv[cAdvisor: container CPU/mem]
    graf[Grafana] -.-> prom
```

All services run with Docker Compose (`docker-compose.yml`, project `hotel-loadtest`) on a single host.

### 1.2 Components

| Service           | Image / Version                          | CPU limit | Memory limit | Notes                                  |
| ----------------- | ---------------------------------------- | --------- | ------------ | -------------------------------------- |
| api               | built from `Dockerfile` (Go 1.26, distroless static) | 1 | 256 MB | `SERVER_MODE=release`, no request logging |
| postgres          | `postgres:17`                            | 2         | 1536 MB      | `shm_size: 512mb`                      |
| redis             | `redis:8-alpine` (`___`)                 | 1         | 1280 MB      | `maxmemory 1gb`, `allkeys-lru`, no persistence |
| k6                | `grafana/k6:latest` (`___`)              | none      | none         | shares host CPU with everything else   |
| prometheus        | `prom/prometheus:latest`                 | none      | none         | scrape interval 5s                     |
| postgres-exporter | `prometheuscommunity/postgres-exporter`  | none      | none         | `--collector.stat_statements`          |
| redis-exporter    | `oliver006/redis_exporter`               | none      | none         |                                        |
| cadvisor          | `ghcr.io/google/cadvisor:v0.53.0`        | none      | none         | housekeeping 5s                        |
| grafana           | `grafana/grafana:latest`                 | none      | none         |                                        |

### 1.3 Application configuration

| Setting                | Value |
| ---------------------- | ----- |
| `DB_MAX_OPEN_CONNS`    | 25    |
| `DB_MAX_IDLE_CONNS`    | 25    |
| `DB_CONN_MAX_LIFETIME` | 5m    |
| Middleware             | `gin.Recovery`, Prometheus metrics middleware |
| Caching                | Redis, `/search` only. Key: city ids + check-in + check-out; holds every priced hotel, sorted, filtered and paged in Go. TTL 5 min, 1 min for empty results. |

### 1.4 PostgreSQL configuration

| Parameter                  | Value                |
| -------------------------- | -------------------- |
| `shared_buffers`           | 512MB                |
| `effective_cache_size`     | 1GB                  |
| `work_mem`                 | 16MB                 |
| `maintenance_work_mem`     | 256MB                |
| `max_connections`          | 100                  |
| `random_page_cost`         | 1.1                  |
| `shared_preload_libraries` | `pg_stat_statements` |

### 1.5 Data model and indexes

| Table                | Key / Indexes                                                        |
| -------------------- | -------------------------------------------------------------------- |
| `cities`             | PK `id`                                                              |
| `hotels`             | PK `id`; `idx_hotels_city_id ON hotels(city_id) WHERE deleted_at IS NULL` |
| `hotel_daily_prices` | PK `(hotel_id INT, stay_date DATE)` (no surrogate id)                |

Latest migration applied: `___` (e.g. `000005_lean_hotel_daily_prices_primary_key`)

### 1.6 Dataset

Seeded with `make docker-seed` (70,000 hotels, of which 50,000 are in Jakarta cities, seed 42; prices from
`PRICE_FROM`–`PRICE_TO`, 1% of nights without a price, peak dates ×1.5).

| Table                | Rows | Total size (table + indexes) |
| -------------------- | ---- | ---------------------------- |
| `cities`             | ___  | ___                          |
| `hotels`             | ___  | ___                          |
| `hotel_daily_prices` | ___  | ___                          |

Price date range: `___` → `___`

```sql
-- Run with: docker compose exec postgres psql -U postgres -d hotel-api
SELECT relname, n_live_tup AS rows, pg_size_pretty(pg_total_relation_size(relid)) AS total_size
FROM pg_stat_user_tables ORDER BY pg_total_relation_size(relid) DESC;

SELECT min(stay_date), max(stay_date) FROM hotel_daily_prices;
```

### 1.7 Endpoints under test

| k6 tag         | Endpoint                  | Share of traffic |
| -------------- | ------------------------- | ---------------- |
| `search`       | `GET /search`             | 80%              |
| `hotel_detail` | `GET /hotels/:id`         | 15%              |
| `hotel_prices` | `GET /hotels/:id/prices`  | 5%               |

### 1.8 Changes since the previous report

- ___ (commits, migrations, config changes; `git log --oneline <prev-commit>..HEAD`)

---

## 2. Machine Specification

> k6, the API, Postgres and the monitoring stack all run on this one machine and compete for CPU.
> The numbers here compare runs with each other. They are not production capacity.

### 2.1 Host

| Item             | Value | How to get it |
| ---------------- | ----- | ------------- |
| CPU model        | ___   | `Get-CimInstance Win32_Processor \| Select Name, NumberOfCores, NumberOfLogicalProcessors, MaxClockSpeed` |
| Cores / threads  | ___   | same as above |
| RAM              | ___   | `(Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB` |
| Disk             | ___ (NVMe / SATA SSD / HDD) | `Get-PhysicalDisk \| Select FriendlyName, MediaType, BusType` |
| OS               | ___   | `systeminfo \| findstr /B /C:"OS Name" /C:"OS Version"` |
| Power plan       | ___   | `powercfg /getactivescheme` (on a laptop, plugged in?) |
| Other load       | ___   | other heavy apps open during the test? |

### 2.2 Docker

| Item                     | Value | How to get it |
| ------------------------ | ----- | ------------- |
| Docker Desktop version   | ___   | `docker version --format '{{.Server.Version}}'` |
| Backend                  | WSL2  | |
| CPUs available to Docker | ___   | `docker info --format '{{.NCPU}}'` |
| Memory available to Docker | ___ | `docker info --format '{{.MemTotal}}'` |
| `.wslconfig` limits      | ___   | `Get-Content $env:USERPROFILE\.wslconfig` |

---

## 3. Test Scenario

### 3.1 Executor

- `ramping-arrival-rate` (open model: k6 keeps the request rate even when the API slows down)
- `preAllocatedVUs: 50`, `maxVUs: 1000`, `timeUnit: 1s`

### 3.2 Load profiles (target req/s at the end of each stage)

| Profile | Stages | Duration |
| ------- | ------ | -------- |
| smoke   | 30s → 10 | 30s |
| load    | 30s → 20, 1m → 50, 1m hold 50, 1m → 100, 1m hold 100, 1m → 200, 1m hold 200, 30s → 0 | 7m |
| stress  | 1m → 100, 2m → 400, 2m → 800, 30s → 0 | 5m30s |

Profile used for this run: **___**. Date mix (`DATE_MIX`, or `make loadtest dates=…`): **realistic / uniform**. Overrides (`MAX_HOTEL_ID`, `BASE_URL`, …): ___

### 3.3 Request mix

- **search (80%)**: location from a weighted list (Jakarta areas weighted heaviest); dates depend on `DATE_MIX`:
  - `realistic` (default from 2026-11-13): check-in 1–14 days ahead 50%, 15–45 days 30%, 46–90 days 20%,
    with Friday and Saturday check-ins weighted ×3; nights 1/2/3/4/5 at 30/35/20/10/5%;
  - `uniform` (every run before 2026-11-13): check-in 1–90 days ahead and 1–5 nights, all equally likely;
  `sort=price_asc` 70% / `price_desc` 30%; page 1 80%, pages 2–5 20%; `limit=20`;
  price filter on 50% of requests (`max_price=500000` 30%, `500000–1500000` 15%, `min_price=2000000` 5%).
- **hotel_detail (15%)**: random hotel id in `1..MAX_HOTEL_ID` (70000).
- **hotel_prices (5%)**: random hotel id in `1..MAX_HOTEL_ID`.

### 3.4 Thresholds (pass criteria)

| Metric                                  | Target   |
| --------------------------------------- | -------- |
| `http_req_failed`                       | < 1%     |
| `http_req_duration{name:search}` p95       | < 500 ms |
| `http_req_duration{name:hotel_detail}` p95 | < 100 ms |
| `http_req_duration{name:hotel_prices}` p95 | < 100 ms |

---

## 4. Results

### 4.1 k6 summary

<details>
<summary>Raw k6 end-of-test output</summary>

```text
paste the k6 summary here
```

</details>

### 4.2 Thresholds

| Metric                    | Target   | Actual | Result |
| ------------------------- | -------- | ------ | ------ |
| `http_req_failed`         | < 1%     | ___    | ✅ / ❌ |
| search p95                | < 500 ms | ___    | ✅ / ❌ |
| hotel_detail p95          | < 100 ms | ___    | ✅ / ❌ |
| hotel_prices p95          | < 100 ms | ___    | ✅ / ❌ |

### 4.3 Overall

| Metric                    | Value |
| ------------------------- | ----- |
| Total requests            | ___   |
| Average throughput        | ___ req/s |
| Peak throughput reached   | ___ req/s |
| Error rate                | ___ % |
| `dropped_iterations`      | ___ (k6 could not start requests on time) |
| Max VUs used              | ___ / 1000 |
| Data received / sent      | ___ / ___ |

### 4.4 Latency per endpoint (ms)

| Endpoint     | Requests | avg | p50 | p95 | p99 | max | Error % |
| ------------ | -------- | --- | --- | --- | --- | --- | ------- |
| search       | ___      | ___ | ___ | ___ | ___ | ___ | ___     |
| hotel_detail | ___      | ___ | ___ | ___ | ___ | ___ | ___     |
| hotel_prices | ___      | ___ | ___ | ___ | ___ | ___ | ___     |

### 4.5 Per stage (finding the knee)

Read from the k6 Grafana dashboard filtered by `testid`, one row per stage.

| Target req/s | Achieved req/s | search p95 (ms) | detail p95 (ms) | Error % | Dropped iterations | VUs |
| ------------ | -------------- | --------------- | --------------- | ------- | ------------------ | --- |
| ___          | ___            | ___             | ___             | ___     | ___                | ___ |
| ___          | ___            | ___             | ___             | ___     | ___                | ___ |
| ___          | ___            | ___             | ___             | ___     | ___                | ___ |

### 4.6 Resource usage at peak

| Resource                                  | Value at peak | Limit   | Source |
| ----------------------------------------- | ------------- | ------- | ------ |
| api CPU                                   | ___ %         | 1 core  | cAdvisor |
| api memory                                | ___ MB        | 256 MB  | cAdvisor |
| api in-flight requests                    | ___           |         | `http_requests_in_flight` |
| DB pool in use / open                     | ___ / ___     | 25      | `go_sql_in_use_connections`, `go_sql_open_connections` |
| DB pool wait count / wait time            | ___ / ___ s   |         | `go_sql_wait_count_total`, `go_sql_wait_duration_seconds_total` |
| postgres CPU                              | ___ %         | 2 cores | cAdvisor |
| postgres memory                           | ___ MB        | 1536 MB | cAdvisor |
| postgres active connections               | ___           | 100     | postgres-exporter |
| postgres cache hit ratio                  | ___ %         |         | postgres-exporter |
| temp files written                        | ___           |         | postgres-exporter |

### 4.7 Top queries (`pg_stat_statements`)

Reset before the run with `SELECT pg_stat_statements_reset();`, then collect after it:

```sql
SELECT left(query, 80) AS query, calls,
       round(mean_exec_time::numeric, 2) AS mean_ms,
       round(total_exec_time::numeric) AS total_ms,
       shared_blks_hit, shared_blks_read
FROM pg_stat_statements
ORDER BY total_exec_time DESC
LIMIT 5;
```

| Query (short) | Calls | Mean (ms) | Total (ms) | Blocks hit / read |
| ------------- | ----- | --------- | ---------- | ----------------- |
| ___           | ___   | ___       | ___        | ___ / ___         |

### 4.8 Dashboards

Grafana runs at http://localhost:3000. Set the time range to the test window and save screenshots in
`docs/loadtest/img/<TESTID>/`.

| Dashboard        | Screenshot |
| ---------------- | ---------- |
| Hotel API        | `![hotel-api](img/<TESTID>/hotel-api.png)` |
| k6               | `![k6](img/<TESTID>/k6.png)` |
| PostgreSQL       | `![postgres](img/<TESTID>/postgres.png)` |

---

## 5. Analysis

- **Bottleneck:** ___
- **Evidence:** ___ (e.g. "api CPU at 100% from 150 req/s while Postgres sat at 40%", "pool wait count grew after ___")
- **Observations:** ___ (latency spikes, errors by status code, GC pauses, slow queries)

## 6. Recommendations / Next Steps

| # | Action | Expected impact | Priority |
| - | ------ | --------------- | -------- |
| 1 | ___    | ___             | High / Med / Low |
| 2 | ___    | ___             | ___      |

---

## Appendix

### A. Commands run

```sh
make docker-up
make docker-seed            # only when the dataset changed
make loadtest profile=___ dates=realistic

# Or set the test ID yourself:
docker compose --profile loadtest run --rm -e PROFILE=___ -e DATE_MIX=realistic -e TESTID=___ k6 run -o experimental-prometheus-rw search.js
```

### B. Query plan for search (optional)

<details>
<summary>EXPLAIN (ANALYZE, BUFFERS)</summary>

```text
paste the plan here
```

</details>

### C. Notes

- ___
