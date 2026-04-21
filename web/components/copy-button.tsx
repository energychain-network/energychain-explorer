'use client';

import { useState } from 'react';
import { Check, Copy } from 'lucide-react';
import { cn } from '@/lib/utils';

/**
 * CopyButton renders a small icon button that copies `text` to the system
 * clipboard and briefly flips to a checkmark for confirmation. Falls back
 * silently when navigator.clipboard isn't available (older Safari, file://).
 */
export function CopyButton({ text, className }: { text: string; className?: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      title={copied ? 'copied' : 'copy'}
      aria-label="copy to clipboard"
      className={cn(
        'ml-1 inline-flex h-5 w-5 items-center justify-center rounded text-ink-400 hover:text-energy-400',
        className,
      )}
      onClick={async (e) => {
        e.preventDefault();
        try {
          await navigator.clipboard.writeText(text);
          setCopied(true);
          setTimeout(() => setCopied(false), 1200);
        } catch {
          /* ignored — secure-context only API */
        }
      }}
    >
      {copied ? <Check size={12} /> : <Copy size={12} />}
    </button>
  );
}
