import { NativeEntityView } from '@/components/native-entity';

export const revalidate = 10;

export default function Page({ params }: { params: { id: string } }) {
  return <NativeEntityView kind="offering" id={decodeURIComponent(params.id)} title="Offering" />;
}
