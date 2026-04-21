'use client';

import { useState, useEffect } from 'react';
import Link from 'next/link';
import { Card, AddrChip, HashChip, Badge, EmptyState, SectionTitle } from '@/components/ui';
import { num, fullDate, timeAgo, decimals, txFeeECY } from '@/lib/utils';

type Page<T = any> = { items: T[]; next_cursor?: string };

export function AddressTabs({
  bech,
  evm,
  initial,
}: {
  bech: string;
  evm?: string | null;
  initial: {
    cosmos: Page;
    evm: Page;
    transfers: Page;
    internal: any[];
  };
}) {
  const tabs = [
    { id: 'cosmos', label: `Cosmos (${initial.cosmos.items.length}+)` },
    ...(evm ? [
      { id: 'evm', label: `EVM (${initial.evm.items.length}+)` },
      { id: 'transfers', label: `Token transfers (${initial.transfers.items.length}+)` },
      { id: 'internal', label: `Internal txs (${initial.internal.length})` },
    ] : []),
  ];
  const [active, setActive] = useState<string>(tabs[0]?.id || 'cosmos');

  return (
    <div>
      <div className="mb-3 flex flex-wrap gap-2">
        {tabs.map((t) => (
          <button
            key={t.id}
            onClick={() => setActive(t.id)}
            className={
              'rounded-full px-3 py-1.5 text-xs transition ' +
              (active === t.id
                ? 'bg-energy-400/15 text-energy-400 ring-1 ring-energy-400/40'
                : 'glass-soft text-ink-300 hover:text-energy-400')
            }
          >
            {t.label}
          </button>
        ))}
      </div>
      {active === 'cosmos' && <CosmosList bech={bech} initial={initial.cosmos} />}
      {active === 'evm' && evm && <EVMList addr={evm} initial={initial.evm} />}
      {active === 'transfers' && evm && <TransferList addr={evm} initial={initial.transfers} />}
      {active === 'internal' && <InternalList items={initial.internal} />}
    </div>
  );
}

function CosmosList({ bech, initial }: { bech: string; initial: Page }) {
  const [items, setItems] = useState(initial.items);
  const [cursor, setCursor] = useState(initial.next_cursor || '');
  const [loading, setLoading] = useState(false);
  const more = async () => {
    if (!cursor || loading) return;
    setLoading(true);
    try {
      const r = await fetch(`/api-proxy/address/${encodeURIComponent(bech)}/cosmos-txs?cursor=${cursor}&limit=25`).then((x) => x.json());
      const next = r.data || r;
      setItems([...items, ...(next.items || [])]);
      setCursor(next.next_cursor || '');
    } finally { setLoading(false); }
  };

  if (items.length === 0) return <EmptyState title="No cosmos transactions" />;
  return (
    <Card className="p-0">
      <table className="w-full text-sm">
        <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
          <tr className="border-b border-white/5">
            <th className="px-4 py-3">Hash</th>
            <th className="px-4 py-3">Block</th>
            <th className="px-4 py-3">Type</th>
            <th className="px-4 py-3 text-right">Status</th>
            <th className="px-4 py-3 text-right">Time</th>
          </tr>
        </thead>
        <tbody>
          {items.map((t: any) => (
            <tr key={t.hash} className="border-b border-white/5 last:border-0">
              <td className="px-4 py-3"><HashChip value={t.hash} href={`/tx/${t.hash}`} /></td>
              <td className="px-4 py-3"><Link className="num text-energy-400 hover:underline" href={`/blocks/${t.height}`}>#{num(t.height)}</Link></td>
              <td className="px-4 py-3 text-xs text-ink-300">{(t.msg_types || [])[0]?.split('.').pop() || '—'}</td>
              <td className="px-4 py-3 text-right">{t.code === 0 ? <Badge tone="success">ok</Badge> : <Badge tone="danger">err</Badge>}</td>
              <td className="px-4 py-3 text-right text-xs text-ink-400" title={fullDate(t.time)}>{timeAgo(t.time)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {cursor && (
        <div className="border-t border-white/5 p-3 text-center">
          <button onClick={more} disabled={loading} className="text-xs text-energy-400 hover:underline disabled:opacity-50">
            {loading ? 'loading…' : 'Load more →'}
          </button>
        </div>
      )}
    </Card>
  );
}

function EVMList({ addr, initial }: { addr: string; initial: Page }) {
  const [items, setItems] = useState(initial.items);
  const [cursor, setCursor] = useState(initial.next_cursor || '');
  const [loading, setLoading] = useState(false);
  const more = async () => {
    if (!cursor || loading) return;
    setLoading(true);
    try {
      const r = await fetch(`/api-proxy/address/${addr}/evm-txs?cursor=${cursor}&limit=25`).then((x) => x.json());
      const next = r.data || r;
      setItems([...items, ...(next.items || [])]);
      setCursor(next.next_cursor || '');
    } finally { setLoading(false); }
  };

  if (items.length === 0) return <EmptyState title="No EVM transactions" />;
  return (
    <Card className="p-0">
      <table className="w-full text-sm">
        <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
          <tr className="border-b border-white/5">
            <th className="px-4 py-3">Hash</th>
            <th className="px-4 py-3">Block</th>
            <th className="px-4 py-3">From → To</th>
            <th className="px-4 py-3 text-right">Value</th>
            <th className="px-4 py-3 text-right">Time</th>
          </tr>
        </thead>
        <tbody>
          {items.map((t: any) => (
            <tr key={t.hash} className="border-b border-white/5 last:border-0">
              <td className="px-4 py-3"><HashChip value={t.hash} href={`/tx/${t.hash}`} /></td>
              <td className="px-4 py-3"><Link className="num text-energy-400 hover:underline" href={`/blocks/${t.height}`}>#{num(t.height)}</Link></td>
              <td className="px-4 py-3 text-xs">
                <AddrChip value={t.from} href={`/address/${t.from}`} />
                <span className="mx-1 text-ink-500">→</span>
                {t.to ? <AddrChip value={t.to} href={`/address/${t.to}`} /> : <span className="text-ink-400">create</span>}
              </td>
              <td className="px-4 py-3 text-right num text-ink-200">{decimals(t.value, 18, 4)} ECY</td>
              <td className="px-4 py-3 text-right text-xs text-ink-400" title={fullDate(t.time)}>{timeAgo(t.time)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {cursor && (
        <div className="border-t border-white/5 p-3 text-center">
          <button onClick={more} disabled={loading} className="text-xs text-energy-400 hover:underline disabled:opacity-50">
            {loading ? 'loading…' : 'Load more →'}
          </button>
        </div>
      )}
    </Card>
  );
}

function TransferList({ addr, initial }: { addr: string; initial: Page }) {
  const [items, setItems] = useState(initial.items);
  const [cursor, setCursor] = useState(initial.next_cursor || '');
  const [loading, setLoading] = useState(false);
  const more = async () => {
    if (!cursor || loading) return;
    setLoading(true);
    try {
      const r = await fetch(`/api-proxy/address/${addr}/token-transfers?cursor=${cursor}&limit=25`).then((x) => x.json());
      const next = r.data || r;
      setItems([...items, ...(next.items || [])]);
      setCursor(next.next_cursor || '');
    } finally { setLoading(false); }
  };

  if (items.length === 0) return <EmptyState title="No token transfers" />;
  return (
    <Card className="p-0">
      <table className="w-full text-sm">
        <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
          <tr className="border-b border-white/5">
            <th className="px-4 py-3">Tx</th>
            <th className="px-4 py-3">Token</th>
            <th className="px-4 py-3">From → To</th>
            <th className="px-4 py-3 text-right">Amount</th>
          </tr>
        </thead>
        <tbody>
          {items.map((t: any, i: number) => (
            <tr key={i} className="border-b border-white/5 last:border-0">
              <td className="px-4 py-3"><HashChip value={t.tx_hash} href={`/tx/${t.tx_hash}`} /></td>
              <td className="px-4 py-3 text-xs"><AddrChip value={t.contract} href={`/tokens/${t.contract}`} /></td>
              <td className="px-4 py-3 text-xs">
                <AddrChip value={t.from} href={`/address/${t.from}`} />
                <span className="mx-1 text-ink-500">→</span>
                <AddrChip value={t.to} href={`/address/${t.to}`} />
              </td>
              <td className="px-4 py-3 text-right num text-ink-200">{t.token_id ? `#${t.token_id}` : t.amount}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {cursor && (
        <div className="border-t border-white/5 p-3 text-center">
          <button onClick={more} disabled={loading} className="text-xs text-energy-400 hover:underline disabled:opacity-50">
            {loading ? 'loading…' : 'Load more →'}
          </button>
        </div>
      )}
    </Card>
  );
}

function InternalList({ items }: { items: any[] }) {
  if (items.length === 0) return <EmptyState title="No internal transactions" description="Internal call traces appear when this address is touched by a contract call." />;
  return (
    <Card className="p-0">
      <table className="w-full text-sm">
        <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
          <tr className="border-b border-white/5">
            <th className="px-4 py-3">Tx</th>
            <th className="px-4 py-3">Type</th>
            <th className="px-4 py-3">From → To</th>
            <th className="px-4 py-3 text-right">Value</th>
            <th className="px-4 py-3 text-right">Block</th>
          </tr>
        </thead>
        <tbody>
          {items.map((t: any, i: number) => (
            <tr key={i} className="border-b border-white/5 last:border-0">
              <td className="px-4 py-3"><HashChip value={t.tx_hash} href={`/tx/${t.tx_hash}`} /></td>
              <td className="px-4 py-3 text-xs text-ink-300">{t.type}</td>
              <td className="px-4 py-3 text-xs">
                <AddrChip value={t.from} href={`/address/${t.from}`} />
                <span className="mx-1 text-ink-500">→</span>
                {t.to ? <AddrChip value={t.to} href={`/address/${t.to}`} /> : <span className="text-ink-400">—</span>}
              </td>
              <td className="px-4 py-3 text-right num text-ink-200">{decimals(t.value, 18, 4)}</td>
              <td className="px-4 py-3 text-right num text-ink-400">#{num(t.height)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  );
}
