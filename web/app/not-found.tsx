import Link from 'next/link';
import { Card } from '@/components/ui';

export default function NotFound() {
  return (
    <div className="grid min-h-[50vh] place-items-center">
      <Card className="text-center" glow>
        <div className="text-xs uppercase tracking-[0.2em] text-energy-400">404</div>
        <h1 className="mt-2 text-2xl font-semibold text-white">We couldn’t find that.</h1>
        <p className="mt-2 text-sm text-ink-400">
          The block / transaction / address may not exist, or hasn’t been indexed yet.
        </p>
        <Link
          href="/"
          className="mt-5 inline-block rounded-lg border border-energy/30 bg-energy/10 px-4 py-2 text-sm text-energy-400 hover:bg-energy/20"
        >
          Back to home
        </Link>
      </Card>
    </div>
  );
}
