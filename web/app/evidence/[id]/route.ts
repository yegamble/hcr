import { apiUrl } from "@/lib/api";
import { sessionToken } from "@/lib/session";

// Private evidence never has a public URL. This streams a file through the
// signed-in session; the API decides who may read it.
export async function GET(_: Request, ctx: RouteContext<"/evidence/[id]">) {
  const { id } = await ctx.params;
  const token = await sessionToken();
  if (!token || !/^\d+$/.test(id)) return new Response("Not found", { status: 404 });

  const res = await fetch(apiUrl(`/evidence/${id}/file`), {
    headers: { Authorization: `Bearer ${token}` },
    cache: "no-store",
  });
  if (!res.ok || !res.body) return new Response("Not found", { status: 404 });

  return new Response(res.body, {
    headers: {
      "Content-Type": res.headers.get("Content-Type") ?? "application/octet-stream",
      "Content-Disposition": res.headers.get("Content-Disposition") ?? "attachment",
      "Cache-Control": "private, no-store",
      "X-Content-Type-Options": "nosniff",
    },
  });
}
