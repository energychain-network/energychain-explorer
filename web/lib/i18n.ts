import { cookies, headers } from 'next/headers';

export const locales = ['zh-CN', 'en'] as const;
export type Locale = (typeof locales)[number];
export const defaultLocale: Locale = 'zh-CN';

const COOKIE = 'ec-locale';

export function detectLocale(): Locale {
  // Cookie wins (explicit user choice).
  const c = cookies().get(COOKIE)?.value;
  if (c && (locales as readonly string[]).includes(c)) return c as Locale;
  // Otherwise sniff Accept-Language for zh* fallback.
  const h = headers().get('accept-language') || '';
  if (/^zh/i.test(h)) return 'zh-CN';
  if (/^en/i.test(h)) return 'en';
  return defaultLocale;
}

export async function loadMessages(locale: Locale) {
  return (await import(`@/messages/${locale}.json`)).default;
}
