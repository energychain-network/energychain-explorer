import Link from 'next/link';

export function Footer() {
  return (
    <footer className="mt-20 border-t border-white/5 py-10">
      <div className="mx-auto flex max-w-7xl flex-col items-start justify-between gap-6 px-4 md:flex-row md:items-center md:px-6">
        <div className="text-sm text-ink-400">
          <span className="font-medium text-white">EnergyChain Explorer</span>{' '}
          · Cosmos + EVM unified browser
        </div>
        <div className="flex items-center gap-5 text-xs text-ink-400">
          <Link href="/api/v1/overview" className="hover:text-energy-400">REST API</Link>
          <Link href="/ws" className="hover:text-energy-400">WebSocket</Link>
          <Link href="https://github.com/" className="hover:text-energy-400">GitHub</Link>
          <span>© {new Date().getFullYear()}</span>
        </div>
      </div>
    </footer>
  );
}
