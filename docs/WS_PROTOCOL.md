# WebSocket protocol

The explorer's WebSocket endpoint pushes block / tx / per-address events with
sub-second latency. Connections are HTTP-upgraded at:

```
ws(s)://<host>/ws
```

There is no auth on the WebSocket today — rate limiting is per-IP. A connection
gets the `blocks` channel by default.

## Frames

Every server frame is a single JSON object:

```json
{ "channel": "blocks", "payload": { ... } }
```

Heartbeats arrive as `{ "channel": "pong", "payload": <unix_ts> }` after a
client `ping` frame and as a Gorilla-level WebSocket PING (binary opcode `0x9`)
every 30s.

## Client → server commands

Clients send single-line JSON commands:

```json
{ "action": "subscribe",   "channels": ["blocks", "cosmos_txs", "evm_txs"] }
{ "action": "unsubscribe", "channels": ["evm_txs"] }
{ "action": "ping" }
```

Limits (per connection):
- max channels: **32**
- max incoming frame: **64 KiB**
- read deadline: **90 s** (refreshed by any pong / data frame)

The server hard-caps total subscribers at **5000** and returns HTTP 503
otherwise. Slow consumers' messages are dropped (counted by `ws_dropped_total`)
rather than blocking the hub.

## Channels

| channel             | payload                                                              |
|---------------------|----------------------------------------------------------------------|
| `blocks`            | block summary (`height`, `hash`, `num_txs`, `gas_used`, `proposer`) |
| `cosmos_txs`        | cosmos tx summary                                                    |
| `evm_txs`           | EVM tx summary                                                       |
| `energy`            | `{ kind: "record"\|"batch", id, category?, submitter, height, time }` |
| `oracle`            | `{ feed_id, value, oracle, height, time }`                           |
| `identity`          | `{ address, role, kind, height, time }` (kind ∈ register/update/revoke) |
| `audit`             | `{ id, event_type, actor, height, time }`                            |
| `address:<addr>`    | `{ "kind": "cosmos_tx" \| "evm_tx", "tx": ... }`                     |

`<addr>` is lowercased — both bech32 and 0x form are valid.

## Reconnect & backfill

The recommended pattern is:
1. Open the socket and subscribe.
2. Issue a REST `GET /api/v1/blocks?limit=20` (and similar) to backfill.
3. Stream subsequent updates from the WS frames, dedup by hash/height.

The `useWS` React hook in `web/lib/ws.ts` already handles reconnect with
exponential backoff (capped at 15 s) and a stale-detector that closes the
socket when no frames arrive for 60 s.
