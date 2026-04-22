/**
 * API client. On the server side we hit the API directly via NEXT_PUBLIC_API_URL.
 * The browser uses /api-proxy/* (rewritten in next.config.mjs) so we never expose
 * the API origin to CORS oddities.
 */

export const API_BASE_BROWSER = '/api-proxy';
export const API_BASE_SERVER = (process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080') + '/api/v1';

function base(): string {
  return typeof window === 'undefined' ? API_BASE_SERVER : API_BASE_BROWSER;
}

async function request<T>(path: string, init?: RequestInit & { revalidate?: number }): Promise<T> {
  const url = `${base()}${path}`;
  const res = await fetch(url, {
    next: { revalidate: init?.revalidate ?? 5 },
    cache: init?.revalidate === 0 ? 'no-store' : undefined,
    headers: { Accept: 'application/json' },
    ...init,
  });
  if (!res.ok) {
    throw new Error(`API ${res.status}: ${await res.text()}`);
  }
  const json = await res.json();
  // The server uses `{ data, meta }` envelopes; an explicit `data: null`
  // means "no rows" — return null rather than leaking the envelope.
  if (json && Object.prototype.hasOwnProperty.call(json, 'data')) {
    return json.data as T;
  }
  return json as T;
}

export type Overview = {
  latest_height: number;
  latest_block_time: string;
  blocks_24h: number;
  cosmos_txs_24h: number;
  evm_txs_24h: number;
  token_transfers_24h: number;
  energy_records_24h: number;
  active_validators: number;
  total_voting_power: string;
  avg_block_interval_s?: number | null;
  // ux v2
  total_cosmos_txs?: number;
  total_evm_txs?: number;
  total_txs?: number;
  total_contracts?: number;
  total_addresses?: number;
  current_gas_price_wei?: string | null;
  avg_signers_per_block_100?: number | null;
};

export type Block = {
  height: number;
  hash: string;
  time: string;
  num_txs: number;
  gas_used: number;
  size_bytes: number;
  proposer_operator?: string;
  proposer_moniker?: string;
};

export type CosmosTx = {
  hash: string; height: number; time: string; code: number;
  gas_used: number; gas_wanted: number;
  fee_amount: string; fee_denom?: string;
  signers: string[]; msg_types: string[];
};

export type EVMTx = {
  hash: string; height: number; time: string;
  from: string; to?: string; value: string;
  status: number; gas_used: number;
  method_id?: string;
  method_sig?: string;
  contract_addr?: string;
};

export type ChartRange = '1h' | '6h' | '24h' | '7d';

export type Validator = {
  operator_addr: string; cons_addr: string; moniker: string;
  identity?: string; website?: string; details?: string;
  status: string; jailed: boolean;
  voting_power: string; commission_rate: number;
  uptime_percent?: number;
};

export type EnergyRecord = {
  id: number; category: string; data_hash: string;
  submitter: string; batch_id?: number;
  height: number; time: string;
};

export type AddressOverview = {
  address: string; evm_address?: string; type: string;
  balances: { denom: string; amount: string }[];
  cosmos_tx_count: number; evm_tx_count: number; token_transfers_count: number;
  identity_role?: string; identity_status?: string;
  first_seen?: string;
};

// listReq guarantees an array even when the server returns `data: null`, so
// callers can safely `.map`/`.reduce` without per-page null-guards.
async function listReq<T>(path: string, init?: RequestInit & { revalidate?: number }): Promise<T[]> {
  const v = await request<T[] | null>(path, init);
  return Array.isArray(v) ? v : [];
}

export const api = {
  overview: () => request<Overview>('/overview', { revalidate: 2 }),
  chain:    () => request<{chain_id:string;bech32_prefix:string;native_denom:string;native_decimal:number;evm_chain_id:number}>('/chain', { revalidate: 60 }),
  blocks:   (limit = 25) => listReq<Block>(`/blocks?limit=${limit}`, { revalidate: 2 }),
  block:    (h: number)  => request<Block & {parent_hash:string;app_hash:string}>(`/blocks/${h}`, { revalidate: 60 }),
  cosmosTxs:(limit = 25) => listReq<CosmosTx>(`/txs/cosmos?limit=${limit}`, { revalidate: 2 }),
  evmTxs:   (limit = 25) => listReq<EVMTx>(`/txs/evm?limit=${limit}`, { revalidate: 2 }),
  txByHash: (h: string)  => request<{kind:'cosmos'|'evm'; tx: any}>(`/txs/${h}`, { revalidate: 30 }),
  address:  (a: string)  => request<AddressOverview>(`/address/${a}`, { revalidate: 5 }),
  validators: () => listReq<Validator>('/validators', { revalidate: 10 }),
  energyRecords: (params: {category?:string;submitter?:string;limit?:number} = {}) => {
    const q = new URLSearchParams();
    if (params.category) q.set('category', params.category);
    if (params.submitter) q.set('submitter', params.submitter);
    if (params.limit) q.set('limit', String(params.limit));
    return listReq<EnergyRecord>(`/energy/records?${q}`, { revalidate: 5 });
  },
  energyBatches: (limit = 50) => listReq<any>(`/energy/batches?limit=${limit}`, { revalidate: 5 }),
  oracleFeeds: () => listReq<any>('/oracle/feeds', { revalidate: 5 }),
  identity: (role?: string) => listReq<any>(`/identity${role ? `?role=${role}` : ''}`, { revalidate: 10 }),
  audit:    () => listReq<any>('/audit', { revalidate: 10 }),
  search:   (q: string) => request<any>(`/search?q=${encodeURIComponent(q)}`, { revalidate: 0 }),

  validatorDetail: (op: string) => request<any>(`/validators/${op}`, { revalidate: 10 }),
  validatorMissed: (op: string, limit = 50) => listReq<any>(`/validators/${op}/missed?limit=${limit}`, { revalidate: 10 }),
  validatorProposed: (op: string, limit = 25) => listReq<any>(`/validators/${op}/proposed?limit=${limit}`, { revalidate: 10 }),
  validatorUptime:   (op: string) => listReq<any>(`/validators/${op}/uptime`, { revalidate: 30 }),
  proposals:       () => listReq<any>('/governance/proposals', { revalidate: 15 }),
  proposalDetail:  (id: string) => request<any>(`/governance/proposals/${id}`, { revalidate: 15 }),
  proposalParams:  () => request<any>('/governance/params', { revalidate: 300 }),
  delegations:     (deleg: string) => listReq<any>(`/staking/delegations/${deleg}`, { revalidate: 30 }),
  validatorDelegations: (op: string) => listReq<any>(`/staking/validator/${op}/delegations`, { revalidate: 30 }),
  ibcTransfers:    () => listReq<any>('/ibc/transfers', { revalidate: 15 }),
  ibcChannels:     () => listReq<any>('/ibc/channels', { revalidate: 60 }),
  tokens:          (limit = 50) => listReq<any>(`/tokens?limit=${limit}`, { revalidate: 30 }),
  tokenDetail:     (c: string) => request<any>(`/tokens/${c}`, { revalidate: 30 }),
  tokenHolders:    (c: string, limit = 100) => listReq<any>(`/tokens/${c}/holders?limit=${limit}`, { revalidate: 30 }),
  tokenTransfers:  (c: string, limit = 100) => listReq<any>(`/tokens/${c}/transfers?limit=${limit}`, { revalidate: 5 }),
  tokenStats:      (c: string) => request<any>(`/tokens/${c}/stats`, { revalidate: 30 }),
  tokenNFTs:       (c: string, limit = 50) => listReq<any>(`/tokens/${c}/nfts?limit=${limit}`, { revalidate: 30 }),
  verify:          (body: any) => request<any>('/verify', { method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, revalidate: 0 }),
  verifiedContracts: (q?: string, limit = 50) => listReq<any>(`/contracts/verified?${q?`q=${encodeURIComponent(q)}&`:''}limit=${limit}`, { revalidate: 30 }),
  contractSource:    (a: string) => request<any>(`/contracts/${a}/source`, { revalidate: 60 }),

  blockTxs:     (h: number) => request<{cosmos:any[];evm:any[]}>(`/blocks/${h}/txs`, { revalidate: 5 }),
  blockSigners: (h: number) => listReq<any>(`/blocks/${h}/signers`, { revalidate: 30 }),
  blockEvents:  (h: number) => listReq<any>(`/blocks/${h}/events`, { revalidate: 30 }),

  addressInternalTxs: (a: string, limit = 50) => listReq<any>(`/address/${a}/internal-txs?limit=${limit}`, { revalidate: 5 }),
  addressCosmosTxs:   (a: string, cursor?: string, limit = 25) => request<any>(`/address/${a}/cosmos-txs?${cursor?`cursor=${cursor}&`:''}limit=${limit}`, { revalidate: 5 }),
  addressEVMTxs:      (a: string, cursor?: string, limit = 25) => request<any>(`/address/${a}/evm-txs?${cursor?`cursor=${cursor}&`:''}limit=${limit}`, { revalidate: 5 }),
  addressTokenTransfers: (a: string, cursor?: string, limit = 25) => request<any>(`/address/${a}/token-transfers?${cursor?`cursor=${cursor}&`:''}limit=${limit}`, { revalidate: 5 }),

  chartTPS:             (range: ChartRange = '6h') => listReq<any>(`/charts/tps?range=${range}`, { revalidate: 30 }),
  chartGasPrice:        (range: ChartRange = '6h') => listReq<any>(`/charts/gas-price?range=${range}`, { revalidate: 30 }),
  chartValidatorShare:  () => listReq<any>('/charts/validator-share', { revalidate: 60 }),
  chartBlocksPerMin:    (range: ChartRange = '6h') => listReq<any>(`/charts/blocks-per-min?range=${range}`, { revalidate: 30 }),
  chartGasPerBlock:     (range: ChartRange = '6h') => listReq<any>(`/charts/gas-per-block?range=${range}`, { revalidate: 30 }),
  chartActiveAddresses: (range: ChartRange = '6h') => listReq<any>(`/charts/active-addresses?range=${range}`, { revalidate: 30 }),

  searchFuzzy: (q: string) => listReq<any>(`/search/fuzzy?q=${encodeURIComponent(q)}`, { revalidate: 0 }),
};
