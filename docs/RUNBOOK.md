# Explorer Runbook

This document is the on-call playbook for the EnergyChain block explorer
stack — `indexer`, `api`, `web`, `verifier`. Skim this first when paged.

## Topology

```
chain (CometBFT + EVM JSON-RPC)
        │
        ▼
    indexer ─── writes ───▶ Postgres ◀── reads ── api ── reads ── web
        │                     ▲
        └── pub/sub ─▶ Redis ─┘
                          │
                          └── ws hub fan-out
```

Single-writer rule: only `indexer` writes Postgres. The `api` and `verifier`
processes connect using the read-only role `explorer_ro`.

## Health probes

| Service   | URL                       | What it checks                  |
|-----------|---------------------------|---------------------------------|
| api       | `GET /health`             | bound to 200 always             |
| api       | `GET /api/v1/overview`    | DB query OK + cache OK          |
| indexer   | `GET :7070/metrics`       | exposes `indexer_last_height`   |
| postgres  | `pg_isready`              | connection ready                |
| redis     | `redis-cli ping`          | replies `PONG`                  |

## Common alerts

### `IndexerStalled`
`indexer_last_height` hasn't advanced for ≥3 m.

1. Check the indexer log: `docker logs explorer-indexer --tail=200`.
2. Confirm chain RPC: `curl http://<chain-host>:26657/status | jq .result.sync_info.latest_block_height`.
3. If the chain is up but the indexer is down, restart it. The next tick will
   pick up from the last checkpoint.
4. If you suspect a bad block: the runner already retries with exponential
   backoff; promote a debug build with `LOG_LEVEL=debug` to see the failing
   query.

### `IndexerLagHigh`
Persistent lag > 50 blocks.

1. Inspect `indexer_tick_duration_seconds` p95. If ingest is slow, look at
   Postgres `pg_stat_activity` for the writer's connection.
2. Increase `INDEXER_BATCH_SIZE` (default 10) cautiously; values above ~50
   start to bloat memory.
3. Check Postgres autovacuum and disk I/O — bloat from `evm_logs` or
   `validator_signatures` is the usual culprit.

### `APIHighErrorRate`
5xx rate > 0.5 req/s.

1. `kubectl logs -l app=explorer-api --tail=500 | grep -i error`.
2. If 5xx is concentrated on `/address/{addr}` or `/tokens/...`, suspect a
   rare row triggering a panic — inspect with the request-id from the access
   log.
3. The API is stateless; a rolling restart is safe.

### `APILatencyP99High`
p99 > 1.5 s for 10 m.

1. Check Postgres `pg_stat_statements` for the slowest read query.
2. Warm caches by issuing a few `/api/v1/overview` and the affected list
   endpoints — Cache-Control returns 2 s `max-age` so a single warm-up sticks.
3. Scale read replicas if the hot path is `evm_logs` or `cosmos_messages`.

### `WSDroppedFrames`
`ws_dropped_total` rate > 5/s.

1. Indicates slow consumers — usually browsers under heavy CPU. The hub
   intentionally drops rather than blocks; this should never affect Postgres.
2. If it correlates with `ws_subscribers_total > 4000`, plan capacity for a
   second API replica.

## Backups

Postgres logical dump (run from the API host or a dedicated bastion):

```sh
PGPASSWORD=… pg_dump --format=c \
  --host=$PGHOST --user=explorer --dbname=energychain_explorer \
  --file=/var/backups/explorer-$(date +%F).dump
```

Restore:

```sh
pg_restore --clean --if-exists --no-owner \
  --host=$PGHOST --user=explorer --dbname=energychain_explorer \
  /var/backups/explorer-2026-04-18.dump
```

The reorg + verifier state are all kept inside the same DB, so a single dump
is sufficient. Redis is purely a cache + pub/sub; no backup required.

## Reorg drill

We test the rewind path with `go test ./internal/reorg/...` (see
`reorg_test.go`). To run the integration test against a dev DB:

```sh
REORG_TEST_DSN=postgres://localhost:5432/energychain_explorer \
  go test ./internal/reorg/... -v
```

In production, a real reorg shows up as `Reorg detected, rewinding` in the
indexer log and the `indexer_reorgs_total` metric.
