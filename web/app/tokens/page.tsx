import Link from 'next/link';
import { api } from '@/lib/api';
import { Card, EmptyState, SectionTitle, Badge } from '@/components/ui';
import { TokenIcon } from '@/components/token-icon';
import { decimals, num, shortAddr } from '@/lib/utils';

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
                <th className="px-4 py-3">#</th>
                <th className="px-4 py-3">Token</th>
                <th className="px-4 py-3">Type</th>
                <th className="px-4 py-3">Contract</th>
                <th className="px-4 py-3 text-right">Holders</th>
                <th className="px-4 py-3 text-right">Total supply</th>
              </tr>
            </thead>
            <tbody>
              {tokens.map((t: any, i: number) => {
                const isNFT = t.type === 'erc721' || t.type === 'erc1155';
                const supplyPretty = isNFT
                  ? num(t.total_supply)
                  : t.total_supply
                  ? `${decimals(t.total_supply, t.decimals ?? 18, 4)} ${t.symbol ?? ''}`.trim()
                  : '—';
                return (
                  <tr
                    key={t.address}
                    className="border-b border-white/5 last:border-0 hover:bg-white/[0.02]"
                  >
                    <td className="w-10 px-4 py-3 num text-ink-400">{i + 1}</td>
                    <td className="px-4 py-3">
                      <Link
                        href={`/tokens/${t.address}`}
                        className="flex items-center gap-3 group"
                      >
                        <TokenIcon
                          address={t.address}
                          symbol={t.symbol}
                          name={t.name}
                          size={28}
                        />
                        <div className="min-w-0">
                          <div className="truncate text-ink-100 group-hover:text-energy-400">
                            {t.name || t.symbol || 'Unnamed token'}
                          </div>
                          {t.symbol && t.name && (
                            <div className="text-[11px] text-ink-400">{t.symbol}</div>
                          )}
                        </div>
                      </Link>
                    </td>
                    <td className="px-4 py-3">
                      <Badge
                        tone={
                          t.type === 'erc20'
                            ? 'success'
                            : t.type === 'erc721'
                            ? 'warn'
                            : 'default'
                        }
                      >
                        {t.type}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 mono text-[11px] text-ink-400">
                      {shortAddr(t.address)}
                    </td>
                    <td className="px-4 py-3 text-right num">{num(t.holders)}</td>
                    <td className="px-4 py-3 text-right num text-ink-200">
                      {supplyPretty}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </Card>
      )}
    </div>
  );
}
