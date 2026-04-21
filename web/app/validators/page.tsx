import Link from 'next/link';
import { api } from '@/lib/api';
import { num, decimals, shortHash } from '@/lib/utils';
import { Badge, Table, Card } from '@/components/ui';

export const revalidate = 10;
export const metadata = { title: 'Validators' };

export default async function ValidatorsPage() {
  const vs = (await api.validators().catch(() => [])) ?? [];
  const total = vs.reduce((s, v) => s + Number(v.voting_power || 0), 0);

  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">Validators</h1>
        <p className="mt-1 text-sm text-ink-400">
          {vs.length} validators tracked · uptime calculated over last 1 000 signed blocks.
        </p>
      </Card>

      <Table>
        <thead>
          <tr className="text-left text-[11px] uppercase tracking-wider text-ink-400">
            <th className="px-4 py-2">#</th>
            <th className="px-4 py-2">Validator</th>
            <th className="px-4 py-2 text-right">Voting power</th>
            <th className="px-4 py-2 text-right">Share</th>
            <th className="px-4 py-2 text-right">Commission</th>
            <th className="px-4 py-2 text-right">Uptime</th>
            <th className="px-4 py-2 text-right">Status</th>
          </tr>
        </thead>
        <tbody>
          {vs.map((v, i) => {
            const share = total > 0 ? (Number(v.voting_power || 0) / total) * 100 : 0;
            return (
              <tr key={v.operator_addr} className="row-hover border-t border-white/5">
                <td className="px-4 py-3 text-ink-400 num">{i + 1}</td>
                <td className="px-4 py-3">
                  <Link href={`/validators/${v.operator_addr}`} className="text-white hover:text-energy-400">
                    {v.moniker || shortHash(v.operator_addr)}
                  </Link>
                  <div className="text-[11px] text-ink-400 mono">{v.operator_addr}</div>
                </td>
                <td className="px-4 py-3 text-right num">{decimals(v.voting_power || '0', 6, 2)}</td>
                <td className="px-4 py-3 text-right text-ink-200 num">{share.toFixed(2)}%</td>
                <td className="px-4 py-3 text-right text-ink-200 num">{(v.commission_rate * 100).toFixed(2)}%</td>
                <td className="px-4 py-3 text-right">
                  <UptimeBar pct={v.uptime_percent ?? 0} />
                </td>
                <td className="px-4 py-3 text-right">
                  {v.jailed
                    ? <Badge tone="danger">jailed</Badge>
                    : v.status === 'BOND_STATUS_BONDED'
                      ? <Badge tone="success">bonded</Badge>
                      : <Badge tone="warn">{v.status.replace('BOND_STATUS_', '').toLowerCase()}</Badge>}
                </td>
              </tr>
            );
          })}
          {!vs.length && (
            <tr><td colSpan={7} className="px-4 py-8 text-center text-sm text-ink-400">No validators</td></tr>
          )}
        </tbody>
      </Table>
    </div>
  );
}

function UptimeBar({ pct }: { pct: number }) {
  const tone = pct >= 99 ? 'bg-energy' : pct >= 95 ? 'bg-warn' : 'bg-danger';
  return (
    <div className="inline-flex items-center gap-2">
      <div className="h-1.5 w-24 overflow-hidden rounded-full bg-white/10">
        <div className={`h-full ${tone}`} style={{ width: `${Math.min(100, Math.max(0, pct))}%` }} />
      </div>
      <span className="num text-xs text-ink-200 w-10 text-right">{pct.toFixed(1)}%</span>
    </div>
  );
}
