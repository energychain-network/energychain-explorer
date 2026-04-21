import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { Card, Badge, AddrChip, SectionTitle, EmptyState } from '@/components/ui';
import { fullDate, num, timeAgo } from '@/lib/utils';

export const revalidate = 15;

export default async function ProposalDetail({ params }: { params: { id: string } }) {
  const [p, govParams] = await Promise.all([
    api.proposalDetail(params.id).catch(() => null),
    api.proposalParams().catch(() => ({} as any)),
  ]);
  if (!p) notFound();

  const yes = BigInt(p.yes || '0');
  const no = BigInt(p.no || '0');
  const abs = BigInt(p.abstain || '0');
  const veto = BigInt(p.no_with_veto || '0');
  const totalVotes = yes + no + abs + veto;
  const totalNonAbstain = yes + no + veto;

  const pct = (n: bigint, d: bigint) => (d === 0n ? 0 : Number((n * 10000n) / d) / 100);
  const yesPct = pct(yes, totalNonAbstain);
  const noPct = pct(no, totalNonAbstain);
  const vetoPct = pct(veto, totalNonAbstain);
  const absPct = pct(abs, totalVotes);
  const threshold = parseFloat(govParams.threshold || '0.5') * 100;
  const vetoThreshold = parseFloat(govParams.veto_threshold || '0.334') * 100;
  const quorum = parseFloat(govParams.quorum || '0.334') * 100;

  const passing = yesPct >= threshold && vetoPct < vetoThreshold;

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-xs uppercase tracking-[0.2em] text-energy-400">Proposal #{p.id}</span>
          <Badge tone={statusTone(p.status)}>{prettyStatus(p.status)}</Badge>
          {p.status === 'proposal_voting_period' && (
            passing ? <Badge tone="success">passing</Badge> : <Badge tone="warn">failing</Badge>
          )}
        </div>
        <h1 className="mt-2 text-xl font-semibold text-white">{p.title || '(untitled)'}</h1>
        {p.summary && <p className="mt-2 whitespace-pre-wrap text-sm text-ink-300">{p.summary}</p>}
        <div className="mt-4 grid gap-3 text-xs md:grid-cols-2">
          <div><span className="text-ink-400">Proposer: </span>
            {p.proposer ? <AddrChip value={p.proposer} href={`/address/${p.proposer}`} /> : <span className="text-ink-500">unknown</span>}
          </div>
          <div><span className="text-ink-400">Submitted: </span><span>{p.submit_time ? fullDate(p.submit_time) : '—'}</span></div>
          <div><span className="text-ink-400">Voting end: </span>
            <span>{p.voting_end_time ? fullDate(p.voting_end_time) : '—'}</span>
            {p.voting_end_time && <span className="ml-2 text-ink-500">({timeAgo(p.voting_end_time)})</span>}
          </div>
          <div><span className="text-ink-400">Total deposit: </span><span className="num">{p.total_deposit}</span></div>
        </div>
      </Card>

      <Card>
        <h2 className="text-sm font-medium uppercase tracking-wider text-ink-400">Tally</h2>
        <div className="mt-3 grid gap-3 md:grid-cols-2">
          <div>
            <BarRow label="Yes" pct={yesPct} value={fmtBig(yes)} tone="ok" />
            <BarRow label="No" pct={noPct} value={fmtBig(no)} tone="bad" />
            <BarRow label="No with veto" pct={vetoPct} value={fmtBig(veto)} tone="warn" />
            <BarRow label="Abstain" pct={absPct} value={fmtBig(abs)} tone="muted" />
          </div>
          <div className="grid gap-3">
            <Stat
              label={`Threshold (${threshold.toFixed(1)}%)`}
              hint="Yes / (Yes+No+Veto)"
              value={`${yesPct.toFixed(2)}%`}
              accent={yesPct >= threshold ? 'ok' : 'warn'}
            />
            <Stat
              label={`Veto cap (${vetoThreshold.toFixed(1)}%)`}
              value={`${vetoPct.toFixed(2)}%`}
              accent={vetoPct < vetoThreshold ? 'ok' : 'bad'}
            />
            <Stat
              label={`Quorum (≥${quorum.toFixed(1)}%)`}
              hint="Of total voting power; live numbers shown when bonded power is known"
              value="n/a"
              accent="muted"
            />
          </div>
        </div>
      </Card>

      <div>
        <SectionTitle title={`Votes (${(p.votes || []).length})`} hint="newest first" />
        {!(p.votes || []).length ? (
          <EmptyState title="No votes recorded yet." description="Votes are indexed as they are committed on-chain." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Voter</th>
                  <th className="px-4 py-3">Choice</th>
                  <th className="px-4 py-3 text-right">Block</th>
                </tr>
              </thead>
              <tbody>
                {p.votes.map((v: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><AddrChip value={v.voter} href={`/address/${v.voter}`} /></td>
                    <td className="px-4 py-3 text-xs text-ink-300">
                      {summariseChoice(v.options)}
                    </td>
                    <td className="px-4 py-3 text-right num text-ink-400">{num(v.height)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      {p.messages && (
        <Card>
          <h2 className="mb-2 text-sm font-medium uppercase tracking-wider text-ink-400">Proposal messages</h2>
          <pre className="overflow-x-auto rounded bg-black/40 p-3 text-[11px] leading-relaxed text-ink-200">
{typeof p.messages === 'string' ? p.messages : JSON.stringify(p.messages, null, 2)}
          </pre>
        </Card>
      )}
    </div>
  );
}

function fmtBig(b: bigint) {
  if (b === 0n) return '0';
  // micro-uecy → ECY, 6 decimals
  const whole = b / 1_000_000n;
  const frac = (b % 1_000_000n).toString().padStart(6, '0').replace(/0+$/, '');
  return frac ? `${whole}.${frac.slice(0, 4)} ECY` : `${whole} ECY`;
}

function summariseChoice(options: any): string {
  if (!options) return '—';
  if (typeof options === 'string') return options;
  try {
    const arr = Array.isArray(options) ? options : JSON.parse(options);
    if (!Array.isArray(arr)) return JSON.stringify(arr);
    return arr.map((o: any) => `${o.option || ''} (${o.weight || '1'})`).join(', ');
  } catch {
    return String(options);
  }
}

function statusTone(s: string): 'success' | 'warn' | 'danger' | 'default' {
  if (s === 'proposal_passed') return 'success';
  if (s === 'proposal_rejected' || s === 'proposal_failed') return 'danger';
  if (s === 'proposal_voting_period' || s === 'proposal_deposit_period') return 'warn';
  return 'default';
}

function prettyStatus(s: string): string {
  return (s || '').replace('proposal_', '').replace('_', ' ');
}

function BarRow({ label, pct, value, tone }: { label: string; pct: number; value: string; tone: 'ok' | 'bad' | 'warn' | 'muted' }) {
  const bar =
    tone === 'ok' ? 'bg-energy-400' :
    tone === 'bad' ? 'bg-danger-400' :
    tone === 'warn' ? 'bg-warn' : 'bg-ink-400/40';
  return (
    <div className="mb-3 last:mb-0">
      <div className="mb-1 flex items-center justify-between text-xs">
        <span className="text-ink-300">{label}</span>
        <span className="text-ink-100">{value} <span className="text-ink-500">· {pct.toFixed(2)}%</span></span>
      </div>
      <div className="h-2 overflow-hidden rounded bg-white/5">
        <div className={`h-full ${bar}`} style={{ width: `${Math.min(100, pct)}%` }} />
      </div>
    </div>
  );
}

function Stat({ label, value, hint, accent }: { label: string; value: React.ReactNode; hint?: string; accent?: 'ok' | 'warn' | 'bad' | 'muted' }) {
  const c =
    accent === 'ok' ? 'text-energy-400' :
    accent === 'warn' ? 'text-warn' :
    accent === 'bad' ? 'text-danger-400' : 'text-ink-200';
  return (
    <div className="glass-soft p-3">
      <div className="text-[11px] uppercase tracking-wider text-ink-400">{label}</div>
      <div className={`mt-1 text-base font-semibold ${c}`}>{value}</div>
      {hint && <div className="mt-1 text-[11px] text-ink-500">{hint}</div>}
    </div>
  );
}
