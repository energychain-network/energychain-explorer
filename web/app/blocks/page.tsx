import { api } from '@/lib/api';
import { Card } from '@/components/ui';
import { LiveBlocksList } from '@/components/live-list';

export const revalidate = 2;
export const metadata = { title: 'Blocks' };

export default async function BlocksPage() {
  const blocks = await api.blocks(50).catch(() => []);
  return (
    <div className="space-y-6">
      <Card>
        <h1 className="text-xl font-semibold text-white">Blocks</h1>
        <p className="mt-1 text-sm text-ink-400">
          Latest 50 blocks (live-streamed). Click a height to inspect block details, transactions, and signatures.
        </p>
      </Card>
      <LiveBlocksList initial={blocks} />
    </div>
  );
}
