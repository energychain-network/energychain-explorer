import Link from 'next/link';
import { api } from '@/lib/api';
import { Card, Badge, EmptyState, SectionTitle } from '@/components/ui';

export const revalidate = 15;

const STATUS_TONE: Record<string, 'success' | 'warn' | 'danger' | 'default'> = {
  passed: 'success',
  voting_period: 'warn',
  deposit_period: 'default',
  rejected: 'danger',
  failed: 'danger',
};

export default async function GovernancePage() {
  const items = await api.proposals().catch(() => []);
  return (
    <div className="space-y-4">
      <SectionTitle title="Governance" hint="On-chain proposals, deposits, and tallies." />
      {items.length === 0 ? (
        <EmptyState title="No proposals yet" description="Submit one with energychaind tx gov submit-proposal." />
      ) : (
        <div className="grid gap-3">
          {items.map((p: any) => (
            <Card key={p.id}>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <span className="text-xs uppercase tracking-[0.2em] text-energy-400">#{p.id}</span>
                  <Badge tone={STATUS_TONE[p.status] || 'default'}>{p.status}</Badge>
                </div>
                <Link href={`/governance/${p.id}`} className="text-xs text-energy-400 hover:underline">
                  Detail →
                </Link>
              </div>
              <h3 className="mt-2 text-base font-medium text-white">{p.title || '(untitled)'}</h3>
              {p.summary && (
                <p className="mt-1 line-clamp-2 text-sm text-ink-400">{p.summary}</p>
              )}
              <div className="mt-3 grid grid-cols-2 gap-3 text-xs text-ink-300 md:grid-cols-4">
                <div><span className="text-ink-400">Yes</span> <span className="num">{p.yes}</span></div>
                <div><span className="text-ink-400">No</span> <span className="num">{p.no}</span></div>
                <div><span className="text-ink-400">Abstain</span> <span className="num">{p.abstain}</span></div>
                <div><span className="text-ink-400">Veto</span> <span className="num">{p.no_with_veto}</span></div>
              </div>
            </Card>
          ))}
        </div>
      )}
    </div>
  );
}
