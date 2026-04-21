import { api } from '@/lib/api';
import { Card } from '@/components/ui';
import { LiveTxsList } from '@/components/live-list';

export const revalidate = 2;
export const metadata = { title: 'Transactions' };

export default async function TxsPage() {
  const [cosmos, evm] = await Promise.all([
    api.cosmosTxs(40).catch(() => []),
    api.evmTxs(40).catch(() => []),
  ]);

  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">Transactions</h1>
        <p className="mt-1 text-sm text-ink-400">
          Unified live feed of Cosmos messages and EVM transactions, sorted by height.
        </p>
      </Card>
      <LiveTxsList cosmosInitial={cosmos} evmInitial={evm} />
    </div>
  );
}
