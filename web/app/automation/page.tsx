import { notFound } from 'next/navigation';
import { NativeModulePage } from '@/components/native-module';
import { moduleBySlug } from '@/lib/chain-modules';

export const revalidate = 5;

export default function Page() {
  const m = moduleBySlug('automation');
  if (!m) notFound();
  return <NativeModulePage module={m} />;
}
