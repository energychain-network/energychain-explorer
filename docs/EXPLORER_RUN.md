# EnergyChain Explorer — Operations runbook

## 0. Prerequisites

* A full archive node of EnergyChain reachable on:
  * CometBFT RPC `:26657`
  * Cosmos REST `:1317`
  * Cosmos gRPC `:9090`
  * EVM JSON-RPC `:8545` (`debug_traceBlockByNumber` enabled is recommended)
* Docker 24+ and docker compose v2 (or Kubernetes cluster).
* PostgreSQL 16 with the `timescaledb`, `pg_trgm`, `btree_gin` extensions.
* Redis 7+.

## 1. First-time bootstrap

```bash
git clone … && cd energy-chain/explorer
cp .env.example .env
$EDITOR .env

cd deploy
docker compose up -d postgres redis
docker compose run --rm indexer /usr/local/bin/indexer migrate up
docker compose up -d indexer api web
docker compose logs -f indexer            # watch it catch up
```

## 2. Common operations

### Resync from a specific height

```bash
psql $DATABASE_URL -c "UPDATE indexer_state SET last_height = 0, last_hash = NULL"
docker compose restart indexer
```

### Provision new partitions

A cron should run daily:

```bash
psql $DATABASE_URL -f /opt/explorer/migrations/0099_partitions.sql
```

The script is idempotent. Adjust the loop ceiling in
`migrations/0099_partitions.sql` if your chain produces more blocks than the
default 1 M-block window.

### Detach + archive cold partitions

```sql
ALTER TABLE blocks DETACH PARTITION blocks_h0;
-- pg_dump -t blocks_h0 | zstd > /archive/blocks_h0.sql.zst
DROP TABLE blocks_h0;
```

Repeat for `cosmos_txs_h*`, `evm_txs_h*`, etc. with the same suffix.

### Refresh stats by hand

```sql
REFRESH MATERIALIZED VIEW mv_minute_stats;
REFRESH MATERIALIZED VIEW mv_24h_overview;
REFRESH MATERIALIZED VIEW CONCURRENTLY mv_energy_daily;
```

The indexer refreshes every 60 s by default (`INDEXER_STATS_REFRESH`).

## 3. Scaling

| Bottleneck             | Symptom                          | Fix                                                  |
| ---------------------- | -------------------------------- | ---------------------------------------------------- |
| Indexer can't keep up  | `last_height` lag growing        | Increase `INDEXER_BATCH_SIZE`; add hardware          |
| API CPU saturated      | High p99, normal DB              | Scale `api` replicas; raise `API_RATE_LIMIT_RPS`     |
| Postgres CPU at 90 %   | Slow queries, long planner times | Add per-validator / per-address materialised views   |
| EVM tracing too slow   | `INDEXER_TRACE_ENABLED` ↑ time   | Run a dedicated archive node, or set to false        |

## 4. Failure modes

* **Cosmos RPC unreachable** — indexer exits the tick with an error and
  retries on the next `PollInterval`. No data corruption.
* **EVM RPC unreachable** — Cosmos data still ingested; EVM rows backfilled
  on next successful poll.
* **Postgres restart** — pgxpool reconnects; indexer resumes from
  `indexer_state.last_height`.
* **Reorg deeper than `INDEXER_REORG_DEPTH`** — manual intervention: reset
  `last_height` to a known-good ancestor and let the indexer re-walk.

## 5. Backup

* `pg_basebackup` of the data dir + WAL archiving (preferred).
* Daily `pg_dump --format=custom` of the live DB to S3.
* Cold partitions can be backed up once, then dropped from primary.
* `verification_queue` and `verified_contracts` should be backed up
  separately as they cannot be reconstructed from the chain.

## 6. Observability

Every service exposes `/metrics` (Prometheus) and `/health`:

* `indexer:7070` — ingestion rate, height lag, reorg counter, DB latency.
* `api:7071` — HTTP req rate, status, p99 latency, Redis hit-rate.
* `postgres-exporter:9187` — connection count, slow queries, replication lag.

The `docker-compose.monitoring.yml` adds Prometheus + Grafana wired to scrape
all of the above.

## 7. Upgrades

This explorer is decoupled from the chain — upgrade independently.

```bash
cd explorer
git pull
docker compose pull
docker compose up -d --remove-orphans
```

If a migration is part of the new release:

```bash
docker compose run --rm indexer /usr/local/bin/indexer migrate up
```

Always take a `pg_dump` snapshot before structural migrations on a populated DB.
