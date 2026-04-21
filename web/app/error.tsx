'use client';

import Link from 'next/link';
import { useEffect } from 'react';
import { Card } from '@/components/ui';

/**
 * App-level error boundary. Logs to the console (so devs/Sentry hooks can pick
 * it up) and offers an obvious "try again" button — Next.js' `reset()` will
 * remount the failing segment without a full reload.
 */
export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    // eslint-disable-next-line no-console
    console.error('[explorer] route error', error);
  }, [error]);

  return (
    <div className="grid min-h-[50vh] place-items-center">
      <Card className="max-w-lg text-center" glow>
        <div className="text-xs uppercase tracking-[0.2em] text-danger-400">Error</div>
        <h1 className="mt-2 text-2xl font-semibold text-white">Something broke.</h1>
        <p className="mt-2 text-sm text-ink-400">
          The page hit an unexpected error. Try again, or head home.
        </p>
        {error.digest && (
          <p className="mt-3 mono text-[11px] text-ink-500">trace · {error.digest}</p>
        )}
        <div className="mt-5 flex justify-center gap-3">
          <button
            type="button"
            onClick={() => reset()}
            className="rounded-lg border border-energy/30 bg-energy/10 px-4 py-2 text-sm text-energy-400 hover:bg-energy/20"
          >
            Try again
          </button>
          <Link
            href="/"
            className="rounded-lg border border-white/10 px-4 py-2 text-sm text-ink-200 hover:bg-white/5"
          >
            Back to home
          </Link>
        </div>
      </Card>
    </div>
  );
}
