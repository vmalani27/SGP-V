'use client';

import { Suspense } from 'react';
import { useCourseRouteParams } from '@/lib/route-params';
import CourseSidebar from '@/components/CourseSidebar';

/**
 * Shared client workspace shell for chapter and lab views.
 */
export default function CourseWorkspaceLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const { courseId } = useCourseRouteParams();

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
