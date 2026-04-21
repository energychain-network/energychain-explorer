# EnergyChain Explorer — Architecture

> **Goal:** production-grade Cosmos+EVM block explorer with sub-second
> page-load, low browser memory, low ops surface.

## 1. Service topology

```
                         ┌─────────────┐
       Cloudflare ─────► │   Nginx     │ (TLS, gzip, cache)
                         └──────┬──────┘
            ┌───────────────────┼─────────────────────┐
            ▼                   ▼                     ▼
      Next.js (web)      Go API (api)            Go indexer (writer)
      RSC + SSR/ISR      REST + WS               cosmos / evm / custom
            │                   │                     │
            │                   ▼                     │
            │              Redis (L1)                 │
            │                   │                     ▼
            └───────────────────┴─────────────► PostgreSQL 16 + TimescaleDB
                                                   (partitioned)
                                                       │
                                                       ▼
                                        verifier (Go) — solc + Sourcify
```

* **Single writer** (the indexer) eliminates write contention. The API is
  read-only (separate DB role `explorer_ro`).
* **Stateless API + web** — scale horizontally behind Nginx.
* **Postgres** is the source of truth for everything user-facing. Redis is just
  an L1 read cache; loss of Redis is a non-event.
* **Tracing & metrics** — every Go service exposes `/metrics` on a separate
  port (`7070`/`7071`). Prometheus + Grafana stack provided in
  `deploy/docker-compose.monitoring.yml`.

## 2. Data model — main partitioned tables

| Table                    | Partition | Notes                                           |
| ------------------------ | --------- | ----------------------------------------------- |
| `blocks`                 | RANGE(height) | proposer joined to `validators.cons_addr`    |
| `cosmos_txs`             | RANGE(height) | events JSONB + GIN; signers + msg_types arrays  |
| `cosmos_messages`        | RANGE(height) | one row per `sdk.Msg` for fast per-msg lists    |
| `evm_txs`                | RANGE(height) | from/to/contract addresses indexed             |
| `evm_logs`               | RANGE(height) | `(address, topic0, height)` covers `eth_getLogs`|
| `evm_internal_txs`       | RANGE(height) | from `debug_traceBlockByNumber`                 |
| `token_transfers`        | RANGE(height) | derived from logs (ERC20/721/1155)              |
| `validator_signatures`   | RANGE(height) | uptime calc; cron prunes oldest                 |
| `oracle_data`            | RANGE(height) | feed timeseries                                 |

Custom modules each get a flat (non-partitioned) table that mirrors the chain's
collections (`energy_records`, `energy_batches`, `oracle_feeds_latest`,
`identity_records`, `identity_events`, `audit_events`).

Materialised views (`mv_24h_overview`, `mv_minute_stats`, `mv_energy_daily`)
power the homepage without scanning hot partitions.

## 3. Indexer state machine

```
loop every PollInterval:
  cp ← state.last_height
  for h in cp+1 .. min(cp+batch, latest):
      block        ← rpc.Block(h)
      blockResults ← rpc.BlockResults(h)
      if block.parent_hash ≠ db.tip.hash:
          ancestor ← reorg.CommonAncestor(h-1)
          reorg.Rewind(ancestor); break
      tx ← begin
        write blocks, cosmos_txs, cosmos_messages, validator_signatures
        write evm_txs, evm_logs, token_transfers (best-effort)
        write energy/oracle/identity/audit (custom decoder)
        update indexer_state (last_height, last_hash)
      tx ← commit
```

Failure of EVM ingestion does **not** roll back Cosmos ingestion (chain still
advances even if the EVM JSON-RPC node is briefly unhealthy). Failure of the
custom decoder is also non-fatal — recorded in metrics.

## 4. API surface

### Native (`/api/v1/...`)

```
GET /overview             24h overview + latest height
GET /chain                static chain info (id, prefix, denom)

GET /blocks?limit=N
GET /blocks/:height

GET /txs/cosmos?limit=N
GET /txs/evm?limit=N
GET /txs/:hash            auto-detects cosmos vs evm by 32-byte hash

GET /address/:addr        unifies bech32 + 0x lookups

GET /validators
GET /energy/records?category=&submitter=&limit=
GET /energy/batches?limit=
GET /oracle/feeds
GET /identity?role=
GET /audit?actor=&type=

GET /search?q=
```

### Compatibility (planned)

* `/api/v2/...` — Blockscout v2 partial mapping (`/blocks`, `/transactions`,
  `/addresses/:hash`, `/tokens`).
* `/cosmos/v1beta1/...` — minimal Cosmos REST proxy (`/blocks/:h`,
  `/txs/:h`, `/staking/validators`) so existing tooling (ping.pub, restake)
  works against the explorer without hitting the validator nodes.

### WebSocket (`/ws`)

```jsonc
client → { "action": "subscribe", "channels": ["blocks", "evm_txs"] }
server → { "channel": "blocks", "payload": { ... block summary ... } }
```

The indexer publishes to Redis pub/sub channels `explorer.blocks`,
`explorer.cosmos_txs`, `explorer.evm_txs`; the API hub fans them out to
subscribed websocket clients.

## 5. Frontend — Next.js 14 (App Router)

* **RSC + ISR** for list/detail pages → static-cdn-friendly, ≤ 95 KB JS first
  load (verified in `next build` output).
* Pure Tailwind theme (no shadcn dependency) — bundle stays small.
* Search box submits to `/search` which calls `/api/v1/search` and 302s to
  the matching detail page.
* Long lists use `@tanstack/react-virtual` (added but not yet wired in for
  blocks/txs — TODO in `app/blocks/page.tsx`). Pagination is cursor-based on
  the API.
* Pages defined: `/`, `/blocks`, `/blocks/[height]`, `/txs`, `/tx/[hash]`,
  `/address/[addr]`, `/validators`, `/validators/[op]`, `/energy`, `/oracle`,
  `/identity`, `/audit`, `/search`, `/not-found`.

## 6. Performance targets

| Metric                            | Target          | Strategy                                            |
| --------------------------------- | --------------- | --------------------------------------------------- |
| Homepage TTFB                     | < 200 ms        | RSC + Redis + 2s materialised views                 |
| Block / tx detail TTFB            | < 300 ms        | unique index lookups, no joins on hot tables        |
| Address page TTFB                 | < 500 ms        | per-table count + balance cache                     |
| WebSocket latency (commit→fanout) | < 1 s           | Redis pubsub, no polling                            |
| Indexer throughput                | ≥ 50 blocks/s   | single tx per block, ON CONFLICT DO NOTHING         |
| Postgres disk for 1M blocks       | ~ 80 GB         | partitioned, BRIN on height/time                    |
| Browser JS shared                 | < 100 KB gz     | RSC + no heavy client libs                          |

## 7. Security posture

* API uses a **read-only Postgres role** (`explorer_ro`) — no SQL injection
  can mutate state.
* Per-IP token-bucket rate limit (configurable, default 10 RPS).
* CORS allow-list (default `*`; tighten for production).
* Verifier is a **separate process** with restricted capabilities (good
  candidate for `nsjail` or `gVisor` so rogue bytecode cannot escape).
* No private keys ever touch the explorer — all signing happens on user
  wallets / chain operators.

## 8. Deployment

```bash
cp explorer/.env.example explorer/.env   # edit endpoints + secrets
cd explorer/deploy
docker compose up -d postgres redis      # bootstrap stores
docker compose run --rm indexer /usr/local/bin/indexer migrate up
docker compose up -d                     # bring up indexer + api + web
```

For monitoring:

```bash
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d
```

Open <http://localhost:3000> (web), <http://localhost:8080/api/v1/overview>
(API), <http://localhost:9090> (Prometheus), <http://localhost:3001>
(Grafana, default `admin/admin`).
