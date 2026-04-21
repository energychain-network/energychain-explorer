import Link from 'next/link';
import { ArrowLeft, ArrowRight } from 'lucide-react';
import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { num, timeAgo, fullDate, shortHash, shortAddr } from '@/lib/utils';
import { Card, HashChip, Badge, AddrChip, CopyButton, SectionTitle, EmptyState } from '@/components/ui';

export const revalidate = 30;

export default async function BlockDetail({ params }: { params: { height: string } }) {
  const h = Number(params.height);
  if (!Number.isFinite(h) || h <= 0) notFound();
  const [block, txs, signers, events] = await Promise.all([
    api.block(h).catch(() => null),
    api.blockTxs(h).catch(() => ({ cosmos: [], evm: [] })),
    api.blockSigners(h).catch(() => []),
    api.blockEvents(h).catch(() => []),
  ]);
  if (!block) notFound();

  const totalTxs = (txs.cosmos?.length ?? 0) + (txs.evm?.length ?? 0);
  const signed = signers.filter((s: any) => s.signed).length;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h1 className="text-2xl font-semibold tracking-tight text-white">
          Block <span className="num text-energy-400">#{num(block.height)}</span>
        </h1>
        <div className="flex gap-1">
          <Link href={`/blocks/${h - 1}`} className="glass-soft px-3 py-1.5 text-sm text-ink-300 hover:text-energy-400">
            <ArrowLeft size={12} className="mr-1 inline" /> Prev
          </Link>
          <Link href={`/blocks/${h + 1}`} className="glass-soft px-3 py-1.5 text-sm text-ink-300 hover:text-energy-400">
            Next <ArrowRight size={12} className="ml-1 inline" />
          </Link>
        </div>
      </div>

      <Card>
        <dl className="grid gap-x-8 gap-y-4 md:grid-cols-2">
          <Field label="Hash">
            <div className="flex items-center">
              <HashChip value={block.hash} short={false} />
              <CopyButton text={block.hash} />
            </div>
          </Field>
          <Field label="Parent">
            <HashChip value={block.parent_hash} short={false} href={`/blocks/${h - 1}`} />
          </Field>
          <Field label="App hash">
            <HashChip value={block.app_hash} short={false} />
          </Field>
          <Field label="Proposer">
            {block.proposer_operator ? (
              <Link href={`/validators/${block.proposer_operator}`} className="text-energy-400 hover:underline">
                {block.proposer_moniker || shortAddr(block.proposer_operator)}
              </Link>
            ) : (
              <span className="text-ink-400">—</span>
            )}
          </Field>
          <Field label="Time">
            <span className="text-ink-200">{fullDate(block.time)}</span>
            <span className="ml-2 text-xs text-ink-400">({timeAgo(block.time)})</span>
          </Field>
          <Field label="Transactions"><Badge tone={totalTxs ? 'success' : 'default'}>{totalTxs}</Badge></Field>
          <Field label="Gas used"><span className="num">{num(block.gas_used)}</span></Field>
          <Field label="Size"><span className="num">{num(block.size_bytes)} bytes</span></Field>
          <Field label="Signatures">
            <span className="num text-energy-400">{signed}</span>
            <span className="text-ink-400"> / {signers.length}</span>
          </Field>
        </dl>
      </Card>

      {/* Cosmos txs */}
      <div>
        <SectionTitle title={`Cosmos transactions (${txs.cosmos?.length ?? 0})`} />
        {(txs.cosmos?.length ?? 0) === 0 ? (
          <EmptyState title="No cosmos transactions in this block" />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Hash</th>
                  <th className="px-4 py-3">Type</th>
                  <th className="px-4 py-3">Signer</th>
                  <th className="px-4 py-3 text-right">Gas</th>
                  <th className="px-4 py-3 text-right">Status</th>
                </tr>
              </thead>
              <tbody>
                {txs.cosmos.map((t: any) => (
                  <tr key={t.hash} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><HashChip value={t.hash} href={`/tx/${t.hash}`} /></td>
                    <td className="px-4 py-3 text-xs text-ink-300">{(t.msg_types || [])[0]?.split('.').pop() || '—'}</td>
                    <td className="px-4 py-3"><AddrChip value={(t.signers || [])[0]} href={(t.signers || [])[0] ? `/address/${t.signers[0]}` : undefined} /></td>
                    <td className="px-4 py-3 text-right num text-ink-300">{num(t.gas_used)}</td>
                    <td className="px-4 py-3 text-right">
                      {t.code === 0 ? <Badge tone="success">ok</Badge> : <Badge tone="danger">err {t.code}</Badge>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      {/* EVM txs */}
      <div>
        <SectionTitle title={`EVM transactions (${txs.evm?.length ?? 0})`} />
        {(txs.evm?.length ?? 0) === 0 ? (
          <EmptyState title="No EVM transactions in this block" />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Hash</th>
                  <th className="px-4 py-3">From</th>
                  <th className="px-4 py-3">To</th>
                  <th className="px-4 py-3 text-right">Value</th>
                  <th className="px-4 py-3 text-right">Status</th>
                </tr>
              </thead>
              <tbody>
                {txs.evm.map((t: any) => (
                  <tr key={t.hash} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><HashChip value={t.hash} href={`/tx/${t.hash}`} /></td>
                    <td className="px-4 py-3"><AddrChip value={t.from} href={`/address/${t.from}`} /></td>
                    <td className="px-4 py-3">{t.to ? <AddrChip value={t.to} href={`/address/${t.to}`} /> : <span className="text-ink-400">create</span>}</td>
                    <td className="px-4 py-3 text-right num text-ink-200">{t.value}</td>
                    <td className="px-4 py-3 text-right">
                      {t.status === 1 ? <Badge tone="success">ok</Badge> : <Badge tone="danger">fail</Badge>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      {/* Signers */}
      <div>
        <SectionTitle title={`Validator signatures (${signed} / ${signers.length})`} hint="ranked by voting power" />
        {signers.length === 0 ? (
          <EmptyState title="No signature data yet" description="Indexer is still backfilling this height's commit." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Validator</th>
                  <th className="px-4 py-3">Operator</th>
                  <th className="px-4 py-3 text-right">Power</th>
                  <th className="px-4 py-3 text-right">Signed</th>
                </tr>
              </thead>
              <tbody>
                {signers.map((s: any) => (
                  <tr key={s.cons_addr} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 text-ink-200">
                      {s.operator_addr ? (
                        <Link href={`/validators/${s.operator_addr}`} className="text-energy-400 hover:underline">
                          {s.moniker || shortAddr(s.operator_addr)}
                        </Link>
                      ) : (
                        <span className="text-ink-400 mono text-xs">{shortHash(s.cons_addr)}</span>
                      )}
                    </td>
                    <td className="px-4 py-3"><span className="mono text-xs text-ink-400">{shortAddr(s.operator_addr)}</span></td>
                    <td className="px-4 py-3 text-right num text-ink-300">{s.voting_power}</td>
                    <td className="px-4 py-3 text-right">
                      {s.signed ? <Badge tone="success">✓</Badge> : <Badge tone="danger">missed</Badge>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      {/* Events */}
      {events.length > 0 && (
        <div>
          <SectionTitle title={`All events (${events.length})`} hint="aggregated from txs in this block" />
          <Card>
            <details>
              <summary className="cursor-pointer text-xs text-ink-300 hover:text-energy-400">Show raw JSON</summary>
              <pre className="mt-3 overflow-x-auto rounded bg-black/40 p-3 text-[11px] leading-relaxed text-ink-200">
{JSON.stringify(events, null, 2)}
              </pre>
            </details>
          </Card>
        </div>
      )}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="stat-label">{label}</dt>
      <dd className="mt-1 text-sm">{children}</dd>
    </div>
  );
}
