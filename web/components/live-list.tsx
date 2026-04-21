'use client';

import Link from 'next/link';
import { useState, useEffect } from 'react';
import { useWS } from '@/lib/ws';
import { Badge, HashChip, Table, AddrChip } from '@/components/ui';
import { num, timeAgo, decimals } from '@/lib/utils';

/**
 * LiveBlocksList renders the /blocks list and prepends WS frames at the head.
 * `initial` is rendered SSR; we then attach to `blocks` channel and merge new
 * blocks live, capped at MAX. When the user scrolls past the head we keep their
 * scroll position by inserting at the *front* of the array, not by re-keying.
 */
const MAX = 100;

export function LiveBlocksList({ initial }: { initial: any[] }) {
  const [items, setItems] = useState<any[]>(initial);
  const { connected } = useWS(['blocks'], (m) => {
    if (m.channel !== 'blocks') return;
    const b = normaliseBlock(m.payload);
    setItems((prev) => mergeBy([b, ...prev], (x) => x.height).slice(0, MAX));
  });
  return (
    <div>
      <div className="mb-2 flex items-center justify-end gap-2 text-[11px] uppercase tracking-wider">
        <span className={connected ? 'text-energy-400' : 'text-ink-400'}>
          {connected ? '● live' : '○ offline'}
        </span>
      </div>
      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            <th className="px-4 py-2">Height</th>
            <th className="px-4 py-2">Hash</th>
            <th className="px-4 py-2">Proposer</th>
            <th className="px-4 py-2 text-right">Txs</th>
            <th className="px-4 py-2 text-right">Gas</th>
            <th className="px-4 py-2 text-right">Size</th>
            <th className="px-4 py-2 text-right">Time</th>
          </tr>
        </thead>
        <tbody>
          {items.map((b) => (
            <tr key={b.height} className="row-hover border-t border-white/5">
              <td className="px-4 py-3">
                <Link href={`/blocks/${b.height}`} className="num font-medium text-energy-400 hover:underline">
                  #{num(b.height)}
                </Link>
              </td>
              <td className="px-4 py-3"><HashChip value={b.hash} /></td>
              <td className="px-4 py-3 text-sm">
                {b.proposer_operator ? (
                  <Link href={`/validators/${b.proposer_operator}`} className="text-ink-200 hover:text-energy-400">
                    {b.proposer_moniker || shortAddr(b.proposer_operator)}
                  </Link>
                ) : b.proposer_moniker ? (
                  <span className="text-ink-200">{b.proposer_moniker}</span>
                ) : (
                  // Fall back to the (non-clickable) cons hex while the WS
                  // payload is being enriched; never link it because it 404s
                  // on the validator page.
                  <span className="mono text-xs text-ink-400" title={b.proposer || ''}>
                    {b.proposer ? shortAddr(b.proposer) : '—'}
                  </span>
                )}
              </td>
              <td className="px-4 py-3 text-right">
                <Badge tone={b.num_txs ? 'success' : 'default'}>{num(b.num_txs)}</Badge>
              </td>
              <td className="px-4 py-3 text-right num text-ink-200">{num(b.gas_used)}</td>
              <td className="px-4 py-3 text-right num text-ink-300">{num(b.size_bytes ?? b.size)} B</td>
              <td className="px-4 py-3 text-right text-xs text-ink-400">{timeAgo(b.time)}</td>
            </tr>
          ))}
          {!items.length && (
            <tr><td colSpan={7} className="px-4 py-8 text-center text-sm text-ink-400">No blocks indexed yet</td></tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}

export function LiveTxsList({
  cosmosInitial,
  evmInitial,
}: {
  cosmosInitial: any[];
  evmInitial: any[];
}) {
  const [cosmos, setCosmos] = useState<any[]>(cosmosInitial);
  const [evm, setEvm] = useState<any[]>(evmInitial);
  const { connected } = useWS(['cosmos_txs', 'evm_txs'], (m) => {
    if (m.channel === 'cosmos_txs') {
      setCosmos((prev) => mergeBy([m.payload, ...prev], (x) => x.hash).slice(0, MAX));
    } else if (m.channel === 'evm_txs') {
      setEvm((prev) => mergeBy([m.payload, ...prev], (x) => x.hash).slice(0, MAX));
    }
  });
  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <Pane title="Cosmos transactions" connected={connected}>
        <Table>
          <tbody>
            {cosmos.map((t) => (
              <tr key={t.hash} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Badge tone={t.code === 0 ? 'success' : 'danger'}>cosmos</Badge>
                </td>
                <td className="px-4 py-2.5">
                  <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                  <div className="mt-0.5 text-[11px] text-ink-400">
                    {(t.msg_types || [])[0]?.split('.').pop() || '—'}
                  </div>
                </td>
                <td className="px-4 py-2.5 text-right text-[11px] text-ink-400">{timeAgoUnix(t.time)}</td>
              </tr>
            ))}
            {!cosmos.length && <Empty cols={3} text="No cosmos txs yet" />}
          </tbody>
        </Table>
      </Pane>
      <Pane title="EVM transactions" connected={connected}>
        <Table>
          <tbody>
            {evm.map((t) => (
              <tr key={t.hash} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Badge tone={t.status === 1 ? 'success' : 'danger'}>evm</Badge>
                </td>
                <td className="px-4 py-2.5">
                  <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                  <div className="mt-0.5 text-[11px] text-ink-400">
                    <AddrChip value={t.from} href={`/address/${t.from}`} />
                    <span className="mx-1 text-ink-500">→</span>
                    {t.to ? <AddrChip value={t.to} href={`/address/${t.to}`} /> : <span className="text-ink-400">create</span>}
                  </div>
                </td>
                <td className="px-4 py-2.5 text-right text-[11px] text-ink-400">{timeAgoUnix(t.time)}</td>
              </tr>
            ))}
            {!evm.length && <Empty cols={3} text="No EVM txs yet" />}
          </tbody>
        </Table>
      </Pane>
    </div>
  );
}

function Pane({ title, connected, children }: { title: string; connected: boolean; children: React.ReactNode }) {
  return (
    <div>
      <div className="mb-2 flex items-center justify-between">
        <div className="text-sm font-medium text-white">{title}</div>
        <span className={`text-[11px] uppercase tracking-wider ${connected ? 'text-energy-400' : 'text-ink-400'}`}>
          {connected ? '● live' : '○ offline'}
        </span>
      </div>
      {children}
    </div>
  );
}

function Empty({ cols, text }: { cols: number; text: string }) {
  return <tr><td colSpan={cols} className="px-4 py-8 text-center text-sm text-ink-400">{text}</td></tr>;
}

function mergeBy<T>(arr: T[], k: (x: T) => string | number): T[] {
  const seen = new Set<string | number>();
  const out: T[] = [];
  for (const x of arr) {
    const key = k(x);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(x);
  }
  return out;
}

function shortAddr(s: string): string {
  if (!s) return '';
  if (s.length <= 14) return s;
  return `${s.slice(0, 8)}…${s.slice(-6)}`;
}

function timeAgoUnix(ts: number | string): string {
  if (typeof ts === 'number') return timeAgo(new Date(ts * 1000).toISOString());
  return timeAgo(ts);
}

function normaliseBlock(b: any) {
  return {
    height: Number(b.height),
    hash: b.hash,
    time: typeof b.time === 'number' ? new Date(b.time * 1000).toISOString() : b.time,
    num_txs: b.num_txs ?? 0,
    gas_used: b.gas_used ?? 0,
    size_bytes: b.size_bytes ?? b.size ?? 0,
    proposer_operator: b.proposer_operator || b.proposer || '',
    proposer_moniker: b.proposer_moniker || '',
  };
}
