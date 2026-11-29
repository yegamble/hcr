"use server";

import { refresh } from "next/cache";
import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { api, type ApiResult } from "@/lib/api";
import { clearSession, sessionToken, setSession, type User } from "@/lib/session";
import type { FormState } from "@/lib/types";

const text = (fd: FormData, key: string) => String(fd.get(key) ?? "").trim();
const int = (fd: FormData, key: string) => Number.parseInt(text(fd, key), 10) || 0;
// Dollar amounts are entered by people; the API works in cents.
const cents = (fd: FormData, key: string) => Math.round((Number.parseFloat(text(fd, key)) || 0) * 100);

const forwardedFor = async () => (await headers()).get("x-forwarded-for");

function result(res: ApiResult<unknown>, ok: string): FormState {
  if (!res.ok) return { error: res.error, problems: res.problems };
  refresh();
  return { ok };
}

async function startSession(res: ApiResult<{ token: string }>): Promise<FormState> {
  if (!res.ok) return { error: res.error, problems: res.problems };
  await setSession(res.data.token);
  const me = await api<User>("/me", { token: res.data.token });
  redirect(me.ok && me.data.role === "admin" ? "/admin" : "/manager");
}

export async function loginAction(_: FormState, fd: FormData): Promise<FormState> {
  return startSession(
    await api("/auth/login", {
      body: { email: text(fd, "email"), password: String(fd.get("password") ?? "") },
      forwardedFor: await forwardedFor(),
    }),
  );
}

export async function signupAction(_: FormState, fd: FormData): Promise<FormState> {
  return startSession(
    await api("/auth/signup", {
      body: {
        email: text(fd, "email"),
        password: String(fd.get("password") ?? ""),
        organization_name: text(fd, "organization_name"),
        organization_kind: text(fd, "organization_kind"),
      },
      forwardedFor: await forwardedFor(),
    }),
  );
}

export async function logoutAction() {
  const token = await sessionToken();
  if (token) await api("/auth/logout", { method: "POST", token });
  await clearSession();
  redirect("/");
}

// ---- renters and reconfirm links (no account) ----

export async function reportAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/listings/${int(fd, "listing_id")}/reports`, {
    body: { reason: text(fd, "reason"), detail: text(fd, "detail"), contact: text(fd, "contact") },
    forwardedFor: await forwardedFor(),
  });
  if (!res.ok) return { error: res.error, problems: res.problems };
  // The listing is withheld from this moment, so its page no longer exists.
  redirect("/?reported=1");
}

export async function reconfirmAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/reconfirm/${encodeURIComponent(text(fd, "token"))}`, { body: { action: text(fd, "action") } });
  return result(res, "Recorded. Thank you.");
}

// ---- managers ----

export async function requestAuthorizationAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api("/manager/authorizations", {
    token: await sessionToken(),
    body: { building_id: int(fd, "building_id"), relationship: text(fd, "relationship"), note: text(fd, "note") },
  });
  return result(res, "Authorization requested. Upload your supporting document below.");
}

export async function submitListingAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api("/manager/listings", {
    token: await sessionToken(),
    body: {
      building_id: int(fd, "building_id"),
      apartment: text(fd, "apartment"),
      bedrooms: int(fd, "bedrooms"),
      bathrooms: Number.parseFloat(text(fd, "bathrooms")) || 0,
      monthly_rent_cents: cents(fd, "monthly_rent"),
      tenant_broker_fee_cents: cents(fd, "tenant_broker_fee"),
      application_fee_cents: cents(fd, "application_fee"),
      security_deposit_cents: cents(fd, "security_deposit"),
      other_fees: text(fd, "other_fees"),
      description: text(fd, "description"),
      contact_email: text(fd, "contact_email"),
      attest_vacant: fd.get("attest_vacant") === "on",
      attest_possession: fd.get("attest_possession") === "on",
      attest_ready: fd.get("attest_ready") === "on",
    },
  });
  if (!res.ok) return { error: res.error, problems: res.problems };
  redirect("/manager?submitted=1");
}

export async function listingStatusAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/manager/listings/${int(fd, "listing_id")}/status`, {
    token: await sessionToken(),
    body: { action: text(fd, "action") },
  });
  return result(res, "Updated.");
}

export async function reconfirmLinkAction(_: FormState, fd: FormData): Promise<FormState> {
  // The Host header is whatever the browser sent, so a deployment must name its own address.
  if (!process.env.PUBLIC_ORIGIN && process.env.NODE_ENV === "production") {
    return { error: "Links are not set up on this site yet (PUBLIC_ORIGIN is missing). Use the dashboard to confirm." };
  }
  const res = await api<{ token: string }>(`/manager/listings/${int(fd, "listing_id")}/reconfirm-link`, {
    method: "POST",
    token: await sessionToken(),
  });
  if (!res.ok) return { error: res.error, problems: res.problems };
  const h = await headers();
  const origin = process.env.PUBLIC_ORIGIN ?? `${h.get("x-forwarded-proto") ?? "http"}://${h.get("host")}`;
  return {
    ok: "New link created. It is shown once and replaces any earlier link. Anyone holding it can update this listing.",
    link: `${origin}/reconfirm/${res.data.token}`,
  };
}

export async function uploadEvidenceAction(_: FormState, fd: FormData): Promise<FormState> {
  const file = fd.get("file");
  if (!(file instanceof File) || file.size === 0) return { error: "Choose a file to upload." };
  const form = new FormData();
  form.set("claim", text(fd, "claim"));
  for (const key of ["listing_id", "authorization_id"]) if (fd.get(key)) form.set(key, text(fd, key));
  form.set("file", file, file.name);
  return result(await api("/manager/evidence", { token: await sessionToken(), form }), "Document uploaded.");
}

// ---- reviewers ----

export async function decideAuthorizationAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/admin/authorizations/${int(fd, "authorization_id")}/decision`, {
    token: await sessionToken(),
    body: { decision: text(fd, "decision"), note: text(fd, "note") },
  });
  return result(res, "Recorded.");
}

export async function recordClaimAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/admin/listings/${int(fd, "listing_id")}/claims`, {
    token: await sessionToken(),
    body: { claim: text(fd, "claim"), outcome: text(fd, "outcome"), note: text(fd, "note") },
  });
  return result(res, "Recorded.");
}

export async function decideListingAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/admin/listings/${int(fd, "listing_id")}/decision`, {
    token: await sessionToken(),
    body: { decision: text(fd, "decision"), note: text(fd, "note") },
  });
  return result(res, "Decision recorded.");
}

export async function resolveDisputeAction(_: FormState, fd: FormData): Promise<FormState> {
  const res = await api(`/admin/disputes/${int(fd, "dispute_id")}/resolve`, {
    token: await sessionToken(),
    body: { outcome: text(fd, "outcome"), note: text(fd, "note") },
  });
  return result(res, "Report resolved.");
}
