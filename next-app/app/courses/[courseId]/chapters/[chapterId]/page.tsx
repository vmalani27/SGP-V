'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import ChapterClient from '@/components/ChapterClient';
import type { RulerChapter } from '@/components/SlideReader';
import { getPrevNextItems } from '@/lib/content-utils';
import { useCourse } from '@/lib/use-course';

export default function ChapterPage() {
  const params = useParams<{ courseId?: string; chapterId?: string }>();
  const courseId = typeof params?.courseId === 'string' ? params.courseId : '';
  const chapterId = typeof params?.chapterId === 'string' ? params.chapterId : '';

  const { course, loading, error } = useCourse(courseId);

  if (loading) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] items-center justify-center bg-[#0b0c0e]">
        <div className="flex items-center gap-3 text-zinc-500 font-mono text-xs">
          <div className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-zinc-400 border-t-transparent" />
          <span>Loading chapter...</span>
        </div>
      </div>
    );
  }

  if (!course) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] flex-col items-center justify-center gap-3 bg-[#0b0c0e] text-sm font-mono">
        <div className="text-rose-400">{error || `Course '${courseId}' not found.`}</div>
        <Link href="/dashboard" className="text-zinc-400 underline underline-offset-2 hover:text-zinc-200">
          Back to dashboard
        </Link>
      </div>
    );
  }

  const { current, prev, next } = getPrevNextItems(course, chapterId);
  const allChapters = (course.modules ?? []).flatMap((mod) =>
    (mod.chapters ?? []).map((ch) => ({ ...ch, moduleId: mod.id, moduleTitle: mod.title }))
  );
  const chapterData = allChapters.find((ch) => ch.id === chapterId);

  if (!current || !chapterData) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] flex-col items-center justify-center gap-3 bg-[#0b0c0e] text-sm font-mono">
        <div className="text-rose-400">Chapter &apos;{chapterId}&apos; not found.</div>
        <Link href={`/courses/${courseId}`} className="text-zinc-400 underline underline-offset-2 hover:text-zinc-200">
          Back to course
        </Link>
      </div>
    );
  }

  const rulerChapters: RulerChapter[] = allChapters.map((ch, index) => ({
    id: ch.id,
    label: String(index + 1),
    title: ch.title,
    href: `/courses/${courseId}/chapters/${ch.id}`,
    isCurrent: ch.id === chapterId,
  }));

  return (
    <ChapterClient
      courseId={courseId}
      chapterId={chapterId}
      moduleId={chapterData.moduleId}
      chapterDescription={chapterData.description}
      assessment={chapterData.assessment ?? null}
      initialContent={null}
      prevItem={prev}
      nextItem={next}
      rulerChapters={rulerChapters}
    />
  );
}
