import { getRequestConfig } from 'next-intl/server';
import { detectLocale, loadMessages } from '@/lib/i18n';

// Wires next-intl into RSC: each request resolves the locale from cookie /
// Accept-Language and lazily loads the matching message dictionary.
export default getRequestConfig(async () => {
  const locale = detectLocale();
  return {
    locale,
    messages: await loadMessages(locale),
  };
});
