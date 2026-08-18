import { NativeEntityView } from '@/components/native-entity';

export const revalidate = 10;

export default function Page({ params }: { params: { id: string } }) {
  return <NativeEntityView kind="assethub_provider" id={decodeURIComponent(params.id)} title="AssetHub Provider" />;
}
