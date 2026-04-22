'use client';

import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { Activity, Pause, Play, AlertTriangle } from 'lucide-react';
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
  const [paused, setPaused] = useState(false);
  const pausedRef = useRef(false);
  const queue = useRef<{ blocks: LiveBlock[]; ctxs: LiveCosmosTx[]; etxs: LiveEVMTx[] }>({
    blocks: [],
    ctxs: [],
    etxs: [],
  });
  const [queuedCount, setQueuedCount] = useState(0);

  // Track when the last frame arrived so we can show a "stalled" warning when
  // the WS is marked connected but we haven't seen anything in a while. We use
  // a ref + a 1s ticker to avoid re-renders on every WS frame.
  const lastFrameRef = useRef<number>(Date.now());
  const [stalledFor, setStalledFor] = useState(0);
  useEffect(() => {
    const id = setInterval(() => {
      setStalledFor(Math.floor((Date.now() - lastFrameRef.current) / 1000));
    }, 1000);
    return () => clearInterval(id);
  }, []);
  useEffect(() => {
    pausedRef.current = paused;
    if (!paused) {
      const q = queue.current;
      if (q.blocks.length || q.ctxs.length || q.etxs.length) {
        if (q.blocks.length) {
          setBlocks((prev) => mergeUnique([...q.blocks, ...prev], (x) => x.height).slice(0, MAX));
        }
        if (q.ctxs.length) {
          setCtxs((prev) => mergeUnique([...q.ctxs, ...prev], (x) => x.hash).slice(0, MAX));
        }
        if (q.etxs.length) {
          setEtxs((prev) => mergeUnique([...q.etxs, ...prev], (x) => x.hash).slice(0, MAX));
        }
        queue.current = { blocks: [], ctxs: [], etxs: [] };
        setQueuedCount(0);
      }
    }
  }, [paused]);

  const { connected } = useWS(['blocks', 'cosmos_txs', 'evm_txs'], (m) => {
    setPulse((p) => p + 1);
    lastFrameRef.current = Date.now();
    if (pausedRef.current) {
      const q = queue.current;
      if (m.channel === 'blocks') q.blocks.unshift(m.payload as LiveBlock);
      else if (m.channel === 'cosmos_txs') q.ctxs.unshift(m.payload as LiveCosmosTx);
      else if (m.channel === 'evm_txs') q.etxs.unshift(m.payload as LiveEVMTx);
      // Cap each queue at MAX so memory stays bounded while paused.
      if (q.blocks.length > MAX) q.blocks.length = MAX;
      if (q.ctxs.length > MAX) q.ctxs.length = MAX;
      if (q.etxs.length > MAX) q.etxs.length = MAX;
      setQueuedCount(q.blocks.length + q.ctxs.length + q.etxs.length);
      return;
    }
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

  // "Stalled" once we've been connected for a while without traffic. Threshold
  // chosen as ~5× the avg block time to ride out single missed blocks.
  const stalled = connected && !paused && stalledFor >= 8;

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span
            className={`inline-block h-2 w-2 rounded-full ${
              connected
                ? paused
                  ? 'bg-warn animate-pulse'
                  : 'bg-energy-400 animate-pulseGlow'
                : 'bg-danger'
            }`}
          />
          <span className="text-xs uppercase tracking-wider text-ink-300">
            {connected ? (paused ? 'Paused' : 'Live feed') : 'Disconnected'}
          </span>
          {stalled && (
            <span className="flex items-center gap-1 rounded-full border border-warn/30 bg-warn/10 px-2 py-0.5 text-[11px] text-warn">
              <AlertTriangle size={11} /> indexer behind · no frames for {stalledFor}s
            </span>
          )}
          {paused && queuedCount > 0 && (
            <span className="rounded-full border border-warn/30 bg-warn/10 px-2 py-0.5 text-[11px] text-warn">
              {queuedCount} queued
            </span>
          )}
        </div>
        <button
          onClick={() => setPaused((p) => !p)}
          className="flex items-center gap-1.5 rounded-md border border-white/10 bg-white/[0.03] px-2.5 py-1 text-[11px] text-ink-200 hover:bg-white/[0.07]"
          aria-label={paused ? 'Resume live feed' : 'Pause live feed'}
        >
          {paused ? <Play size={12} /> : <Pause size={12} />}
          {paused ? 'Resume' : 'Pause'}
        </button>
      </div>
      <div className="grid gap-6 lg:grid-cols-3">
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
      </div>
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
