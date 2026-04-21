# @energychain/explorer-sdk

Tiny isomorphic client for the EnergyChain block-explorer REST + WebSocket
surface. No dependencies; works in browsers, Node ≥ 18, Cloudflare Workers,
and Vercel Edge.

```ts
import { ExplorerClient } from '@energychain/explorer-sdk';

const c = new ExplorerClient({
  baseUrl: 'https://explorer.example',
  apiKey: process.env.EXPLORER_API_KEY, // optional, lifts your rate limit
});

const overview = await c.overview();
const blocks = await c.blocks(20);

const sub = c.subscribe(['blocks', 'evm_txs'], (m) => console.log(m));
// sub.close() to disconnect
```

See [`openapi.yaml`](../docs/openapi.yaml) for the full surface.
