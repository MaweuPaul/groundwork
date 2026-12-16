import { cookies } from 'next/headers';

import { ACCESS_COOKIE } from '@/lib/session';

const API_URL = process.env.API_URL ?? 'http://localhost:8080';

// The download link can't send the API's bearer token, so this passes the request on with it.
// The API names the file; its Content-Disposition is passed through unchanged.
export async function GET(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const token = (await cookies()).get(ACCESS_COOKIE)?.value;
  if (!token) return new Response(null, { status: 401 });

  let res: Response;
  try {
    res = await fetch(
      `${API_URL}/parcels/${encodeURIComponent(id)}/${new URL(request.url).searchParams.has('boundary') ? 'boundary.geojson' : 'export'}`,
      {
        headers: { Authorization: `Bearer ${token}` },
        cache: 'no-store',
      },
    );
  } catch {
    return new Response(null, { status: 502 });
  }
  if (!res.ok) return new Response(null, { status: res.status });

  const headers = new Headers({
    'Content-Type': res.headers.get('Content-Type') ?? 'application/json',
    'Cache-Control': 'no-store',
  });
  const disposition = res.headers.get('Content-Disposition');
  if (disposition) headers.set('Content-Disposition', disposition);

  return new Response(res.body, { headers });
}
