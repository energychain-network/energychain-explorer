# EnergyChain Explorer — REST + WS reference

Base URL: `https://<your-domain>/api/v1`

All endpoints return:

```jsonc
{ "data": <payload>, "meta"?: { ... } }
```

Errors return HTTP status with:

```jsonc
{ "error": "human-readable description" }
```

## Cache & rate limit

* CDN-friendly: hot endpoints set `Cache-Control: public, max-age=2,
  stale-while-revalidate=10`.
* Per-IP token bucket. Default 10 RPS. Configurable via `API_RATE_LIMIT_RPS`.

## Endpoints

### `GET /overview`
24h overview + latest tip. **Cached 2 s**.

### `GET /chain`
Static chain identifiers.

### `GET /blocks?limit=N` (default 25, max 100)
Latest blocks with proposer enriched from validators table.

### `GET /blocks/:height`
Single block with parent/app hash.

### `GET /txs/cosmos?limit=N`
Latest cosmos transactions.

### `GET /txs/evm?limit=N`
Latest EVM transactions.

### `GET /txs/:hash`
Auto-detect tx kind (32-byte hex hash). Returns `{ kind: "cosmos"|"evm", tx: ... }`.

### `GET /address/:addr`
Accepts both `0x…` and `<bech32>…`. Returns balances, counts, identity link.

### `GET /validators`
Sorted by voting power. Each entry includes `uptime_percent` over last 1 000
signed blocks.

### `GET /energy/records?category=&submitter=&limit=`
### `GET /energy/batches?limit=`
### `GET /oracle/feeds`
### `GET /identity?role=`
### `GET /audit?actor=&type=`

Custom-module readouts.

### `GET /search?q=`

Single field across heights, hashes, EVM addresses, bech32 addresses, validator
monikers. Returns `{kind, …}` describing where to navigate.

---

## WebSocket

`ws://<host>/ws` — JSON frames.

```jsonc
// subscribe
{ "action": "subscribe", "channels": ["blocks", "cosmos_txs", "evm_txs"] }

// unsubscribe
{ "action": "unsubscribe", "channels": ["evm_txs"] }

// server → client
{ "channel": "blocks", "payload": { "height": 12345, ... } }
```

Available channels:
* `blocks`
* `cosmos_txs`
* `evm_txs`
* `address:<addr>` *(planned)*
