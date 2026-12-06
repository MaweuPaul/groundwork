import { ArrowLeft, Map as MapIcon } from 'lucide-react';
import Link from 'next/link';
import { notFound, redirect } from 'next/navigation';

import ParcelMap from '@/components/features/parcels/parcel-map';
import ImageryTable from '@/components/features/snapshots/imagery-table';
import IntegrityPanel from '@/components/features/snapshots/integrity-panel';
import MeasurementsPanel from '@/components/features/snapshots/measurements-panel';
import MethodologyPanel from '@/components/features/snapshots/methodology-panel';
import ProcessingPanel from '@/components/features/snapshots/processing-panel';
import Border from '@/components/shared/border';
import FlagBadge from '@/components/shared/flag-badge';
import LiveRefresh from '@/components/shared/live-refresh';
import LocalTime from '@/components/shared/local-time';
import StatusBadge from '@/components/shared/status-badge';
import { Button } from '@/components/ui/button';
import { getMethodologies, getParcel, getSnapshot } from '@/lib/api';
import { windowLabel } from '@/lib/methodologies';
import { parcelPath, snapshotPath } from '@/lib/paths';
import type { Snapshot } from '@/lib/types';

// Keep refreshing while the worker is still busy with this snapshot. Its map image is stored
// with the result, so there's nothing to wait for once it completes.
function stillWorking(s: Snapshot) {
  return s.status === 'pending' || s.status === 'processing';
}

export default async function SnapshotPage({ params }: { params: Promise<{ ref: string }> }) {
  const { ref } = await params;

  // The API answers 404 for both a missing snapshot and someone else's.
  const snapshot = await getSnapshot(decodeURIComponent(ref));
  if (!snapshot.ok) {
    if (snapshot.status === 404) notFound();
    throw new Error(snapshot.error);
  }
  const s = snapshot.data;

  // An old UUID link lands on the short URL.
  if (decodeURIComponent(ref) !== s.short_id) redirect(snapshotPath(s));

  const [parcel, methodologies] = await Promise.all([getParcel(s.parcel_short_id), getMethodologies()]);
  if (!parcel.ok) throw new Error(parcel.error);
  if (!methodologies.ok) throw new Error(methodologies.error);

  const methodology = methodologies.data.find(
    (m) => m.slug === s.methodology && m.version === s.methodology_version,
  );
  const parcelHref = parcelPath({ name: s.parcel_name, short_id: s.parcel_short_id });

  return (
    <main className="flex w-full flex-col gap-6 p-6">
      <LiveRefresh active={stillWorking(s)} />

      <Border className="flex flex-wrap items-start justify-between gap-4 p-6">
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2">
            {s.parcel_seq && (
              <span className="rounded-sm bg-primary px-2 py-0.5 font-mono text-micro font-semibold tracking-[0.08em] text-primary-foreground uppercase">
                Record #{s.parcel_seq}
              </span>
            )}
            <StatusBadge status={s.status} />
            {s.flags?.map((f) => <FlagBadge key={f.flag} flag={f} />)}
            {s.completed_at && (
              <span className="font-mono text-micro text-muted-foreground">Sealed <LocalTime iso={s.completed_at} /></span>
            )}
          </div>
          <h1 className="text-display font-semibold tracking-tight">
            Snapshot {windowLabel(s.methodology, s.date_start, s.date_end)}
          </h1>
          <div className="flex flex-wrap items-center gap-2 font-mono text-caption">
            <span className="rounded-sm bg-surface-container px-2 py-1">ID: {s.short_id.toUpperCase()}</span>
            <Link href={parcelHref} className="flex items-center gap-1.5 rounded-sm bg-surface-container px-2 py-1 hover:underline">
              <MapIcon className="size-3.5" />
              Parcel: {s.parcel_name}
            </Link>
          </div>
        </div>
        <Button asChild variant="outline" size="lg">
          <Link href={parcelHref}>
            <ArrowLeft />
            Back to parcel
          </Link>
        </Button>
      </Border>

      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex min-w-0 flex-col gap-6">
          <IntegrityPanel snapshot={s} />

          <div className="grid gap-6 lg:grid-cols-2">
            <Border className="flex flex-col gap-4 p-5">
              <h2 className="flex items-center gap-2 text-h2 font-semibold">
                <MapIcon className="size-5" />
                {s.methodology === 'ndvi-s2-median' ? 'Boundary & NDVI' : 'Boundary'}
              </h2>
              <ParcelMap
                geometry={parcel.data.geometry}
                ndviLayers={
                  s.ndvi_image
                    ? [{ shortId: s.short_id, label: `${s.date_start} → ${s.date_end}`, dateEnd: s.date_end, image: s.ndvi_image }]
                    : []
                }
              />
              {s.status === 'completed' && s.methodology === 'ndvi-s2-median' && !s.ndvi_image && (
                <p className="font-mono text-micro text-muted-foreground">
                  {s.flags?.some((f) => f.flag === 'map_image_failed')
                    ? 'The NDVI image could not be drawn for this snapshot; its measurements are unaffected.'
                    : 'This snapshot has no NDVI image.'}
                </p>
              )}
            </Border>
            <MethodologyPanel snapshot={s} methodology={methodology} />
          </div>

          <MeasurementsPanel snapshot={s} />
          <ImageryTable sources={s.imagery_sources} status={s.status} methodology={s.methodology} />
        </div>

        <div className="xl:sticky xl:top-20 xl:self-start">
          <ProcessingPanel snapshot={s} parcelName={s.parcel_name} methodologies={methodologies.data} />
        </div>
      </div>
    </main>
  );
}
