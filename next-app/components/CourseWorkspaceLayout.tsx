'use client';

import { Suspense } from 'react';
import { useParams } from 'next/navigation';
import CourseSidebar from '@/components/CourseSidebar';

/**
 * Shared client workspace shell for chapter and lab views.
 */
export default function CourseWorkspaceLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const params = useParams<{ courseId?: string }>();
  const courseId = typeof params?.courseId === 'string' ? params.courseId : '';

  return (
    <div className="flex h-[calc(100vh-theme(spacing.12))] w-full overflow-hidden bg-[#090a0f]">
      {/* Single Sidebar instance docked on left */}
      <Suspense fallback={null}>
        <CourseSidebar courseIdParam={courseId} />
      </Suspense>

      {/* Workspace Pane */}
      <main className="flex-1 overflow-hidden bg-[#090a0f] flex flex-col relative">
        {children}
      </main>
    </div>
  );
}
