import "server-only";

import { headers } from "next/headers";

const PROXY_SECRET = process.env.PROXY_SECRET;

// The API rate-limits some requests per visitor, but these requests come from this server,
// so it passes the visitor's address on, with the secret that makes the API trust it.
// Vercel sets x-forwarded-for itself, so the browser can't choose it.
export async function visitorHeaders(): Promise<Record<string, string>> {
  if (!PROXY_SECRET) return {};
  const incoming = await headers();
  const ip = incoming.get("x-real-ip") ?? incoming.get("x-forwarded-for")?.split(",")[0]?.trim();
  return ip ? { "X-Client-IP": ip, "X-Proxy-Secret": PROXY_SECRET } : {};
}
