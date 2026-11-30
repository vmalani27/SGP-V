'use client';

import { useParams, usePathname } from 'next/navigation';

function cleanSegment(val: unknown): string {
  if (typeof val !== 'string' || !val || val === '_') {
    return '';
  }
  try {
    return decodeURIComponent(val);
  } catch {
    return val;
  }
}

export function useCourseRouteParams() {
  const pathname = usePathname() || '';
  const params = useParams<{ courseId?: string; chapterId?: string; labId?: string }>();

  const parts = pathname.split('/').filter(Boolean);
  let courseId = '';
  let chapterId = '';
  let labId = '';

  if (parts[0] === 'courses' && parts[1]) {
    courseId = cleanSegment(parts[1]);
    if (parts[2] === 'chapters' && parts[3]) {
      chapterId = cleanSegment(parts[3]);
    } else if (parts[2] === 'labs' && parts[3]) {
      labId = cleanSegment(parts[3]);
    }
  }

  return {
    courseId: courseId || cleanSegment(params?.courseId),
    chapterId: chapterId || cleanSegment(params?.chapterId),
    labId: labId || cleanSegment(params?.labId),
  };
}
