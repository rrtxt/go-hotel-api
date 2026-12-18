# How the shape of a cache key took a hotel search API from 27% errors to zero

*Go · PostgreSQL · Redis · k6 load tests*

Ten weeks of load-testing one hotel search API on a laptop. Each step was measured: the obvious fix that made things worse, the cache that filled 1 GB and still missed 40% of the time, and the small change that finally removed the last errors.

| | First cached load run (13 Nov) | Final load run (18 Dec) |
| --- | --- | --- |
| Failed requests | **26.9%** | **0 of 39,914** |
| Search p95 | 5.04 s | 20 ms |

---

## The setup

| | |
| --- | --- |
| **API** | Go 1.26, Gin, sqlx, 2 CPU |
| **Database** | PostgreSQL 17, 2 CPU |
| **Data** | 514 cities, 70,000 hotels, 25.3M nightly prices |
| **Cache** | Redis, 1 GB memory limit |
| **Load** | k6, ramping to 200 req/s over 7 minutes |
| **Traffic mix** | 80% search, 15% hotel detail, 5% price list |
| **Pass bar** | < 1% errors; p95 under 500 ms for search, 100 ms for hotel pages |
| **Hardware** | One laptop (Ryzen 5 5600H), everything in Docker |

A search asks: which hotels in these cities have a price for every night of my stay, sorted by average price? A long stay in a big city touches thousands of hotels and tens of thousands of price rows.

---

## The run log

### 10 Oct — No cache ❌ (smoke)

Even the gentle 10 req/s smoke test fell over. A big-city search used up to a third of a second of Postgres CPU, and Postgres sat at 2 of 2 cores.

- Completed **0.75 req/s**
- p95 **40.8 s**
- Errors **53%**

### 13 Nov — Faster queries, plus a Redis cache keyed by the exact search ❌ (load)

The smoke test passed for the first time. Under real load it broke at about 40 req/s. Redis filled its 1 GB and kept evicting, because one search across a big city was a 1.2–4.3 MB entry. Hit rate: 60%.

- Errors **26.9%**
- Search p95 **5.04 s**
- Redis **1 GB, full**

### 14 Nov — Two textbook fixes, measured ❌ (load)

- **Request coalescing (singleflight)** made things worse: few identical searches missed at the same moment, so there was little to merge. Errors rose to **34.6%**. Reverted.
- **City list in API memory** cut errors to **19.6%**, but hotel pages now queued behind slow searches for database connections. Price-list p95 hit 39 s.

### 18 Dec — Re-shape the cache key, and fence off the database ⚠️ (load, 1 threshold missed)

One cache entry per **city and night** instead of per search, stored as compact binary. Any stay is assembled in Go from its nights, so overlapping searches share entries. Searches may hold at most 12 of the 25 database connections, wait at most 1 s for one, and every request has a 5 s deadline.

Almost everything passed. The one miss came from a burst about 5½ minutes in, when the entries written during warm-up all expired together.

- Errors **0.35%**
- Search p95 **26 ms**
- Redis **33 MB**
- Postgres time on searches **3,860 s → 206 s**

### 18 Dec — Randomise expiry, merge two queries ✅ (load)

Each entry now lives 5 minutes ± 20%, so entries written together expire at different times. The price-list endpoint checks the hotel and reads its prices in one query instead of two.

- Errors **0 / 39,914**
- Search p95 **20 ms**
- Hotel p95 **3.4 ms**
- Prices p95 **5.1 ms**

---

## Same test, five builds

All five runs use the identical 7-minute load profile, ramping to 200 req/s.

| Build | Date | Failed requests (target < 1%) | Search p95 (target < 500 ms) |
| --- | --- | --- | --- |
| Search cache | 13 Nov | 26.9% ❌ | 5.04 s ❌ |
| Singleflight | 14 Nov | 34.6% ❌ | 5.03 s ❌ |
| Cities in memory | 14 Nov | 19.6% ❌ | 5.06 s ❌ |
| Per-night cache | 18 Dec | 0.35% ✅ | 26 ms ✅ |
| **TTL jitter** | 18 Dec | **0%** ✅ | **20 ms** ✅ |

---

## The change that mattered most: the key

**Before: one entry per search**

```
hotel:search:v2:<check-in>:<check-out>:<hash of city ids>
```

- A 3-night and a 4-night stay share nothing
- Stored as JSON with decimal prices
- Big-city entries up to 4.3 MB
- 1 GB full, evicting, 60% hits

**After: one entry per city and night**

```
hotel:night-prices:v1:<city>:<date>
```

- Every stay is built from shared nights
- Hotel id and price as varints, a few bytes each
- 33 MB for the whole working set, 96% key hits

---

## What I took away

1. **What you cache matters more than whether you cache.** The same Redis went from full and evicting to 3% used. The data stayed the same; only the unit stored changed, to one that many searches reuse.
2. **Measure the textbook fixes too.** Singleflight is the standard answer to cache stampedes. Here it raised errors from 26.9% to 34.6%, because the problem wasn't identical requests arriving together.
3. **Let overload fail fast, and only where it starts.** Capping search at 12 database connections with a 1 s wait meant a search burst returned quick 503s instead of making hotel pages wait 60 seconds.
4. **Expiry is a load event.** A fixed TTL turns a fast warm-up into a synchronised refill five minutes later. A random ±20% spread was a one-line fix.
5. **One run on a laptop is noisy.** Half an hour before the final run, the same build had 4 errors and spent 4.5× more database time on refills. I now repeat runs before trusting a small difference.

---

*Every number comes from a k6 summary, Prometheus or `pg_stat_statements` recorded in the project's [load-test reports](loadtest/README.md). Everything ran on one laptop, so these numbers compare builds with each other. They are not production capacity.*

*Next: push past 200 req/s with the stress profile. The API's CPU (0.88 of 2 cores at 200 req/s) is now the busiest resource.*
