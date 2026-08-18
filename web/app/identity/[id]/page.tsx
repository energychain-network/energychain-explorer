import { NativeEntityView } from '@/components/native-entity';

export const revalidate = 10;

export default function Page({ params }: { params: { id: string } }) {
  return <NativeEntityView kind="identity" id={decodeURIComponent(params.id)} title="Identity Account" />;
}
