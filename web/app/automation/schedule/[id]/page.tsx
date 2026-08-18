import { NativeEntityView } from '@/components/native-entity';

export const revalidate = 10;

export default function Page({ params }: { params: { id: string } }) {
  return <NativeEntityView kind="automation_schedule" id={decodeURIComponent(params.id)} title="Schedule" />;
}
