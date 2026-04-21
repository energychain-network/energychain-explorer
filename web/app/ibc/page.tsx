import { api } from '@/lib/api';
import { Card, EmptyState, SectionTitle, AddrChip, Badge } from '@/components/ui';

export const revalidate = 15;

export default async function IBCPage() {
  const [transfers, channels] = await Promise.all([
    api.ibcTransfers().catch(() => []),
    api.ibcChannels().catch(() => []),
  ]);
  return (
    <div className="space-y-6">
      <div>
        <SectionTitle title="IBC channels" hint="Live state of cross-chain channels." />
        {!channels.length ? (
          <EmptyState title="No IBC channels yet" description="Open one with relayer or hermes to see traffic." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Channel</th>
                  <th className="px-4 py-3">Port</th>
                  <th className="px-4 py-3">Counterparty</th>
                  <th className="px-4 py-3">State</th>
                </tr>
              </thead>
              <tbody>
                {channels.map((c: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 mono">{c.channel_id}</td>
                    <td className="px-4 py-3 mono">{c.port_id}</td>
                    <td className="px-4 py-3 mono text-ink-300">{c.counterparty_chain_id || '—'}</td>
                    <td className="px-4 py-3"><Badge>{c.state}</Badge></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      <div>
        <SectionTitle title="IBC transfers" />
        {!transfers.length ? (
          <EmptyState title="No IBC transfers yet" />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Height</th>
                  <th className="px-4 py-3">Channel</th>
                  <th className="px-4 py-3">From</th>
                  <th className="px-4 py-3">To</th>
                  <th className="px-4 py-3 text-right">Amount</th>
                  <th className="px-4 py-3">Status</th>
                </tr>
              </thead>
              <tbody>
                {transfers.map((t: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 num">{t.height}</td>
                    <td className="px-4 py-3 mono">{t.src_channel} → {t.dst_channel || '?'}</td>
                    <td className="px-4 py-3"><AddrChip value={t.sender} short /></td>
                    <td className="px-4 py-3"><AddrChip value={t.receiver} short /></td>
                    <td className="px-4 py-3 text-right num">{t.amount} <span className="text-ink-400">{t.denom}</span></td>
                    <td className="px-4 py-3"><Badge>{t.status}</Badge></td>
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
