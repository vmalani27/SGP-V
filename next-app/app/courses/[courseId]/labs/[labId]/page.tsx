'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import LabClient from '@/components/LabClient';
import { getAllItems } from '@/lib/content-utils';
import { useCourse } from '@/lib/use-course';

export default function LabPage() {
  const params = useParams<{ courseId?: string; labId?: string }>();
  const courseId = typeof params?.courseId === 'string' ? params.courseId : '';
  const labId = typeof params?.labId === 'string' ? params.labId : '';

  const { course, loading, error } = useCourse(courseId);

  if (loading) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] items-center justify-center bg-[#090a0c]">
        <div className="flex items-center gap-3 text-zinc-500 font-mono text-xs">
          <div className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-emerald-400 border-t-transparent" />
          <span>Loading lab...</span>
        </div>
      </div>
    );
  }

  if (!course) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] flex-col items-center justify-center gap-3 bg-[#090a0c] text-sm font-mono">
        <div className="text-rose-400">{error || `Course '${courseId}' not found.`}</div>
        <Link href="/dashboard" className="text-zinc-400 underline underline-offset-2 hover:text-zinc-200">
          Back to dashboard
        </Link>
      </div>
    );
  }

  const items = getAllItems(course);
  const idx = items.findIndex((item) => item.id === labId);
  if (idx === -1) {
    return (
      <div className="flex h-[calc(100vh-theme(spacing.14))] flex-col items-center justify-center gap-3 bg-[#090a0c] text-sm font-mono">
        <div className="text-rose-400">Lab &apos;{labId}&apos; not found.</div>
        <Link href={`/courses/${courseId}`} className="text-zinc-400 underline underline-offset-2 hover:text-zinc-200">
          Back to course
        </Link>
      </div>
    );
  }

  const nextItem = items[idx + 1];

  return (
    <LabClient
      key={`${courseId}-${labId}`}
      courseId={courseId}
      labId={labId}
      course={course}
      nextItem={nextItem}
    />
  );
}
