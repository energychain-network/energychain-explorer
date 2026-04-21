import Link from 'next/link';
import { api } from '@/lib/api';
import { Card, EmptyState, SectionTitle, Badge } from '@/components/ui';

export const revalidate = 30;

export default async function TokensPage() {
  const tokens = await api.tokens(100).catch(() => []);
  return (
    <div className="space-y-4">
      <SectionTitle title="Tokens" hint="ERC-20 / ERC-721 / ERC-1155 deployed on EnergyChain." />
      {!tokens.length ? (
        <EmptyState title="No tokens yet" description="Deploy a token to populate this page." />
      ) : (
        <Card className="p-0">
          <table className="w-full text-sm">
            <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
              <tr className="border-b border-white/5">
                <th className="px-4 py-3">Token</th>
                <th className="px-4 py-3">Type</th>
                <th className="px-4 py-3 text-right">Holders</th>
                <th className="px-4 py-3 text-right">Total supply</th>
              </tr>
            </thead>
            <tbody>
              {tokens.map((t: any) => (
                <tr key={t.address} className="border-b border-white/5 last:border-0 hover:bg-white/[0.02]">
                  <td className="px-4 py-3">
                    <Link href={`/tokens/${t.address}`} className="text-energy-400 hover:underline">
                      {t.symbol || t.name || t.address.slice(0, 12)}
                    </Link>
                    <div className="text-[11px] text-ink-400 mono">{t.address}</div>
                  </td>
                  <td className="px-4 py-3"><Badge>{t.type}</Badge></td>
                  <td className="px-4 py-3 text-right num">{t.holders}</td>
                  <td className="px-4 py-3 text-right num">{t.total_supply}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
    </div>
  );
}
