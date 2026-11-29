import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { listingStatusAction, reconfirmLinkAction, requestAuthorizationAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { EvidenceList, EvidenceUpload } from "@/components/evidence";
import { Badge, Card, Field, Input, Loading, Notice, PageTitle, Select, StatusBadge, buttonClass } from "@/components/ui";
import { api } from "@/lib/api";
import { CLAIMS, dateTime, money, reasonText } from "@/lib/format";
import { requireRole } from "@/lib/session";
import type { Authorization, Building, ListingView } from "@/lib/types";

export const metadata: Metadata = { title: "Dashboard" };

function ListingCard({ l }: { l: ListingView }) {
  const open = l.status === "approved" || l.status === "reserved";
  return (
    <Card>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="text-lg font-semibold">
            {l.address}, Apt {l.apartment}
          </h3>
          <p className="text-sm text-muted">
            {l.borough} · {money(l.monthly_rent_cents)} / month
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <StatusBadge status={l.status} />
          <Badge tone={l.public ? "good" : "neutral"}>{l.public ? "Shown to renters" : "Not shown to renters"}</Badge>
        </div>
      </div>

      {!l.public && l.withheld_reasons.length > 0 && (
        <div className="mt-4 rounded-xl bg-warn-soft px-4 py-3 text-sm text-warn">
          <p className="font-semibold">Why renters cannot see it</p>
          <ul className="mt-1 list-disc pl-5">
            {l.withheld_reasons.map((r) => (
              <li key={r}>{reasonText(r)}</li>
            ))}
          </ul>
        </div>
      )}

      <dl className="mt-4 grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
        <div>
          <dt className="inline text-muted">Last confirmed: </dt>
          <dd className="inline font-medium">
            {l.availability_confirmed_at ? dateTime(l.availability_confirmed_at) : "Never"}
          </dd>
        </div>
        <div>
          <dt className="inline text-muted">Confirmation runs out: </dt>
          <dd className="inline font-medium">
            {l.confirmation_expires_at ? dateTime(l.confirmation_expires_at) : "—"}
          </dd>
        </div>
      </dl>

      <ul className="mt-4 flex flex-wrap gap-2">
        {CLAIMS.map((c) => (
          <li key={c.key}>
            <Badge tone={l.claims[c.key] === "passed" ? "good" : l.claims[c.key] === "failed" ? "bad" : "neutral"}>
              {c.label}: {l.claims[c.key] ?? "not reviewed"}
            </Badge>
          </li>
        ))}
      </ul>

      {open && (
        <div className="mt-5 space-y-4 border-t border-line pt-5">
          <ActionForm action={listingStatusAction}>
            <input type="hidden" name="listing_id" value={l.id} />
            <div className="flex flex-wrap gap-2">
              <Submit name="action" value="confirm">
                Still vacant and available
              </Submit>
              <Submit name="action" value="reserved" tone="secondary">
                Reserved
              </Submit>
              <Submit name="action" value="leased" tone="secondary">
                Leased
              </Submit>
              <Submit name="action" value="withdrawn" tone="secondary">
                Withdraw
              </Submit>
            </div>
          </ActionForm>
          <ActionForm action={reconfirmLinkAction}>
            <input type="hidden" name="listing_id" value={l.id} />
            <Submit tone="secondary">Create a reconfirm link</Submit>
            <p className="mt-2 text-xs text-muted">
              A private link for whoever checks the apartment, so they can confirm without signing in.
            </p>
          </ActionForm>
        </div>
      )}

      {l.status === "pending_review" && (
        <details className="mt-5 border-t border-line pt-3">
          <summary className="min-h-11 cursor-pointer content-center text-sm font-medium">
            Upload a supporting document
          </summary>
          <div className="mt-3">
            <EvidenceUpload listingId={l.id} />
          </div>
        </details>
      )}
    </Card>
  );
}

async function Dashboard({ searchParams }: { searchParams: PageProps<"/manager">["searchParams"] }) {
  const { token, user } = await requireRole("manager");
  const sp = await searchParams;
  const q = typeof sp.q === "string" ? sp.q.trim() : "";

  const [listings, auths, found] = await Promise.all([
    api<{ listings: ListingView[] }>("/manager/listings", { token }),
    api<{ authorizations: Authorization[] }>("/manager/authorizations", { token }),
    q.length >= 3
      ? api<{ buildings: Building[] }>(`/manager/buildings?q=${encodeURIComponent(q)}`, { token })
      : null,
  ]);
  const myListings = listings.ok ? listings.data.listings : [];
  const myAuths = auths.ok ? auths.data.authorizations : [];
  const requested = new Set(myAuths.map((a) => a.building_id));
  const canList = myAuths.some((a) => a.status === "approved");
  const inReview = myAuths.some((a) => a.status === "pending");

  return (
    <>
      <PageTitle title="Dashboard" lead={user.organization_name ?? user.email} />
      {sp.submitted && (
        <Notice>
          Submitted for review. Upload documents for each check below; the apartment is not shown to renters until a
          reviewer approves it.
        </Notice>
      )}

      <section aria-labelledby="listings-h" className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="listings-h" className="text-[22px] font-semibold tracking-tight">
            Your apartments
          </h2>
          {canList && (
            <Link href="/manager/listings/new" className={buttonClass()}>
              Submit an apartment
            </Link>
          )}
        </div>
        {myListings.length === 0 ? (
          <Card>
            <p className="text-sm text-muted">
              {canList
                ? "Nothing submitted yet."
                : inReview
                  ? "Your authorization request is in review. You can submit vacant apartments once it is approved."
                  : "First request authorization for a building below. Once it is approved you can submit vacant apartments in it."}
            </p>
          </Card>
        ) : (
          myListings.map((l) => <ListingCard key={l.id} l={l} />)
        )}
      </section>

      <section aria-labelledby="auth-h" className="mt-12 space-y-4">
        <h2 id="auth-h" className="text-[22px] font-semibold tracking-tight">
          Buildings you may advertise
        </h2>
        {!auths.ok && (
          <Card>
            <p className="text-sm text-bad">{auths.error} Your buildings could not be loaded. Try again shortly.</p>
          </Card>
        )}
        {auths.ok && myAuths.length === 0 && (
          <Card>
            <p className="text-sm text-muted">No buildings yet.</p>
          </Card>
        )}
        {myAuths.map((a) => (
          <Card key={a.id}>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h3 className="text-lg font-semibold">{a.address}</h3>
                <p className="text-sm text-muted">
                  {a.borough} · {a.relationship.replaceAll("_", " ")}
                </p>
              </div>
              <StatusBadge status={a.status} />
            </div>
            {a.review_note && <p className="mt-3 text-sm">Reviewer note: {a.review_note}</p>}
            <div className="mt-4">
              <EvidenceList files={a.evidence} />
            </div>
            {a.status === "pending" && (
              <div className="mt-4 border-t border-line pt-4">
                <p className="mb-3 text-sm text-muted">
                  Upload proof of your authority: a deed, management agreement, or the owner&apos;s signed listing
                  authorization.
                </p>
                <EvidenceUpload authorizationId={a.id} />
              </div>
            )}
          </Card>
        ))}

        <Card>
          <h3 className="text-lg font-semibold">Add a building</h3>
          <form method="get" className="mt-3 flex flex-wrap items-end gap-3">
            <div className="min-w-[220px] flex-1">
              <Field label="Search by street address" hint="At least 3 characters.">
                <Input name="q" defaultValue={q} minLength={3} required />
              </Field>
            </div>
            <button type="submit" className={buttonClass("secondary")}>
              Search
            </button>
          </form>
          {found && !found.ok && <p className="mt-4 text-sm text-bad">{found.error}</p>}
          {found?.ok && found.data.buildings.length === 0 && (
            <p className="mt-4 text-sm text-muted">
              No building matches. Buildings are loaded from HCR&apos;s published lists, which do not cover every building or say which apartments are stabilized. Contact us if yours is missing.
            </p>
          )}
          {found?.ok && (
            <ul className="mt-4 divide-y divide-line">
              {found.data.buildings.map((b) => (
                <li key={b.id} className="py-4">
                  <p className="font-medium">
                    {b.address}, {b.borough} {b.zip}
                  </p>
                  {requested.has(b.id) ? (
                    <p className="mt-1 text-sm text-muted">Already requested.</p>
                  ) : (
                    <ActionForm action={requestAuthorizationAction} className="mt-3 grid gap-3 sm:grid-cols-3 sm:items-end">
                      <input type="hidden" name="building_id" value={b.id} />
                      <Field label="Your relationship">
                        <Select name="relationship" required defaultValue="managing_agent">
                          <option value="owner">Owner</option>
                          <option value="managing_agent">Managing agent</option>
                          <option value="authorized_broker">Broker authorized by the owner</option>
                        </Select>
                      </Field>
                      <Field label="Note for the reviewer (optional)">
                        <Input name="note" maxLength={500} />
                      </Field>
                      <Submit tone="secondary">Request authorization</Submit>
                    </ActionForm>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </section>
    </>
  );
}

export default function ManagerPage({ searchParams }: PageProps<"/manager">) {
  return (
    <div className="mx-auto max-w-4xl">
      <Suspense fallback={<Loading />}>
        <Dashboard searchParams={searchParams} />
      </Suspense>
    </div>
  );
}
