<h1 align="center">EnergyChain Explorer</h1>

<p align="center">
  <em>Unified block explorer for EnergyChain — surfaces both Cosmos consensus state (validators, governance, slashing, IBC) and EVM activity (transactions, contracts, ERC-20 transfers) in a single UI.</em>
</p>

<p align="center">
  <a href="https://github.com/energychain-network/energychain-explorer/actions"><img src="https://img.shields.io/github/actions/workflow/status/energychain-network/energychain-explorer/ci.yml?branch=main" alt="CI"></a>
  <a href="https://golang.org"><img src="https://img.shields.io/badge/go-1.22%2B-00ADD8?logo=go" alt="Go 1.22+"></a>
  <a href="https://nextjs.org"><img src="https://img.shields.io/badge/next.js-14-000000?logo=next.js" alt="Next.js 14"></a>
  <a href="https://www.postgresql.org"><img src="https://img.shields.io/badge/postgres-16-336791?logo=postgresql" alt="Postgres 16"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License"></a>
</p>

---

## Table of contents

- [Why a custom explorer?](#why-a-custom-explorer)
- [Architecture](#architecture)
- [Components](#components)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [REST API](#rest-api)
- [WebSocket protocol](#websocket-protocol)
- [Deployment](#deployment)
- [Repository layout](#repository-layout)
- [Contributing](#contributing)
- [License](#license)

## Why a custom explorer?

EnergyChain is a hybrid Cosmos + EVM chain. Off-the-shelf tools only cover one half:

| Tool | What's missing |
|---|---|
| **ping.pub / Big Dipper** | No EVM transaction list, no contract decoder, no ERC-20 view. |
| **Blockscout** | No Cosmos modules, no validator set view, no IBC channels, no `x/energy` decoder. |

This explorer indexes both the EVM JSON-RPC and Tendermint RPC, joins the streams in Postgres, and renders them through a single Next.js front-end with first-class support for EnergyChain's custom modules (`x/energy`, `x/oracle`, `x/identity`, `x/audit`).

## Architecture

```
                    ┌────────────────────────────────────────┐
                    │            energychaind node            │
                    │  EVM RPC :8545/8546   Tendermint :26657 │
                    └───────────────┬────────────────────────┘
                                    │
              ┌─────────────────────┼─────────────────────┐
              ▼                     ▼                     ▼
       ┌──────────────┐    ┌──────────────┐      ┌────────────┐
       │ explorer-    │    │ explorer-    │      │  Redis     │
       │ indexer (Go) │───►│ api    (Go)  │◄─────┤  (cache    │
       │  - blocks    │    │  REST + WS   │      │   + ws)    │
       │  - txs       │    │              │      └────────────┘
       │  - logs      │    └──────┬───────┘
       │  - validators│           │
       └──────┬───────┘           │ JSON / WS
              │                   ▼
        ┌─────▼─────┐      ┌────────────────────┐
        │ Postgres  │      │  explorer-web      │
        │ +Timescale│      │  (Next.js 14)      │
        └───────────┘      └────────────────────┘
```

## Components

| Path | Stack | Purpose |
|---|---|---|
| `indexer/` | Go 1.22 | Subscribes to NewHeads + NewLogs, replays history, normalises blocks/txs/events into Postgres. |
| `api/`     | Go 1.22 (chi + pgx) | REST endpoints (`/v1/...`) and WebSocket pub/sub for live blocks/txs. |
| `web/`     | Next.js 14 (App Router, Tailwind, wagmi) | Public UI. |
| `verifier/`| Go      | Solidity source verification (Sourcify-compatible). |
| `sdk-js/`  | TypeScript | Thin client around the REST/WS API. |

## Quick start

> Requirements: **Go 1.22**, **Node 20**, **Postgres 16 + TimescaleDB**, **Redis 7**.

```bash
# 1. clone + install
git clone https://github.com/energychain-network/energychain-explorer.git
cd energychain-explorer
make deps

# 2. provision the database
psql -h localhost -U postgres -f indexer/migrations/0001_init.sql

# 3. start the indexer (consumes from a running energychaind)
export EXPLORER_PG_DSN="postgres://explorer:explorer@localhost:5432/energy_explorer"
export EXPLORER_EVM_WS="ws://localhost:8546"
export EXPLORER_TENDERMINT_RPC="http://localhost:26657"
make run-indexer

# 4. start the API
export EXPLORER_API_BIND=":8080"
export EXPLORER_REDIS_URL="redis://localhost:6379/0"
make run-api

# 5. start the web UI
cd web
cp .env.example .env.local      # set NEXT_PUBLIC_API_URL / NEXT_PUBLIC_WS_URL
npm ci && npm run dev           # http://localhost:3000
```

## Configuration

All services are configured via environment variables (12-factor). See [`docs/config.md`](./docs/config.md) for the full reference; the most common knobs are:

| Var | Default | Description |
|---|---|---|
| `EXPLORER_PG_DSN` | _required_ | Postgres DSN. |
| `EXPLORER_REDIS_URL` | _required_ | Redis URL for cache + pub/sub. |
| `EXPLORER_EVM_WS` | `ws://localhost:8546` | EVM WebSocket source. |
| `EXPLORER_TENDERMINT_RPC` | `http://localhost:26657` | Tendermint RPC source. |
| `EXPLORER_API_BIND` | `:8080` | API listen address. |
| `EXPLORER_REORG_DEPTH` | `12` | Confirmation depth for finalising blocks. |
| `NEXT_PUBLIC_API_URL` | _required_ | Browser-side REST base URL. |
| `NEXT_PUBLIC_WS_URL`  | _required_ | Browser-side WS URL. |

## REST API

Selected endpoints — see [`docs/rest-api.md`](./docs/rest-api.md) for the full OpenAPI spec.

```
GET  /v1/blocks?limit=20&before=<height>
GET  /v1/blocks/{height}
GET  /v1/txs?address=0x...&limit=50
GET  /v1/txs/{hash}
GET  /v1/accounts/{address}
GET  /v1/validators
GET  /v1/contracts/{address}/abi
GET  /v1/energy/attestations?meter=...
```

## WebSocket protocol

Connect to `${NEXT_PUBLIC_WS_URL}` (e.g. `ws://localhost:8080/ws`) and subscribe via JSON-RPC-style messages:

```json
{ "id": 1, "method": "subscribe", "params": ["blocks"] }
{ "id": 2, "method": "subscribe", "params": ["txs", "0x...address..."] }
```

The server pushes `{ "channel": "blocks", "data": { ... } }` frames as new data is indexed.

## Deployment

Production deployment scripts (systemd units, nginx config, monitoring) live in [`energychain-ops`](https://github.com/energychain-network/energychain-ops). A reference single-host deployment using `docker-compose` is provided in [`deploy/compose/`](./deploy/compose/).

## Repository layout

```
api/            # Go REST + WebSocket service
indexer/        # Go indexer
verifier/       # Go Solidity source verifier
web/            # Next.js front-end
sdk-js/         # TypeScript SDK around the REST/WS API
deploy/         # docker-compose reference deploy
docs/           # configuration / API / data-model docs
```

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md). All contributors must abide by the [Code of Conduct](./CODE_OF_CONDUCT.md).

## License

Apache-2.0 — see [LICENSE](./LICENSE).
