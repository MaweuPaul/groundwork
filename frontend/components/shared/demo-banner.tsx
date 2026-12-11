'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { Clock } from 'lucide-react';

// Shown in a demo sandbox: the visitor's private copy, deleted with everything in it when
// its time is up. Counts down in the browser so the time is in the visitor's own clock.
export default function DemoBanner({ expiresAt }: { expiresAt: string }) {
  const end = new Date(expiresAt).getTime();
  const [now, setNow] = useState<number | null>(null);

  // The server can't know the visitor's clock, so the count starts after hydration.
  useEffect(() => {
    const tick = () => setNow(Date.now());
    const first = setTimeout(tick, 0);
    const timer = setInterval(tick, 30_000);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  }, []);

  const minutes = now === null ? null : Math.max(0, Math.ceil((end - now) / 60_000));
  const left =
    minutes === null ? 'within the hour' : minutes === 0 ? 'now' : minutes === 1 ? 'in 1 minute' : `in ${minutes} minutes`;

  return (
    <div
      role="status"
      className="flex flex-wrap items-center gap-x-2 gap-y-1 bg-warning-container px-4 py-2 text-label text-on-warning-container print:hidden"
    >
      <Clock className="size-4 shrink-0" aria-hidden />
      <span>
        <strong className="font-semibold">Demo sandbox.</strong> This is your own copy, and it&apos;s deleted {left}{' '}
        with everything you add.
      </span>
      <Link href="/register" className="font-semibold underline underline-offset-2">
        Create an account to keep your work
      </Link>
    </div>
  );
}
