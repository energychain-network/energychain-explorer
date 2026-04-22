'use client';

import { useEffect, useState } from 'react';
import { api, type ChartRange } from '@/lib/api';
import { Card, SectionTitle, EmptyState } from '@/components/ui';
import {
  TPSChart,
  GasPriceChart,
  ValidatorShareChart,
  BlocksPerMinChart,
  GasPerBlockChart,
  ActiveAddressesChart,
} from './charts';

const RANGES: { id: ChartRange; label: string }[] = [
  { id: '1h', label: '1h' },
  { id: '6h', label: '6h' },
  { id: '24h', label: '24h' },
  { id: '7d', label: '7d' },
];

export default function ChartsPage() {
  const [range, setRange] = useState<ChartRange>('6h');
  const [tps, setTps] = useState<any[]>([]);
  const [gas, setGas] = useState<any[]>([]);
  const [share, setShare] = useState<any[]>([]);
  const [blocksMin, setBlocksMin] = useState<any[]>([]);
  const [gasBlk, setGasBlk] = useState<any[]>([]);
  const [active, setActive] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    Promise.all([
      api.chartTPS(range).catch(() => []),
      api.chartGasPrice(range).catch(() => []),
      api.chartValidatorShare().catch(() => []),
      api.chartBlocksPerMin(range).catch(() => []),
      api.chartGasPerBlock(range).catch(() => []),
      api.chartActiveAddresses(range).catch(() => []),
    ]).then(([t, g, s, bm, gb, ac]) => {
      if (!alive) return;
      setTps(t);
      setGas(g);
      setShare(s);
      setBlocksMin(bm);
      setGasBlk(gb);
      setActive(ac);
      setLoading(false);
    });
    const id = setInterval(() => {
      Promise.all([
        api.chartTPS(range).catch(() => []),
        api.chartGasPrice(range).catch(() => []),
        api.chartBlocksPerMin(range).catch(() => []),
        api.chartGasPerBlock(range).catch(() => []),
        api.chartActiveAddresses(range).catch(() => []),
      ]).then(([t, g, bm, gb, ac]) => {
        if (!alive) return;
        setTps(t);
        setGas(g);
        setBlocksMin(bm);
        setGasBlk(gb);
        setActive(ac);
      });
    }, 30_000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [range]);

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-white">Network charts</h1>
            <p className="mt-1 text-sm text-ink-400">
              Live aggregates from the indexer. Hover any line to see exact values.
            </p>
          </div>
          <div className="flex items-center gap-1 rounded-md border border-white/10 bg-black/30 p-1">
            {RANGES.map((r) => (
              <button
                key={r.id}
                onClick={() => setRange(r.id)}
                className={`rounded px-2.5 py-1 text-xs font-medium transition ${
                  range === r.id
                    ? 'bg-white/10 text-white'
                    : 'text-ink-300 hover:bg-white/5 hover:text-white'
                }`}
              >
                {r.label}
              </button>
            ))}
          </div>
        </div>
      </Card>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <div>
          <SectionTitle title="Transactions per second" hint={`last ${range}`} />
          {tps.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No TPS data yet'} />
          ) : (
            <Card>
              <TPSChart data={tps} />
            </Card>
          )}
        </div>

        <div>
          <SectionTitle title="Blocks & txs per bucket" hint={`last ${range}`} />
          {blocksMin.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No data'} />
          ) : (
            <Card>
              <BlocksPerMinChart data={blocksMin} />
            </Card>
          )}
        </div>

        <div>
          <SectionTitle title="EVM gas price" hint="avg / min / max gwei" />
          {gas.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No EVM transactions in window'} />
          ) : (
            <Card>
              <GasPriceChart data={gas} />
            </Card>
          )}
        </div>

        <div>
          <SectionTitle title="Gas used per block" hint="avg / p95 / max" />
          {gasBlk.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No data'} />
          ) : (
            <Card>
              <GasPerBlockChart data={gasBlk} />
            </Card>
          )}
        </div>

        <div>
          <SectionTitle title="Active addresses" hint="distinct senders / bucket" />
          {active.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No activity'} />
          ) : (
            <Card>
              <ActiveAddressesChart data={active} />
            </Card>
          )}
        </div>

        <div>
          <SectionTitle title="Validator voting power share" hint="top 25 active · click slice for details" />
          {share.length === 0 ? (
            <EmptyState title={loading ? 'Loading…' : 'No validators'} />
          ) : (
            <Card>
              <ValidatorShareChart data={share} />
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}
