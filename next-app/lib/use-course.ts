'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { ContentCourse } from '@/lib/content-types';

/**
 * Fetches a full course definition client-side via /api/local-content/courses/[courseId].
 */
export function useCourse(courseId: string) {
  const [course, setCourse] = useState<ContentCourse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!courseId) {
      setCourse(null);
      setLoading(false);
      return;
    }

    let active = true;
    setLoading(true);
    setError(null);

    api.courses
      .get(courseId)
      .then((data) => {
        if (!active) return;
        setCourse((data as unknown as ContentCourse) ?? null);
      })
      .catch((err) => {
        if (!active) return;
        setCourse(null);
        setError(err instanceof Error ? err.message : 'Failed to load course');
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
    };
  }, [courseId]);

  return { course, loading, error };
}
