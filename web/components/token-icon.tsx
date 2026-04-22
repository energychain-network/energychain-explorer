'use client';

import { useState } from 'react';

/**
 * TokenIcon: looks up `/tokens/<lowercase-address>.png` from the static
 * folder; if that 404s (or no address provided), falls back to a coloured
 * circle bearing the first character of the symbol/name. Per-token logos can
 * be dropped into `web/public/tokens/` over time and they'll appear without
 * any code change.
 */
export function TokenIcon({
  address,
  symbol,
  name,
  size = 24,
  className,
}: {
  address?: string | null;
  symbol?: string | null;
  name?: string | null;
  size?: number;
  className?: string;
}) {
  const [errored, setErrored] = useState(false);
  const text = (symbol || name || address || '?').replace(/^0x/, '');
  const ch = text.slice(0, 1).toUpperCase();
  const hue = hashHue(text);
  const style = {
    width: size,
    height: size,
    fontSize: Math.max(10, Math.floor(size * 0.45)),
  } as const;

  if (address && !errored) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={`/tokens/${address.toLowerCase()}.png`}
        alt={symbol || address}
        width={size}
        height={size}
        className={`rounded-full border border-white/10 bg-ink-900 object-cover ${className ?? ''}`}
        onError={() => setErrored(true)}
      />
    );
  }

  return (
    <span
      style={{ ...style, background: `hsl(${hue} 70% 30% / 0.6)`, color: `hsl(${hue} 90% 80%)` }}
      className={`inline-grid place-items-center rounded-full border border-white/10 font-semibold ${className ?? ''}`}
      title={symbol || name || address || ''}
    >
      {ch}
    </span>
  );
}

function hashHue(s: string): number {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0;
  return h % 360;
}
