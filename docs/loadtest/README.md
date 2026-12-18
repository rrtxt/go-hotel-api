# Load Test Reports

Each load test run gets one report, written from [`TEMPLATE.md`](TEMPLATE.md).

## Running a test

```sh
make docker-up              # build and start api, postgres and the monitoring stack
make docker-seed            # seed cities, hotels and prices (first time, or when the dataset changes)
make loadtest profile=load  # smoke | load | stress
```

Grafana: http://localhost:3000 (dashboards: Hotel API, k6, PostgreSQL). Prometheus: http://localhost:9090.

To get clean query stats, reset `pg_stat_statements` before the run:

```sh
docker compose exec postgres psql -U postgres -d hotel-api -c "SELECT pg_stat_statements_reset();"
```

## Writing the report

1. Copy `TEMPLATE.md` to `YYYY-MM-DD-<profile>.md` (e.g. `2026-10-10-load.md`).
2. Fill in every `___`, and check the pre-filled system design against the current code.
3. Save Grafana screenshots in `img/<TESTID>/`.
4. Link the previous report in the summary so runs can be compared.

## Reports

| Date | Profile | Commit | Verdict | Report |
| ---- | ------- | ------ | ------- | ------ |
| 2026-10-10 | smoke | `0a264f8` | ❌ FAIL | [2026-10-10-smoke.md](2026-10-10-smoke.md) |
| 2026-12-18 | load | `7ae8b35` + uncommitted | ❌ FAIL (only hotel_prices p95 140 ms) | [2026-12-18-load.md](2026-12-18-load.md) |
| 2026-12-18 | load | `5480d54` | ✅ PASS | [2026-12-18-load-2.md](2026-12-18-load-2.md) |
