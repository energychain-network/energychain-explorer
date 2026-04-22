import Link from 'next/link';
import { ArrowRight, Boxes, Cpu, Layers, ShieldCheck, Zap } from 'lucide-react';
import { api } from '@/lib/api';
import { num, decimals, timeAgo, shortHash, gwei } from '@/lib/utils';
import { Card, Stat, SectionTitle, HashChip, AddrChip, Badge, Table } from '@/components/ui';
import { Sparkline } from '@/components/sparkline';
import { LiveFeed } from '@/components/live-feed';
import { TPSChart } from './charts/charts';
import { labelOf } from '@/lib/sigs';

export const revalidate = 2;

export default async function HomePage() {
  const [overview, blocks, cosmosTxs, evmTxs, validators, energy, tps, blocksMin] = await Promise.all([
    safe(api.overview()),
    safe(api.blocks(8)),
    safe(api.cosmosTxs(6)),
    safe(api.evmTxs(6)),
    safe(api.validators()),
    safe(api.energyRecords({ limit: 6 })),
    safe(api.chartTPS('1h')),
    safe(api.chartBlocksPerMin('1h')),
  ]);

  // Sparkline series.
  const tpsSeries = (tps ?? []).map((d: any) => Number(d.tps ?? 0));
  const blocksSeries = (blocksMin ?? []).map((d: any) => Number(d.blocks ?? 0));
  const txsSeries = (blocksMin ?? []).map((d: any) => Number(d.txs ?? 0));

  // Avg signers / block — render as "X / Y".
  const signers = overview?.avg_signers_per_block_100;
  const totalVals = overview?.active_validators ?? 0;
  const signingCoverage =
    signers != null && totalVals > 0 ? `${Number(signers).toFixed(2)} / ${totalVals}` : '—';

  // Gas price wei → gwei (handle the trailing ".000…" PG numerics emit).
  const gasGwei = overview?.current_gas_price_wei
    ? gwei(String(overview.current_gas_price_wei).split('.')[0])
    : null;

  return (
    <div className="space-y-10">
      {/* HERO */}
      <section className="relative overflow-hidden rounded-3xl border border-white/10 bg-glass p-8 md:p-12">
        <div className="absolute inset-0 -z-10 bg-grid-fade" />
        <div className="flex items-center gap-2 text-xs uppercase tracking-[0.2em] text-energy-400">
          <Zap size={14} className="animate-pulseGlow" /> Live network
        </div>
        <h1 className="mt-3 text-3xl font-semibold tracking-tight text-white md:text-5xl">
          {process.env.NEXT_PUBLIC_CHAIN_NAME || 'EnergyChain'} Explorer
        </h1>
        <p className="mt-2 max-w-2xl text-sm text-ink-400 md:text-base">
          Cosmos consensus & EVM execution in one place. Search blocks, transactions,
          validators, energy records, oracles and audit events with sub-second latency.
        </p>

        {/* 10-card stats (2 rows of 5 on desktop) */}
        <div className="mt-8 grid grid-cols-2 gap-3 md:grid-cols-5">
          <Stat
            label="Latest height"
            value={overview ? `#${num(overview.latest_height)}` : '—'}
            hint={
              <SparklineWithCaption
                values={blocksSeries}
                color="#22c55e"
                caption={
                  overview ? `block ${timeAgo(overview.latest_block_time)}` : 'no data'
                }
              />
            }
            accent="energy"
            live
          />
          <Stat
            label="Total transactions"
            value={overview ? num(overview.total_txs ?? (overview.total_cosmos_txs ?? 0) + (overview.total_evm_txs ?? 0)) : '—'}
            hint={
              <SparklineWithCaption
                values={txsSeries}
                color="#a78bfa"
                caption={
                  overview
                    ? `+${num((overview.cosmos_txs_24h ?? 0) + (overview.evm_txs_24h ?? 0))} in 24h`
                    : ''
                }
              />
            }
            accent="plasma"
          />
          <Stat
            label="24h cosmos txs"
            value={overview ? num(overview.cosmos_txs_24h) : '—'}
            hint="SDK msg routes"
          />
          <Stat
            label="24h EVM txs"
            value={overview ? num(overview.evm_txs_24h) : '—'}
            hint={
              <SparklineWithCaption
                values={tpsSeries}
                color="#22d3ee"
                caption={
                  overview?.avg_block_interval_s
                    ? `~${(1 / overview.avg_block_interval_s).toFixed(1)} blk/s`
                    : 'tps'
                }
              />
            }
          />
          <Stat
            label="Active validators"
            value={overview ? num(overview.active_validators) : '—'}
            hint={
              overview?.avg_block_interval_s
                ? `avg ${overview.avg_block_interval_s.toFixed(2)}s/block`
                : 'consensus'
            }
          />

          <Stat
            label="Signing coverage (100)"
            value={signingCoverage}
            hint={
              signers != null && totalVals > 0
                ? Number(signers) === totalVals
                  ? 'all validators signed'
                  : `${(((Number(signers) / totalVals) * 100) || 0).toFixed(1)}% signed`
                : 'no signatures yet'
            }
            accent={
              signers != null && totalVals > 0 && Number(signers) >= totalVals - 0.5
                ? 'energy'
                : 'warn'
            }
          />
          <Stat
            label="Current gas price"
            value={gasGwei != null ? `${gasGwei} gwei` : '—'}
            hint="rolling 5-min avg"
          />
          <Stat
            label="Total contracts"
            value={overview ? num(overview.total_contracts) : '—'}
            hint="EVM contract creations"
          />
          <Stat
            label="Total addresses"
            value={overview ? num(overview.total_addresses) : '—'}
            hint="ever held a balance"
          />
          <Stat
            label="24h energy records"
            value={overview ? num(overview.energy_records_24h) : '—'}
            hint="x/energy module"
            accent={overview && overview.energy_records_24h > 0 ? 'energy' : undefined}
          />
        </div>
      </section>

      {/* QUICK MODULE TILES */}
      <section className="grid gap-4 md:grid-cols-4">
        {[
          { href: '/blocks', icon: Boxes, label: 'Blocks', sub: 'consensus state' },
          { href: '/txs', icon: Layers, label: 'Transactions', sub: 'cosmos + evm' },
          { href: '/validators', icon: ShieldCheck, label: 'Validators', sub: 'staking + uptime' },
          { href: '/energy', icon: Cpu, label: 'Energy module', sub: 'on-chain measurements' },
        ].map((t) => (
          <Link key={t.href} href={t.href} className="glass row-hover p-4 transition">
            <div className="flex items-center gap-3">
              <div className="grid h-9 w-9 place-items-center rounded-lg bg-energy/10 text-energy-400">
                <t.icon size={16} />
              </div>
              <div>
                <div className="text-sm font-medium text-white">{t.label}</div>
                <div className="text-xs text-ink-400">{t.sub}</div>
              </div>
              <ArrowRight size={14} className="ml-auto text-ink-400" />
            </div>
          </Link>
        ))}
      </section>

      <LiveFeed
        initialBlocks={blocks ?? []}
        initialCosmosTxs={cosmosTxs ?? []}
        initialEVMTxs={evmTxs ?? []}
      />

      {tps && tps.length > 0 && (
        <section>
          <SectionTitle title="Transactions per second" hint="last 1 hour" href="/charts" />
          <Card><TPSChart data={tps} /></Card>
        </section>
      )}

      {/* LATEST BLOCKS + TXS */}
      <section className="grid gap-6 lg:grid-cols-2">
        <div>
          <SectionTitle title="Latest blocks" href="/blocks" />
          <Table>
            <tbody>
              {(blocks ?? []).map((b) => (
                <tr key={b.height} className="row-hover border-t border-white/5">
                  <td className="px-4 py-3">
                    <Link
                      href={`/blocks/${b.height}`}
                      className="num font-medium text-energy-400 hover:underline"
                    >
                      #{num(b.height)}
                    </Link>
                  </td>
                  <td className="px-4 py-3">
                    <div className="text-xs text-ink-400">Proposer</div>
                    <div className="text-xs">
                      <AddrChip
                        value={b.proposer_moniker || b.proposer_operator || '—'}
                        href={b.proposer_operator ? `/validators/${b.proposer_operator}` : undefined}
                        short={false}
                      />
                    </div>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <Badge tone="success">{b.num_txs} txs</Badge>
                    <div className="mt-1 text-[11px] text-ink-400">{timeAgo(b.time)}</div>
                  </td>
                </tr>
              ))}
              {!blocks?.length && (
                <tr><td className="px-4 py-6 text-center text-sm text-ink-400">No blocks yet</td></tr>
              )}
            </tbody>
          </Table>
        </div>

        <div>
          <SectionTitle title="Latest transactions" href="/txs" />
          <Table>
            <tbody>
              {(cosmosTxs ?? []).slice(0, 5).map((t) => (
                <tr key={t.hash} className="row-hover border-t border-white/5">
                  <td className="px-4 py-3">
                    <Badge tone={t.code === 0 ? 'success' : 'danger'}>cosmos</Badge>
                  </td>
                  <td className="px-4 py-3">
                    <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                    <div className="mt-0.5 text-[11px] text-ink-400">
                      {shortMsgType(t.msg_types[0]) || '—'}
                    </div>
                  </td>
                  <td className="px-4 py-3 text-right text-[11px] text-ink-400">
                    {timeAgo(t.time)}
                  </td>
                </tr>
              ))}
              {(evmTxs ?? []).slice(0, 5).map((t) => (
                <tr key={t.hash} className="row-hover border-t border-white/5">
                  <td className="px-4 py-3">
                    <Badge tone={t.status === 1 ? 'success' : 'danger'}>evm</Badge>
                  </td>
                  <td className="px-4 py-3">
                    <HashChip value={t.hash} href={`/tx/${t.hash}`} />
                    <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-ink-400">
                      {labelOf(t.method_id, t.method_sig) ? (
                        <Badge tone="default">{labelOf(t.method_id, t.method_sig)}</Badge>
                      ) : t.method_id ? (
                        <span className="num">{t.method_id}</span>
                      ) : (
                        <span>{decimals(t.value || '0')} ECY</span>
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3 text-right text-[11px] text-ink-400">
                    {timeAgo(t.time)}
                  </td>
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      </section>

      {/* ENERGY MODULE TEASER */}
      <section className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <SectionTitle title="Latest energy records" href="/energy" hint="x/energy module" />
          <Table>
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <th className="px-4 py-2">ID</th>
                <th className="px-4 py-2">Category</th>
                <th className="px-4 py-2">Hash</th>
                <th className="px-4 py-2">Submitter</th>
                <th className="px-4 py-2 text-right">Time</th>
              </tr>
            </thead>
            <tbody>
              {(energy ?? []).map((r) => (
                <tr key={r.id} className="row-hover border-t border-white/5">
                  <td className="px-4 py-2.5 num text-energy-400">#{r.id}</td>
                  <td className="px-4 py-2.5"><Badge>{r.category}</Badge></td>
                  <td className="px-4 py-2.5"><HashChip value={r.data_hash} /></td>
                  <td className="px-4 py-2.5">
                    <AddrChip value={r.submitter} href={`/address/${r.submitter}`} />
                  </td>
                  <td className="px-4 py-2.5 text-right text-xs text-ink-400">{timeAgo(r.time)}</td>
                </tr>
              ))}
              {!energy?.length && (
                <tr><td colSpan={5} className="px-4 py-6 text-center text-sm text-ink-400">No records</td></tr>
              )}
            </tbody>
          </Table>
        </div>

        <Card glow>
          <div className="text-xs uppercase tracking-[0.2em] text-energy-400">Top validators</div>
          <ul className="mt-4 space-y-3">
            {(validators ?? []).slice(0, 6).map((v, i) => (
              <li key={v.operator_addr} className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <span className="grid h-6 w-6 place-items-center rounded bg-white/5 text-[11px] text-ink-400">
                    {i + 1}
                  </span>
                  <div>
                    <Link
                      href={`/validators/${v.operator_addr}`}
                      className="text-sm text-white hover:text-energy-400"
                    >
                      {v.moniker || shortHash(v.operator_addr)}
                    </Link>
                    <div className="text-[11px] text-ink-400">
                      {v.uptime_percent != null ? `${v.uptime_percent.toFixed(2)}% uptime` : '—'}
                    </div>
                  </div>
                </div>
                <div className="text-xs num text-ink-200">{decimals(v.voting_power || '0', 6, 2)}</div>
              </li>
            ))}
            {!validators?.length && (
              <li className="text-sm text-ink-400">No validators</li>
            )}
          </ul>
        </Card>
      </section>
    </div>
  );
}

// ---------- helpers ----------------------------------------------------------

async function safe<T>(p: Promise<T>): Promise<T | null> {
  try { return await p; } catch { return null; }
}

// Cosmos msg types are like "/cosmos.bank.v1beta1.MsgSend" — show only the
// last segment so the table cell stays narrow.
function shortMsgType(t?: string) {
  if (!t) return '';
  const parts = t.split('.');
  return parts[parts.length - 1] || t;
}

// Tiny wrapper that pairs a sparkline with a one-line caption beneath it.
function SparklineWithCaption({
  values,
  color,
  caption,
}: {
  values: number[];
  color: string;
  caption: string;
}) {
  return (
    <div>
      <Sparkline values={values} color={color} width={140} height={28} />
      <div className="mt-0.5 text-[10.5px] text-ink-400">{caption}</div>
    </div>
  );
}
