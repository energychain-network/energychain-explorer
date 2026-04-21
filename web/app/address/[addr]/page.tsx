import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { num, fullDate, timeAgo, decimals } from '@/lib/utils';
import { Card, AddrChip, Badge, Stat, CopyButton } from '@/components/ui';
import { AddressTabs } from './tabs';

export const revalidate = 5;

export default async function AddressPage({ params }: { params: { addr: string } }) {
  const a = decodeURIComponent(params.addr);
  const o = await api.address(a).catch(() => null);
  if (!o) notFound();

  const isHex = /^0x[a-fA-F0-9]{40}$/.test(o.address);
  const evmAddr = isHex ? o.address : (o.evm_address || null);

  // Pre-fetch first page of each tab so the initial render isn't empty.
  const [cosmosPage, evmPage, ttPage, internalTxs] = await Promise.all([
    api.addressCosmosTxs(o.address, undefined, 25).catch(() => ({ items: [], next_cursor: '' })),
    evmAddr ? api.addressEVMTxs(evmAddr, undefined, 25).catch(() => ({ items: [], next_cursor: '' })) : Promise.resolve({ items: [], next_cursor: '' }),
    evmAddr ? api.addressTokenTransfers(evmAddr, undefined, 25).catch(() => ({ items: [], next_cursor: '' })) : Promise.resolve({ items: [], next_cursor: '' }),
    evmAddr ? api.addressInternalTxs(evmAddr, 50).catch(() => []) : Promise.resolve([]),
  ]);

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="text-xs uppercase tracking-[0.2em] text-energy-400">{o.type}</div>
        <h1 className="mt-2 flex items-center gap-1 break-all text-lg font-semibold text-white">
          <AddrChip value={o.address} short={false} />
          <CopyButton text={o.address} />
        </h1>
        {o.evm_address && o.evm_address !== o.address && (
          <div className="mt-2 flex items-center gap-1 text-sm text-ink-400">
            EVM mirror: <AddrChip value={o.evm_address} short={false} />
            <CopyButton text={o.evm_address} />
          </div>
        )}
        {o.identity_role && (
          <div className="mt-3 flex items-center gap-2">
            <Badge tone="success">identity</Badge>
            <span className="text-sm text-ink-300">{o.identity_role}</span>
            <span className="text-xs text-ink-400">· {o.identity_status}</span>
          </div>
        )}
        {o.first_seen && (
          <div className="mt-3 text-xs text-ink-400">First seen: {fullDate(o.first_seen)} ({timeAgo(o.first_seen)})</div>
        )}
        <div className="mt-4 flex flex-wrap gap-2 text-xs">
          <a
            href={`/api-proxy/address/${o.address}/export.csv?type=all`}
            className="glass-soft px-3 py-1.5 text-ink-300 hover:text-energy-400"
          >Export CSV</a>
        </div>
      </Card>

      <div className="grid gap-4 md:grid-cols-3">
        <Stat label="Cosmos txs"     value={num(o.cosmos_tx_count)} />
        <Stat label="EVM txs"        value={num(o.evm_tx_count)} accent="plasma" />
        <Stat label="Token transfers" value={num(o.token_transfers_count)} />
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <h2 className="text-sm font-medium uppercase tracking-wider text-ink-400">Native balances</h2>
          <div className="mt-3 grid gap-2">
            {(o.balances || []).map((b: any) => (
              <div key={b.denom} className="flex items-center justify-between glass-soft px-4 py-2">
                <span className="text-sm text-ink-300">{b.denom}</span>
                <span className="num text-ink-100">{b.denom === 'uecy' ? `${decimals(b.amount, 6, 6)} ECY` : b.amount}</span>
              </div>
            ))}
            {!o.balances?.length && (
              <div className="text-sm text-ink-400">No balances cached yet.</div>
            )}
          </div>
        </Card>

        <Card>
          <h2 className="text-sm font-medium uppercase tracking-wider text-ink-400">Token holdings</h2>
          <div className="mt-3 grid gap-2">
            {((o as any).token_holdings || []).map((t: any, i: number) => (
              <div key={i} className="flex items-center justify-between glass-soft px-4 py-2">
                <div className="flex items-center gap-2">
                  <Badge tone="default">{t.type}</Badge>
                  <a className="text-sm text-energy-400 hover:underline" href={`/tokens/${t.contract}`}>
                    {t.symbol || t.name || t.contract.slice(0, 10)}
                  </a>
                  {t.token_id && <span className="text-xs text-ink-400">#{t.token_id}</span>}
                </div>
                <span className="num text-ink-100">{t.balance}</span>
              </div>
            ))}
            {!(o as any).token_holdings?.length && (
              <div className="text-sm text-ink-400">No token holdings.</div>
            )}
          </div>
        </Card>
      </div>

      <AddressTabs
        bech={o.address}
        evm={evmAddr}
        initial={{
          cosmos: cosmosPage,
          evm: evmPage,
          transfers: ttPage,
          internal: internalTxs,
        }}
      />
    </div>
  );
}
