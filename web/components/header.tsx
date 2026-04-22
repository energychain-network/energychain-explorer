'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { Search, Activity, Languages, ChevronDown, Menu, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';
import { cn } from '@/lib/utils';

/**
 * Header layout strategy:
 *   - Show ~6 high-traffic items inline on lg+ ("Blocks/Txs/Validators/Governance/Charts/Tokens").
 *   - Stash the rest behind a "More" dropdown so we never wrap on a 1280–1440px laptop.
 *   - Below lg, collapse everything into a hamburger menu so we don't crush the search box.
 *   - Search box shrinks to w-56 on md, w-72 on xl, full-width on mobile drawer.
 */

type NavItem = { href: string; label: string };

export function Header() {
  const path = usePathname();
  const t = useTranslations('common.nav');
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const PRIMARY: NavItem[] = [
    { href: '/blocks', label: t('blocks') },
    { href: '/txs', label: t('txs') },
    { href: '/validators', label: t('validators') },
    { href: '/governance', label: t('gov') },
    { href: '/tokens', label: t('tokens') },
    { href: '/charts', label: t('charts') },
  ];
  const MORE: NavItem[] = [
    { href: '/ibc', label: 'IBC' },
    { href: '/energy', label: t('energy') },
    { href: '/oracle', label: t('oracle') },
    { href: '/identity', label: t('identity') },
    { href: '/audit', label: t('audit') },
    { href: '/contracts', label: t('contracts') },
    { href: '/verify', label: t('verify') },
    { href: '/api-keys', label: t('apiKeys') },
  ];

  const isActive = (href: string) =>
    href === '/' ? path === '/' : !!path?.startsWith(href);

  return (
    <header
      className={cn(
        'sticky top-0 z-40 border-b transition-all',
        scrolled
          ? 'border-white/10 bg-ink-950/80 backdrop-blur-xl'
          : 'border-transparent bg-transparent',
      )}
    >
      <div className="mx-auto flex h-14 max-w-7xl items-center gap-3 px-4 md:px-6">
        <Link href="/" className="flex shrink-0 items-center gap-2">
          <div className="relative grid h-8 w-8 place-items-center rounded-lg bg-energy/15 text-energy-400 shadow-glow">
            <Activity size={16} />
            <span className="absolute inset-0 -z-10 animate-pulseGlow rounded-lg" />
          </div>
          <div className="leading-tight">
            <div className="text-sm font-semibold text-white">EnergyChain</div>
            <div className="text-[10px] uppercase tracking-[0.2em] text-energy-400">
              Explorer
            </div>
          </div>
        </Link>

        {/* Desktop nav: PRIMARY inline, MORE in dropdown */}
        <nav className="hidden flex-1 items-center justify-center gap-0.5 lg:flex">
          {PRIMARY.map((n) => (
            <NavLink key={n.href} href={n.href} active={isActive(n.href)}>
              {n.label}
            </NavLink>
          ))}
          <MoreMenu items={MORE} isActive={isActive} />
        </nav>

        <div className="ml-auto flex items-center gap-2">
          <SearchBox />
          <LangSwitcher />
          <MobileToggle primary={PRIMARY} more={MORE} isActive={isActive} />
        </div>
      </div>
    </header>
  );
}

function NavLink({
  href,
  active,
  children,
  className,
}: {
  href: string;
  active: boolean;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <Link
      href={href}
      className={cn(
        'whitespace-nowrap rounded-md px-2.5 py-1.5 text-[13px] transition-colors',
        active
          ? 'bg-white/[0.06] text-white'
          : 'text-ink-400 hover:bg-white/[0.04] hover:text-white',
        className,
      )}
    >
      {children}
    </Link>
  );
}

function MoreMenu({
  items,
  isActive,
}: {
  items: NavItem[];
  isActive: (href: string) => boolean;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('mousedown', onClick);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onClick);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);
  const anyActive = items.some((i) => isActive(i.href));
  return (
    <div ref={ref} className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className={cn(
          'flex items-center gap-1 whitespace-nowrap rounded-md px-2.5 py-1.5 text-[13px] transition-colors',
          anyActive
            ? 'bg-white/[0.06] text-white'
            : 'text-ink-400 hover:bg-white/[0.04] hover:text-white',
        )}
      >
        More
        <ChevronDown size={12} className={cn('transition-transform', open && 'rotate-180')} />
      </button>
      {open && (
        <div className="absolute left-1/2 top-full z-50 mt-2 w-44 -translate-x-1/2 overflow-hidden rounded-lg border border-white/10 bg-ink-950/95 shadow-xl backdrop-blur-xl">
          {items.map((it) => (
            <Link
              key={it.href}
              href={it.href}
              onClick={() => setOpen(false)}
              className={cn(
                'block border-b border-white/5 px-3 py-2 text-[13px] last:border-0 hover:bg-white/[0.05]',
                isActive(it.href) ? 'text-white' : 'text-ink-300',
              )}
            >
              {it.label}
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}

function MobileToggle({
  primary,
  more,
  isActive,
}: {
  primary: NavItem[];
  more: NavItem[];
  isActive: (href: string) => boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="lg:hidden">
      <button
        onClick={() => setOpen(true)}
        aria-label="Open menu"
        className="grid h-9 w-9 place-items-center rounded-lg border border-white/10 bg-white/[0.03] text-ink-200 hover:text-white"
      >
        <Menu size={16} />
      </button>
      {open && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm" onClick={() => setOpen(false)}>
          <div
            className="absolute right-0 top-0 flex h-full w-72 flex-col gap-1 border-l border-white/10 bg-ink-950 p-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between pb-2">
              <span className="text-sm font-medium text-white">Menu</span>
              <button onClick={() => setOpen(false)} aria-label="Close menu" className="text-ink-300 hover:text-white">
                <X size={18} />
              </button>
            </div>
            {[...primary, ...more].map((it) => (
              <Link
                key={it.href}
                href={it.href}
                onClick={() => setOpen(false)}
                className={cn(
                  'rounded-md px-3 py-2 text-sm',
                  isActive(it.href) ? 'bg-white/[0.06] text-white' : 'text-ink-300 hover:bg-white/[0.04] hover:text-white',
                )}
              >
                {it.label}
              </Link>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function SearchBox() {
  const [v, setV] = useState('');
  const [results, setResults] = useState<any[]>([]);
  const [open, setOpen] = useState(false);
  const [highlight, setHighlight] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const t = useTranslations('common');

  // Detect mac so we can render the right modifier in the hint kbd.
  const [isMac, setIsMac] = useState(false);
  useEffect(() => {
    setIsMac(/Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent || ''));
  }, []);

  // Cmd+K (mac) / Ctrl+K (others) focuses the search box from anywhere.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      if (mod && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    setHighlight(0);
    if (!v || v.trim().length < 2) {
      setResults([]);
      return;
    }
    const ctrl = new AbortController();
    const id = setTimeout(async () => {
      try {
        const r = await fetch(`/api-proxy/search/fuzzy?q=${encodeURIComponent(v)}`, {
          signal: ctrl.signal,
        }).then((x) => x.json());
        const data = r?.data || r;
        setResults(Array.isArray(data) ? data.slice(0, 10) : []);
      } catch {
        /* aborted/network */
      }
    }, 180);
    return () => {
      clearTimeout(id);
      ctrl.abort();
    };
  }, [v]);

  const goto = (href: string) => {
    setOpen(false);
    setV('');
    window.location.assign(href);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (!open || results.length === 0) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setHighlight((h) => Math.min(results.length - 1, h + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setHighlight((h) => Math.max(0, h - 1));
    } else if (e.key === 'Enter') {
      const r = results[highlight];
      if (r?.href) {
        e.preventDefault();
        goto(r.href);
      }
    } else if (e.key === 'Escape') {
      setOpen(false);
    }
  };

  return (
    <div className="relative hidden md:block">
      <form
        action="/search"
        className="flex w-56 items-center gap-2 rounded-lg border border-white/10 bg-white/[0.03] px-3 py-1.5 focus-within:border-energy/40 focus-within:shadow-glow xl:w-72"
        onSubmit={() => setOpen(false)}
      >
        <Search size={14} className="text-ink-400" />
        <input
          ref={inputRef}
          name="q"
          value={v}
          onChange={(e) => {
            setV(e.target.value);
            setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setTimeout(() => setOpen(false), 150)}
          onKeyDown={onKeyDown}
          placeholder={t('search')}
          className="w-full bg-transparent text-sm outline-none placeholder:text-ink-400"
          aria-label="Search"
          aria-autocomplete="list"
          aria-controls="search-results"
        />
        <kbd className="hidden select-none rounded border border-white/10 bg-white/[0.03] px-1.5 py-0.5 text-[10px] text-ink-400 xl:inline">
          {isMac ? '⌘K' : 'Ctrl+K'}
        </kbd>
      </form>
      {open && results.length > 0 && (
        <div
          id="search-results"
          role="listbox"
          className="absolute right-0 mt-2 w-96 overflow-hidden rounded-lg border border-white/10 bg-ink-950/95 shadow-xl backdrop-blur-xl"
        >
          {results.map((r, i) => (
            <Link
              key={i}
              href={r.href}
              role="option"
              aria-selected={i === highlight}
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => setHighlight(i)}
              className={cn(
                'flex items-center justify-between gap-3 border-b border-white/5 px-3 py-2 text-xs last:border-0',
                i === highlight ? 'bg-white/[0.06]' : 'hover:bg-white/[0.05]',
              )}
            >
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-ink-100">{r.label}</span>
                {r.subtitle && (
                  <span className="truncate text-[10px] text-ink-500">{r.subtitle}</span>
                )}
              </span>
              <span className="rounded-full bg-white/[0.05] px-2 py-0.5 text-[10px] uppercase text-energy-400">
                {r.kind}
              </span>
            </Link>
          ))}
        </div>
      )}
      {open && v.trim().length >= 2 && results.length === 0 && (
        <div className="absolute right-0 mt-2 w-96 overflow-hidden rounded-lg border border-white/10 bg-ink-950/95 px-3 py-2 text-xs text-ink-400 shadow-xl backdrop-blur-xl">
          No matches for <span className="text-ink-200">"{v}"</span>. Press Enter to
          run full search.
        </div>
      )}
    </div>
  );
}

function LangSwitcher() {
  const switchTo = (loc: string) => {
    document.cookie = `ec-locale=${loc}; path=/; max-age=${60 * 60 * 24 * 365}`;
    window.location.reload();
  };
  return (
    <div className="hidden items-center gap-1 rounded-lg border border-white/10 bg-white/[0.03] px-1.5 py-1 md:flex">
      <Languages size={12} className="text-ink-400" />
      <button onClick={() => switchTo('zh-CN')} className="px-1.5 text-[11px] text-ink-300 hover:text-white">中</button>
      <button onClick={() => switchTo('en')} className="px-1.5 text-[11px] text-ink-300 hover:text-white">EN</button>
    </div>
  );
}
