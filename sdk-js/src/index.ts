/**
 * @energychain/explorer-sdk
 *
 * Tiny dependency-free client for the EnergyChain explorer REST + WebSocket
 * surface. Works in browsers, Node ≥18 (native fetch), and edge runtimes.
 *
 * Quick start:
 *   const c = new ExplorerClient({ baseUrl: 'https://explorer.example' });
 *   const blocks = await c.blocks(20);
 *   const sub = c.subscribe(['blocks'], (m) => console.log(m));
 *   sub.close();
 */

export interface ExplorerClientOptions {
  /** API base URL — `/api/v1` is appended automatically. */
  baseUrl: string;
  /** Optional API key — sent as `X-Api-Key`, unlocks the higher rate-limit tier. */
  apiKey?: string;
  /** Override the WS URL. Defaults to `<baseUrl>/ws` swapping http(s)→ws(s). */
  wsUrl?: string;
  /** Default fetch options (e.g. `{ next: { revalidate: 5 } }` for Next.js). */
  init?: RequestInit;
}

export interface Envelope<T> {
  data: T;
  meta?: Record<string, unknown>;
}

export type WSMessage<T = unknown> = { channel: string; payload: T };

export class ExplorerClient {
  private opts: ExplorerClientOptions;

  constructor(opts: ExplorerClientOptions) {
    this.opts = opts;
  }

  // ---- REST -------------------------------------------------------------

  async overview() { return this.get<any>('/overview'); }
  async chain()    { return this.get<any>('/chain'); }

  async blocks(limit = 25)            { return this.get<any[]>('/blocks?limit=' + limit); }
  async block(height: number | string) { return this.get<any>('/blocks/' + height); }

  async cosmosTxs(limit = 25) { return this.get<any[]>('/txs/cosmos?limit=' + limit); }
  async evmTxs(limit = 25)    { return this.get<any[]>('/txs/evm?limit=' + limit); }
  async tx(hash: string)      { return this.get<any>('/txs/' + hash); }

  async address(addr: string) { return this.get<any>('/address/' + addr); }
  async addressCosmosTxs(addr: string, cursor?: string) {
    const q = cursor ? '?cursor=' + encodeURIComponent(cursor) : '';
    return this.get<any[]>(`/address/${addr}/cosmos-txs${q}`);
  }
  async addressEVMTxs(addr: string, cursor?: string) {
    const q = cursor ? '?cursor=' + encodeURIComponent(cursor) : '';
    return this.get<any[]>(`/address/${addr}/evm-txs${q}`);
  }
  async addressTokenTransfers(addr: string, cursor?: string) {
    const q = cursor ? '?cursor=' + encodeURIComponent(cursor) : '';
    return this.get<any[]>(`/address/${addr}/token-transfers${q}`);
  }

  async validators()                                     { return this.get<any[]>('/validators'); }
  async validator(operator: string)                      { return this.get<any>('/validators/' + operator); }
  async validatorDelegations(operator: string)           { return this.get<any[]>(`/staking/validator/${operator}/delegations`); }
  async delegations(delegator: string)                   { return this.get<any[]>('/staking/delegations/' + delegator); }

  async proposals()                                      { return this.get<any[]>('/governance/proposals'); }
  async proposal(id: string | number)                    { return this.get<any>('/governance/proposals/' + id); }

  async ibcTransfers()                                   { return this.get<any[]>('/ibc/transfers'); }
  async ibcChannels()                                    { return this.get<any[]>('/ibc/channels'); }

  async tokens(limit = 50)                               { return this.get<any[]>('/tokens?limit=' + limit); }
  async token(contract: string)                          { return this.get<any>('/tokens/' + contract); }
  async tokenHolders(contract: string)                   { return this.get<any[]>(`/tokens/${contract}/holders`); }
  async tokenTransfers(contract: string)                 { return this.get<any[]>(`/tokens/${contract}/transfers`); }

  async search(q: string)                                { return this.get<any>('/search?q=' + encodeURIComponent(q)); }

  async submitVerification(req: Record<string, unknown>) {
    return this.fetch<{ id: number; status: string }>('/verify', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(req),
    });
  }
  async verificationStatus(addr: string)                 { return this.get<any>('/verify/' + addr); }

  // ---- WebSocket --------------------------------------------------------

  /**
   * Open a WebSocket and subscribe to the given channels. Returns an object
   * with `close()` and `unsubscribe(channels)`. Reconnects automatically with
   * exponential backoff (capped at 15 s).
   */
  subscribe<T = unknown>(channels: string[], onMessage: (m: WSMessage<T>) => void) {
    let stop = false;
    let sock: WebSocket | null = null;
    let tries = 0;
    let pingTimer: any;

    const url = this.opts.wsUrl ?? toWS(this.opts.baseUrl) + '/ws';

    const connect = () => {
      if (stop) return;
      sock = new WebSocket(url);
      sock.onopen = () => {
        tries = 0;
        sock?.send(JSON.stringify({ action: 'subscribe', channels }));
        pingTimer = setInterval(() => sock?.send(JSON.stringify({ action: 'ping' })), 25_000);
      };
      sock.onmessage = (ev) => {
        try {
          const m = JSON.parse(typeof ev.data === 'string' ? ev.data : ev.data.toString());
          if (m?.channel === 'pong' || m?.channel === 'system') return;
          onMessage(m);
        } catch { /* drop malformed */ }
      };
      sock.onclose = () => {
        clearInterval(pingTimer);
        if (stop) return;
        const wait = Math.min(15_000, 500 * 2 ** tries++);
        setTimeout(connect, wait);
      };
      sock.onerror = () => sock?.close();
    };
    connect();

    return {
      close: () => { stop = true; clearInterval(pingTimer); sock?.close(); },
      unsubscribe: (ch: string[]) => sock?.send(JSON.stringify({ action: 'unsubscribe', channels: ch })),
    };
  }

  // ---- internals --------------------------------------------------------

  private get<T>(path: string)            { return this.fetch<T>(path); }
  private async fetch<T>(path: string, init?: RequestInit): Promise<T> {
    const url = this.opts.baseUrl.replace(/\/$/, '') + '/api/v1' + path;
    const headers = new Headers(init?.headers ?? this.opts.init?.headers);
    if (this.opts.apiKey) headers.set('X-Api-Key', this.opts.apiKey);
    const res = await fetch(url, { ...this.opts.init, ...init, headers });
    if (!res.ok) throw new Error(`Explorer HTTP ${res.status}: ${await res.text()}`);
    const j = (await res.json()) as Envelope<T>;
    return j.data;
  }
}

function toWS(http: string): string {
  return http.replace(/^http/, 'ws').replace(/\/$/, '');
}
