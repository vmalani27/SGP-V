'use client';

import { useEffect } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';

export default function HomePage() {
  const router = useRouter();

  useEffect(() => {
    router.replace('/dashboard');
  }, [router]);

  return (
    <div className="min-h-screen flex items-center justify-center bg-[#090a0f] text-zinc-400 font-mono text-xs">
      <div className="flex items-center gap-3">
        <div className="h-4 w-4 animate-spin rounded-full border-2 border-zinc-400 border-t-transparent" />
        <span>
          Redirecting to{' '}
          <Link href="/dashboard" className="text-zinc-200 underline underline-offset-2">
            dashboard
          </Link>
          ...
        </span>
      </div>
    </div>
  );
}
