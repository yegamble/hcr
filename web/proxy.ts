import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

const API_URL = process.env.API_URL ?? "http://127.0.0.1:8080";

export const config = { matcher: "/listings/:id" };

// A listing page streams, so by the time the page learns an apartment is not
// publishable the 200 status has already been sent. Asking the API here lets a
// withheld listing answer with a real 404. The API alone decides: the page is
// served only on its 200.
export async function proxy(request: NextRequest) {
  // A form posted from a listing page (the report form) calls the API itself,
  // and must still reach it if the listing was withheld in the meantime.
  if (request.method === "POST" && request.headers.has("next-action")) return NextResponse.next();

  const id = request.nextUrl.pathname.split("/")[2] ?? "";
  let status = 404;
  if (/^\d+$/.test(id)) {
    try {
      const res = await fetch(`${API_URL}/api/v1/listings/${id}`, {
        cache: "no-store",
        signal: AbortSignal.timeout(5000),
      });
      status = res.status;
    } catch {
      status = 503;
    }
  }
  if (status === 200) return NextResponse.next();
  if (status !== 404) {
    // The API is down or failing. That is not evidence the apartment is gone,
    // so do not tell search engines it is; show nothing and ask them to retry.
    return new NextResponse("Open Door NYC is temporarily unavailable. Please try again in a minute.", {
      status: 503,
      headers: { "Retry-After": "60", "Cache-Control": "no-store", "Content-Type": "text/plain; charset=utf-8" },
    });
  }
  // No route exists at this path, so the app's own not-found page is served with status 404.
  const res = NextResponse.rewrite(new URL("/listing-not-available", request.url));
  res.headers.set("X-Robots-Tag", "noindex");
  res.headers.set("Cache-Control", "no-store");
  return res;
}
