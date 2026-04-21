import type { Metadata } from 'next';
import { NextIntlClientProvider } from 'next-intl';
import { Header } from '@/components/header';
import { Footer } from '@/components/footer';
import { detectLocale, loadMessages } from '@/lib/i18n';
import './globals.css';

export const metadata: Metadata = {
  title: {
    default: 'EnergyChain Explorer',
    template: '%s · EnergyChain Explorer',
  },
  description:
    'Production-grade block explorer for EnergyChain — Cosmos + EVM in one place.',
  metadataBase: new URL(process.env.NEXT_PUBLIC_EXPLORER_URL || 'http://localhost:3000'),
};

export default async function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const locale = detectLocale();
  const messages = await loadMessages(locale);
  return (
    <html lang={locale} className="dark">
      <body className="min-h-screen">
        <NextIntlClientProvider locale={locale} messages={messages}>
          <Header />
          <main className="mx-auto max-w-7xl px-4 pb-12 pt-6 md:px-6">{children}</main>
          <Footer />
        </NextIntlClientProvider>
      </body>
    </html>
  );
}
