import ChapterPageClient from './ChapterPageClient';

export function generateStaticParams() {
  return [{ courseId: '_', chapterId: '_' }];
}

export default function ChapterPage() {
  return <ChapterPageClient />;
}
