import Link from 'next/link';
import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { decimals, fullDate, num, timeAgo } from '@/lib/utils';
import { Badge, Card, AddrChip, SectionTitle, EmptyState, CopyButton } from '@/components/ui';

export const revalidate = 10;

export default async function ValidatorDetail({ params }: { params: { op: string } }) {
  const op = decodeURIComponent(params.op);
  const [v, dels, missed, proposed, uptimeSeries] = await Promise.all([
    api.validatorDetail(op).catch(() => null),
    api.validatorDelegations(op).catch(() => []),
    api.validatorMissed(op, 50).catch(() => []),
    api.validatorProposed(op, 25).catch(() => []),
    api.validatorUptime(op).catch(() => []),
  ]);
  if (!v) notFound();

  const sortedSeries = [...(uptimeSeries || [])].sort((a, b) => a.window - b.window);

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="flex flex-col items-start justify-between gap-6 sm:flex-row">
          <div className="min-w-0 flex-1">
            <div className="text-xs uppercase tracking-[0.2em] text-energy-400">{v.status}</div>
            <h1 className="mt-2 text-2xl font-semibold text-white">{v.moniker || 'Validator'}</h1>
            <div className="mt-1 flex items-center gap-1">
              <AddrChip value={v.operator_addr} short={false} />
              <CopyButton text={v.operator_addr} />
            </div>
            {v.website && (
              <a href={v.website} target="_blank" rel="noreferrer"
                 className="mt-2 inline-block text-sm text-plasma-500 hover:text-energy-400">{v.website}</a>
            )}
          </div>
          <div className="text-right">
            {v.jailed ? <Badge tone="danger">jailed</Badge> : <Badge tone="success">active</Badge>}
            <div className="mt-3 stat-label">Voting power</div>
            <div className="stat-value text-energy-400">{decimals(v.voting_power || '0', 6, 2)}</div>
          </div>
        </div>
        {v.details && <p className="mt-4 max-w-3xl text-sm text-ink-300">{v.details}</p>}
      </Card>

      <div className="grid gap-4 md:grid-cols-4">
        <Stat label="Commission" value={`${((v.commission_rate ?? 0) * 100).toFixed(2)}%`} />
        <Stat label="Max commission" value={`${((v.commission_max ?? 0) * 100).toFixed(2)}%`} />
        <Stat label="Uptime (1k blocks)" value={`${(v.uptime_percent ?? 0).toFixed(2)}%`} accent={(v.uptime_percent ?? 100) < 95 ? 'warn' : 'ok'} />
        <Stat label="Missed (recent)" value={num(missed.length)} accent={missed.length > 0 ? 'warn' : 'ok'} />
      </div>

      <Card>
        <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">Identity</h2>
        <dl className="grid gap-3 md:grid-cols-2 text-sm">
          <Row k="Cons addr" v={<span className="mono text-xs">{v.cons_addr}</span>} />
          <Row k="Account addr" v={v.account_addr ? <AddrChip value={v.account_addr} href={`/address/${v.account_addr}`} /> : <span className="text-ink-500">—</span>} />
          <Row k="Identity" v={v.identity || <span className="text-ink-500">—</span>} />
          <Row k="Security contact" v={v.security_contact || <span className="text-ink-500">—</span>} />
          <Row k="Min self delegation" v={<span className="num">{decimals(v.min_self_delegation || '0')}</span>} />
          <Row k="Updated height" v={<Link className="num text-energy-400 hover:underline" href={`/blocks/${v.updated_height}`}>{num(v.updated_height)}</Link>} />
        </dl>
      </Card>

      {sortedSeries.length > 0 && (
        <Card>
          <h2 className="mb-3 text-sm font-medium uppercase tracking-wider text-ink-400">
            Uptime by 100-block windows
          </h2>
          <UptimeBars series={sortedSeries} />
        </Card>
      )}

      <div>
        <SectionTitle title={`Recently proposed (${proposed.length})`} hint="blocks where this validator was the CometBFT proposer" />
        {proposed.length === 0 ? (
          <EmptyState title="Hasn't proposed any recent block" description="Either inactive in the last window or low share of the proposer rotation." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Height</th>
                  <th className="px-4 py-3">Time</th>
                  <th className="px-4 py-3 text-right">Txs</th>
                  <th className="px-4 py-3 text-right">Gas used</th>
                  <th className="px-4 py-3 text-right">Size</th>
                </tr>
              </thead>
              <tbody>
                {proposed.map((b: any) => (
                  <tr key={b.height} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><Link href={`/blocks/${b.height}`} className="num text-energy-400 hover:underline">#{num(b.height)}</Link></td>
                    <td className="px-4 py-3 text-xs text-ink-400">{timeAgo(b.time)}</td>
                    <td className="px-4 py-3 text-right num text-ink-200">{b.num_txs}</td>
                    <td className="px-4 py-3 text-right num text-ink-300">{num(b.gas_used)}</td>
                    <td className="px-4 py-3 text-right num text-ink-300">{num(b.size_bytes)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      <div>
        <SectionTitle title={`Missed signatures (${missed.length})`} hint="commits this validator wasn't included in" />
        {missed.length === 0 ? (
          <Card><div className="py-3 text-sm text-energy-400">100% signed in the recent window.</div></Card>
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5"><th className="px-4 py-3">Height</th><th className="px-4 py-3">Time</th></tr>
              </thead>
              <tbody>
                {missed.map((m: any) => (
                  <tr key={m.height} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><Link href={`/blocks/${m.height}`} className="num text-warn hover:underline">#{num(m.height)}</Link></td>
                    <td className="px-4 py-3 text-xs text-ink-400">{fullDate(m.time)} <span className="ml-2 text-ink-500">({timeAgo(m.time)})</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      <div>
        <SectionTitle title={`Delegators (${dels.length})`} />
        {dels.length === 0 ? (
          <EmptyState title="No delegations recorded yet." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Delegator</th>
                  <th className="px-4 py-3 text-right">Amount</th>
                  <th className="px-4 py-3 text-right">Updated height</th>
                </tr>
              </thead>
              <tbody>
                {dels.map((d: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><AddrChip value={d.delegator} href={`/address/${d.delegator}`} /></td>
                    <td className="px-4 py-3 text-right num text-ink-100">{decimals(d.amount || '0', 6, 4)}</td>
                    <td className="px-4 py-3 text-right num text-ink-400">{num(d.updated_height)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>
    </div>
  );
}

function Stat({ label, value, accent }: { label: string; value: React.ReactNode; accent?: 'ok' | 'warn' }) {
  const cls = accent === 'warn' ? 'text-warn' : accent === 'ok' ? 'text-energy-400' : 'text-white';
  return (
    <div className="glass p-4">
      <div className="stat-label">{label}</div>
      <div className={`mt-1 text-lg font-semibold ${cls}`}>{value}</div>
    </div>
  );
}

function Row({ k, v }: { k: string; v: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="text-ink-400">{k}</dt>
      <dd className="text-right">{v}</dd>
    </div>
  );
}

function UptimeBars({ series }: { series: any[] }) {
  return (
    <div className="flex h-10 items-end gap-[2px]">
      {series.map((s, i) => {
        const h = Math.max(8, s.uptime); // make 0 visible
        const tone = s.uptime >= 95 ? 'bg-energy-400/80' : s.uptime >= 80 ? 'bg-warn/70' : 'bg-danger-400/70';
        return (
          <div
            key={i}
            title={`block ${s.window}–${s.window + 100} · ${s.uptime.toFixed(1)}% (${s.total} signed)`}
            className={`w-[6px] rounded-sm ${tone}`}
            style={{ height: `${h}%` }}
          />
        );
      })}
    </div>
  );
}
