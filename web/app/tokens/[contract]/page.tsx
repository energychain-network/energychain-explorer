import Link from 'next/link';
import { notFound } from 'next/navigation';
import { api } from '@/lib/api';
import { Card, AddrChip, Badge, Stat, SectionTitle, EmptyState, HashChip, CopyButton } from '@/components/ui';
import { TokenIcon } from '@/components/token-icon';
import { decimals, fullDate, num, timeAgo } from '@/lib/utils';

export const revalidate = 30;

export default async function TokenDetail({ params }: { params: { contract: string } }) {
  const c = decodeURIComponent(params.contract);
  const [t, holders, transfers, stats, nfts] = await Promise.all([
    api.tokenDetail(c).catch(() => null),
    api.tokenHolders(c, 100).catch(() => []),
    api.tokenTransfers(c, 50).catch(() => []),
    api.tokenStats(c).catch(() => ({} as any)),
    api.tokenNFTs(c, 50).catch(() => []),
  ]);
  if (!t) notFound();

  const isNFT = t.type === 'erc721' || t.type === 'erc1155';
  const supplyPretty = isNFT ? num(t.total_supply) : decimals(t.total_supply || '0', t.decimals ?? 18, 6);

  return (
    <div className="space-y-6">
      <Card glow>
        <div className="flex flex-wrap items-center gap-4">
          <TokenIcon address={t.address} symbol={t.symbol} name={t.name} size={48} />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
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
              <h1 className="text-lg font-semibold text-white">
                {t.name || t.symbol || 'Unnamed token'}
              </h1>
              {t.symbol && <span className="text-sm text-ink-400">({t.symbol})</span>}
              {t.decimals != null && (
                <span className="text-[11px] text-ink-500">
                  · {t.decimals} decimals
                </span>
              )}
            </div>
            <div className="mt-1 flex items-center gap-1 text-sm text-ink-400">
              <AddrChip value={t.address} short={false} />
              <CopyButton text={t.address} />
            </div>
          </div>
        </div>
      </Card>

      <div className="grid gap-3 md:grid-cols-4">
        <Stat label="Holders" value={num(t.holders)} />
        <Stat label="Total supply" value={supplyPretty} accent="energy" />
        <Stat label="Transfers (24h)" value={num(stats.transfers_24h ?? 0)} />
        <Stat label="Unique senders (24h)" value={num(stats.unique_senders_24h ?? 0)} />
      </div>

      <div>
        <SectionTitle title={`Top holders (${holders.length})`} />
        {holders.length === 0 ? (
          <EmptyState title="No holders yet" description="Token holdings populate as the indexer processes Transfer events." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">#</th>
                  <th className="px-4 py-3">Holder</th>
                  {isNFT && <th className="px-4 py-3">Token id</th>}
                  <th className="px-4 py-3 text-right">Balance</th>
                </tr>
              </thead>
              <tbody>
                {holders.map((h: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 num text-ink-400">{i + 1}</td>
                    <td className="px-4 py-3"><AddrChip value={h.holder} href={`/address/${h.holder}`} /></td>
                    {isNFT && <td className="px-4 py-3 text-xs text-ink-300">#{h.token_id ?? '0'}</td>}
                    <td className="px-4 py-3 text-right num">{isNFT ? h.balance : decimals(h.balance, t.decimals ?? 18, 4)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      {isNFT && nfts.length > 0 && (
        <div>
          <SectionTitle title={`NFT inventory (${nfts.length})`} hint="non-fungible balances grouped by token id" />
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Token #</th>
                  <th className="px-4 py-3">Owner</th>
                  <th className="px-4 py-3 text-right">Balance</th>
                  <th className="px-4 py-3 text-right">Updated</th>
                </tr>
              </thead>
              <tbody>
                {nfts.map((n: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3 text-xs text-ink-200">#{n.token_id}</td>
                    <td className="px-4 py-3"><AddrChip value={n.holder} href={`/address/${n.holder}`} /></td>
                    <td className="px-4 py-3 text-right num">{n.balance}</td>
                    <td className="px-4 py-3 text-right num text-ink-400">{num(n.updated_height)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        </div>
      )}

      <div>
        <SectionTitle title="Recent transfers" href={`/tokens/${t.address}/transfers`} />
        {transfers.length === 0 ? (
          <EmptyState title="No transfers yet." />
        ) : (
          <Card className="p-0">
            <table className="w-full text-sm">
              <thead className="text-left text-[11px] uppercase tracking-wider text-ink-400">
                <tr className="border-b border-white/5">
                  <th className="px-4 py-3">Tx</th>
                  <th className="px-4 py-3">From</th>
                  <th className="px-4 py-3">To</th>
                  <th className="px-4 py-3 text-right">{isNFT ? 'Token' : 'Amount'}</th>
                  <th className="px-4 py-3 text-right">Time</th>
                </tr>
              </thead>
              <tbody>
                {transfers.map((tt: any, i: number) => (
                  <tr key={i} className="border-b border-white/5 last:border-0">
                    <td className="px-4 py-3"><HashChip value={tt.tx_hash} href={`/tx/${tt.tx_hash}`} /></td>
                    <td className="px-4 py-3"><AddrChip value={tt.from} href={`/address/${tt.from}`} /></td>
                    <td className="px-4 py-3"><AddrChip value={tt.to} href={`/address/${tt.to}`} /></td>
                    <td className="px-4 py-3 text-right num text-ink-200">
                      {isNFT ? `#${tt.token_id ?? '0'}` : decimals(tt.amount, t.decimals ?? 18, 4)}
                    </td>
                    <td className="px-4 py-3 text-right text-xs text-ink-400" title={fullDate(tt.time)}>{timeAgo(tt.time)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        )}
      </div>

      <Card>
        <p className="text-xs text-ink-400">
          Looking for the verified source code?
          <Link className="ml-2 text-energy-400 hover:underline" href={`/verify?address=${t.address}`}>verify this contract →</Link>
        </p>
      </Card>
    </div>
  );
}
