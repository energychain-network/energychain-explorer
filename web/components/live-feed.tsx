'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { Activity } from 'lucide-react';
import { useWS } from '@/lib/ws';
import { Badge, HashChip, Table } from '@/components/ui';
import { decimals, num, timeAgo } from '@/lib/utils';

type LiveBlock = {
  height: number; hash: string; time: number; num_txs: number; gas_used: number; size: number; proposer: string;
};
type LiveCosmosTx = {
  hash: string; height: number; time: number; code: number; gas_used: number; signers: string[]; msg_types: string[];
};
type LiveEVMTx = {
  hash: string; height: number; time: number; from: string; to?: string; value: string; status: number; gas_used: number;
};

const MAX = 10;

/**
 * LiveFeed renders three rolling lists (blocks, cosmos txs, evm txs) wired to
 * the explorer WS hub. Initial data is hydrated from props (SSR'd parent). New
 * frames are merged at the head and capped to MAX so memory stays bounded.
 */
export function LiveFeed({
  initialBlocks = [],
  initialCosmosTxs = [],
  initialEVMTxs = [],
}: {
  initialBlocks?: any[];
  initialCosmosTxs?: any[];
  initialEVMTxs?: any[];
}) {
  const [blocks, setBlocks] = useState<LiveBlock[]>(() => initialBlocks.map(normaliseBlock));
  const [ctxs, setCtxs] = useState<LiveCosmosTx[]>(() => initialCosmosTxs.map(normaliseCosmosTx));
  const [etxs, setEtxs] = useState<LiveEVMTx[]>(() => initialEVMTxs.map(normaliseEVMTx));
  const [pulse, setPulse] = useState(0);

  const { connected } = useWS(['blocks', 'cosmos_txs', 'evm_txs'], (m) => {
    setPulse((p) => p + 1);
    if (m.channel === 'blocks') {
      const b = m.payload as LiveBlock;
      setBlocks((prev) => mergeUnique([b, ...prev], (x) => x.height).slice(0, MAX));
    } else if (m.channel === 'cosmos_txs') {
      const t = m.payload as LiveCosmosTx;
      setCtxs((prev) => mergeUnique([t, ...prev], (x) => x.hash).slice(0, MAX));
    } else if (m.channel === 'evm_txs') {
      const t = m.payload as LiveEVMTx;
      setEtxs((prev) => mergeUnique([t, ...prev], (x) => x.hash).slice(0, MAX));
    }
  });

  return (
    <section className="grid gap-6 lg:grid-cols-3">
      <Pane title="Live blocks" connected={connected} pulse={pulse}>
        <Table>
          <tbody>
            {blocks.slice(0, 6).map((b) => (
              <tr key={b.height} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Link href={`/blocks/${b.height}`} className="num font-medium text-energy-400 hover:underline">
                    #{num(b.height)}
                  </Link>
                </td>
                <td className="px-4 py-2.5 text-right">
                  <Badge tone="success">{b.num_txs} txs</Badge>
                  <div className="mt-1 text-[11px] text-ink-400">{timeAgoUnix(b.time)}</div>
                </td>
              </tr>
            ))}
            {!blocks.length && (
              <tr>
                <td colSpan={2} className="px-4 py-6 text-center text-sm text-ink-400">
                  Waiting for blocks…
                </td>
              </tr>
            )}
          </tbody>
        </Table>
      </Pane>

      <Pane title="Live cosmos txs" connected={connected} pulse={pulse}>
        <Table>
          <tbody>
            {ctxs.slice(0, 6).map((t) => (
              <tr key={t.hash} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Badge tone={t.code === 0 ? 'success' : 'danger'}>cosmos</Badge>
                </td>
                <td className="px-4 py-2.5">
                  <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                  <div className="mt-0.5 text-[11px] text-ink-400">
                    {(t.msg_types || []).slice(0, 2).join(', ') || '—'}
                  </div>
                </td>
                <td className="px-4 py-2.5 text-right text-[11px] text-ink-400">{timeAgoUnix(t.time)}</td>
              </tr>
            ))}
            {!ctxs.length && (
              <tr>
                <td colSpan={3} className="px-4 py-6 text-center text-sm text-ink-400">
                  Waiting for cosmos txs…
                </td>
              </tr>
            )}
          </tbody>
        </Table>
      </Pane>

      <Pane title="Live EVM txs" connected={connected} pulse={pulse}>
        <Table>
          <tbody>
            {etxs.slice(0, 6).map((t) => (
              <tr key={t.hash} className="row-hover border-t border-white/5">
                <td className="px-4 py-2.5">
                  <Badge tone={t.status === 1 ? 'success' : 'danger'}>evm</Badge>
                </td>
                <td className="px-4 py-2.5">
                  <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                  <div className="mt-0.5 text-[11px] text-ink-400">{decimals(t.value || '0')} ECY</div>
                </td>
                <td className="px-4 py-2.5 text-right text-[11px] text-ink-400">{timeAgoUnix(t.time)}</td>
              </tr>
            ))}
            {!etxs.length && (
              <tr>
                <td colSpan={3} className="px-4 py-6 text-center text-sm text-ink-400">
                  Waiting for EVM txs…
                </td>
              </tr>
            )}
          </tbody>
        </Table>
      </Pane>
    </section>
  );
}

function Pane({ title, children, connected, pulse }: { title: string; children: React.ReactNode; connected: boolean; pulse: number }) {
  // tiny "blip" animation each time a new frame arrives
  const [blip, setBlip] = useState(false);
  useEffect(() => {
    if (!pulse) return;
    setBlip(true);
    const t = setTimeout(() => setBlip(false), 600);
    return () => clearTimeout(t);
  }, [pulse]);
  return (
    <div>
      <div className="mb-2 flex items-center justify-between">
        <div className="flex items-center gap-2 text-sm font-medium text-white">
          <Activity size={14} className={connected ? 'text-energy-400' : 'text-ink-400'} />
          {title}
          {blip && <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-energy-400" />}
        </div>
        <span className={`text-[11px] uppercase tracking-wider ${connected ? 'text-energy-400' : 'text-ink-400'}`}>
          {connected ? 'live' : 'offline'}
        </span>
      </div>
      {children}
    </div>
  );
}

function mergeUnique<T>(arr: T[], key: (x: T) => string | number): T[] {
  const seen = new Set<string | number>();
  const out: T[] = [];
  for (const x of arr) {
    const k = key(x);
    if (seen.has(k)) continue;
    seen.add(k);
    out.push(x);
  }
  return out;
}

function timeAgoUnix(ts: number | string): string {
  if (typeof ts === 'number') return timeAgo(new Date(ts * 1000).toISOString());
  return timeAgo(ts);
}

function normaliseBlock(b: any): LiveBlock {
  return {
    height: Number(b.height),
    hash: b.hash,
    time: typeof b.time === 'string' ? Math.floor(Date.parse(b.time) / 1000) : Number(b.time ?? 0),
    num_txs: b.num_txs ?? 0,
    gas_used: b.gas_used ?? 0,
    size: b.size ?? b.size_bytes ?? 0,
    proposer: b.proposer ?? b.proposer_operator ?? '',
  };
}
function normaliseCosmosTx(t: any): LiveCosmosTx {
  return {
    hash: t.hash, height: Number(t.height),
    time: typeof t.time === 'string' ? Math.floor(Date.parse(t.time) / 1000) : Number(t.time ?? 0),
    code: t.code ?? 0, gas_used: t.gas_used ?? 0,
    signers: t.signers || [], msg_types: t.msg_types || [],
  };
}
function normaliseEVMTx(t: any): LiveEVMTx {
  return {
    hash: t.hash, height: Number(t.height),
    time: typeof t.time === 'string' ? Math.floor(Date.parse(t.time) / 1000) : Number(t.time ?? 0),
    from: t.from || '', to: t.to, value: t.value || '0',
    status: t.status ?? 1, gas_used: t.gas_used ?? 0,
  };
}
