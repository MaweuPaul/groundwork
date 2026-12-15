import "server-only";

import { cache } from "react";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { ACCESS_COOKIE } from "@/lib/session";
import { visitorHeaders } from "@/lib/visitor";
import type {
  ActivityEvent,
  ChainCheck,
  Methodology,
  NewParcel,
  NewSeries,
  NewSnapshot,
  Parcel,
  PublicReport,
  QueuedSnapshot,
  ReportShare,
  SeriesRef,
  SeriesSummary,
  GroupRef,
  GroupSummary,
  NewGroup,
  Snapshot,
  SnapshotSummary,
  User,
} from "@/lib/types";

const API_URL = process.env.API_URL ?? "http://localhost:8080";

export type ApiResult<T> =
  | { ok: true; data: T }
  | { ok: false; status: number; error: string };

type Options = {
  method?: "GET" | "POST" | "PATCH" | "DELETE";
  body?: unknown;
  public?: boolean;
  headers?: Record<string, string>;
};

export async function api<T>(path: string, options: Options = {}): Promise<ApiResult<T>> {
  const { method = "GET", body, public: isPublic = false } = options;

  const headers: Record<string, string> = { ...options.headers, Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";

  if (!isPublic) {
    const token = (await cookies()).get(ACCESS_COOKIE)?.value;
    if (!token) redirect("/login");
    headers.Authorization = `Bearer ${token}`;
  }

  let res: Response;
  try {
    res = await fetch(`${API_URL}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: "no-store",
    });
  } catch {
    return { ok: false, status: 0, error: "Can't reach the server. Try again in a moment." };
  }

  // redirect() throws, so it must stay outside the try above.
  if (res.status === 401 && !isPublic) redirect("/login");

  const json = await res.json().catch(() => null);
  if (!res.ok) {
    return { ok: false, status: res.status, error: json?.error ?? "Something went wrong." };
  }
  return { ok: true, data: json as T };
}

const id = (value: string) => encodeURIComponent(value);

export const getMe = cache(() => api<User>("/me"));

export const getMethodologies = () => api<Methodology[]>("/methodologies");

export const getParcels = () => api<Parcel[]>("/parcels");

export const getActivity = (limit = 10) => api<ActivityEvent[]>(`/activity?limit=${limit}`);

export const getParcel = (parcelId: string) => api<Parcel>(`/parcels/${id(parcelId)}`);

export const createParcel = (parcel: NewParcel) =>
  api<Parcel>("/parcels", { method: "POST", body: parcel });

export const createSnapshot = (parcelId: string, snapshot: NewSnapshot) =>
  api<QueuedSnapshot>(`/parcels/${id(parcelId)}/snapshots`, { method: "POST", body: snapshot });

export const getSnapshot = (snapshotId: string) => api<Snapshot>(`/snapshots/${id(snapshotId)}`);

export const createSeries = (parcelId: string, series: NewSeries) =>
  api<SeriesRef>(`/parcels/${id(parcelId)}/series`, { method: "POST", body: series });

export const getParcelSeries = (parcelId: string) => api<SeriesSummary[]>(`/parcels/${id(parcelId)}/series`);

export const createGroup = (parcelId: string, group: NewGroup) =>
  api<GroupRef>(`/parcels/${id(parcelId)}/groups`, { method: "POST", body: group });

export const getParcelGroups = (parcelId: string) => api<GroupSummary[]>(`/parcels/${id(parcelId)}/groups`);

export const verifyParcel = (parcelId: string) => api<ChainCheck>(`/parcels/${id(parcelId)}/verify`);

export const getParcelSnapshots = (parcelId: string) =>
  api<SnapshotSummary[]>(`/parcels/${id(parcelId)}/snapshots`);

export const getParcelShares = (parcelId: string) => api<ReportShare[]>(`/parcels/${id(parcelId)}/shares`);

export const createParcelShare = (parcelId: string) =>
  api<ReportShare>(`/parcels/${id(parcelId)}/shares`, { method: "POST" });

export const revokeParcelShare = (parcelId: string, shareId: string) =>
  api<null>(`/parcels/${id(parcelId)}/shares/${id(shareId)}`, { method: "DELETE" });

// Anyone with the link; limited per visitor by the API, so the visitor's address is passed on.
export const getPublicReport = async (token: string) =>
  api<PublicReport>(`/public/reports/${id(token)}`, { public: true, headers: await visitorHeaders() });
