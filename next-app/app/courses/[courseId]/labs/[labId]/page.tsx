import LabPageClient from './LabPageClient';

export function generateStaticParams() {
  return [{ courseId: '_', labId: '_' }];
}

export default function LabPage() {
  return <LabPageClient />;
}
