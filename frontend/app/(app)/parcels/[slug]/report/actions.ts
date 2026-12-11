'use server';

import { revalidatePath } from 'next/cache';

import { createParcelShare, revokeParcelShare } from '@/lib/api';

export type ShareActionResult = { ok: true } | { ok: false; error: string };

export async function createShareAction(parcelId: string, reportPath: string): Promise<ShareActionResult> {
  const result = await createParcelShare(parcelId);
  if (!result.ok) return { ok: false, error: result.error };
  revalidatePath(reportPath);
  return { ok: true };
}

export async function revokeShareAction(parcelId: string, shareId: string, reportPath: string): Promise<ShareActionResult> {
  const result = await revokeParcelShare(parcelId, shareId);
  if (!result.ok) return { ok: false, error: result.error };
  revalidatePath(reportPath);
  return { ok: true };
}
