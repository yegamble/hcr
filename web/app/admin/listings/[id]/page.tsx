import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { decideListingAction, recordClaimAction, resolveDisputeAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { EvidenceList } from "@/components/evidence";
import { Badge, Card, Field, Input, Loading, StatusBadge } from "@/components/ui";
import { api } from "@/lib/api";
import { CLAIMS, baths, beds, dateTime, money, reasonText } from "@/lib/format";
import { requireRole } from "@/lib/session";
import type { EvidenceFile, ListingView } from "@/lib/types";

export const metadata: Metadata = { title: "Review apartment" };

type Event = { kind: string; detail: string; actor: string; created_at: string };
type Dispute = {
  id: number;
  reason: string;
  detail: string;
  contact: string;
  status: string;
  resolution_note: string;
  created_at: string;
};
type Detail = { listing: ListingView; evidence: EvidenceFile[]; reviews: Event[]; history: Event[]; disputes: Dispute[] };

function Events({ events }: { events: Event[] }) {
  if (events.length === 0) return <p className="text-sm text-muted">Nothing recorded.</p>;
  return (
    <ol className="space-y-2 text-sm">
      {events.map((e, i) => (
        <li key={i}>
          <span className="text-muted">{dateTime(e.created_at)}</span> ·{" "}
          <span className="font-medium">{e.kind.replaceAll("_", " ")}</span>
          {e.detail && ` · ${e.detail}`}
          {e.actor && <span className="text-muted"> · {e.actor}</span>}
        </li>
      ))}
    </ol>
  );
}

async function Review({ params }: { params: PageProps<"/admin/listings/[id]">["params"] }) {
  const { token } = await requireRole("admin");
  const { id } = await params;
  if (!/^\d+$/.test(id)) notFound();
  const res = await api<Detail>(`/admin/listings/${id}`, { token });
  if (!res.ok) notFound();
  const { listing: l, evidence, reviews, history, disputes } = res.data;

  return (
    <div className="space-y-6">
      <header>
        <p className="text-sm text-muted">
          {l.organization_name} · authorization <StatusBadge status={l.authorization_status} />
        </p>
        <h1 className="mt-2 font-serif text-4xl tracking-[-1px]">
          {l.address}, Apt {l.apartment}
        </h1>
        <p className="mt-2 text-muted">
          {l.borough} {l.zip} · {beds(l.bedrooms)} · {baths(l.bathrooms)} · {money(l.monthly_rent_cents)} / month
        </p>
        <div className="mt-3 flex flex-wrap gap-2">
          <StatusBadge status={l.status} />
          <Badge tone={l.public ? "good" : "neutral"}>{l.public ? "Public now" : "Not public"}</Badge>
        </div>
      </header>

      {!l.public && l.withheld_reasons.length > 0 && (
        <div className="rounded-xl bg-warn-soft px-4 py-3 text-sm text-warn">
          <p className="font-semibold">Withheld from renters because</p>
          <ul className="mt-1 list-disc pl-5">
            {l.withheld_reasons.map((r) => (
              <li key={r}>{reasonText(r)}</li>
            ))}
          </ul>
        </div>
      )}

      {disputes.length > 0 && (
        <Card>
          <h2 className="text-lg font-semibold">Reports</h2>
          <ul className="mt-3 divide-y divide-line">
            {disputes.map((d) => (
              <li key={d.id} className="py-4">
                <p className="text-sm">
                  <span className="font-medium">{d.reason.replaceAll("_", " ")}</span>{" "}
                  <span className="text-muted">· {dateTime(d.created_at)}</span> <StatusBadge status={d.status} />
                </p>
                {d.detail && <p className="mt-1 whitespace-pre-line text-sm">{d.detail}</p>}
                {d.contact && <p className="mt-1 text-sm text-muted">Contact: {d.contact}</p>}
                {d.resolution_note && <p className="mt-1 text-sm text-muted">Resolution: {d.resolution_note}</p>}
                {d.status === "open" && (
                  <ActionForm action={resolveDisputeAction} className="mt-3">
                    <input type="hidden" name="dispute_id" value={d.id} />
                    <Field label="Resolution note (required)">
                      <Input name="note" required maxLength={500} />
                    </Field>
                    <div className="mt-3 flex flex-wrap gap-2">
                      <Submit name="outcome" value="dismissed" tone="secondary">
                        Dismiss report
                      </Submit>
                      <Submit name="outcome" value="upheld" tone="danger">
                        Uphold and withdraw listing
                      </Submit>
                    </div>
                  </ActionForm>
                )}
              </li>
            ))}
          </ul>
        </Card>
      )}

      <Card>
        <h2 className="text-lg font-semibold">Manager&apos;s statement</h2>
        <p className="mt-2 text-sm">
          Attested vacant, in possession for a new tenancy, and ready: {l.attested_at ? dateTime(l.attested_at) : "no"}.
        </p>
        <p className="mt-1 text-sm">
          Last confirmed: {l.availability_confirmed_at ? dateTime(l.availability_confirmed_at) : "never"}. Your review
          does not change this time.
        </p>
        <dl className="mt-3 grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
          <div>Broker fee to tenant: {money(l.tenant_broker_fee_cents)}</div>
          <div>Application fee: {money(l.application_fee_cents)}</div>
          <div>Security deposit: {money(l.security_deposit_cents)}</div>
          <div>Other fees: {l.other_fees || "none"}</div>
        </dl>
        {l.description && <p className="mt-3 whitespace-pre-line text-sm text-muted">{l.description}</p>}
      </Card>

      <Card>
        <h2 className="text-lg font-semibold">Checks</h2>
        <p className="mt-1 text-sm text-muted">
          Record each from the documents. All five must pass before approval. You are reviewing documents, not
          inspecting the apartment.
        </p>
        <ul className="mt-2 divide-y divide-line">
          {CLAIMS.map((c) => (
            <li key={c.key} className="py-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="font-medium">{c.label}</h3>
                <StatusBadge status={l.claims[c.key] ?? "pending"} />
              </div>
              <p className="text-sm text-muted">{c.help}</p>
              <div className="mt-2">
                <EvidenceList files={evidence.filter((e) => e.claim === c.key)} />
              </div>
              <ActionForm action={recordClaimAction} className="mt-3">
                <input type="hidden" name="listing_id" value={l.id} />
                <input type="hidden" name="claim" value={c.key} />
                <Field label={`Note on “${c.label}”`}>
                  <Input name="note" maxLength={500} />
                </Field>
                <div className="mt-3 flex flex-wrap gap-2">
                  <Submit name="outcome" value="passed" tone="secondary">
                    Passed
                  </Submit>
                  <Submit name="outcome" value="failed" tone="danger">
                    Failed
                  </Submit>
                </div>
              </ActionForm>
            </li>
          ))}
        </ul>
      </Card>

      {l.status === "pending_review" && (
        <Card>
          <h2 className="text-lg font-semibold">Decision</h2>
          <ActionForm action={decideListingAction} className="mt-3">
            <input type="hidden" name="listing_id" value={l.id} />
            <Field label="Note (required to reject)">
              <Input name="note" maxLength={500} />
            </Field>
            <div className="mt-3 flex flex-wrap gap-2">
              <Submit name="decision" value="approved">
                Approve
              </Submit>
              <Submit name="decision" value="rejected" tone="danger">
                Reject
              </Submit>
            </div>
          </ActionForm>
        </Card>
      )}

      <Card>
        <h2 className="mb-3 text-lg font-semibold">Review record</h2>
        <Events events={reviews} />
        <h2 className="mb-3 mt-6 text-lg font-semibold">Listing history</h2>
        <Events events={history} />
      </Card>
    </div>
  );
}

export default function AdminListingPage({ params }: PageProps<"/admin/listings/[id]">) {
  return (
    <div className="mx-auto max-w-3xl">
      <p className="mb-6">
        <Link href="/admin" className="inline-flex min-h-11 items-center text-sm text-muted underline underline-offset-4">
          ← Review queue
        </Link>
      </p>
      <Suspense fallback={<Loading />}>
        <Review params={params} />
      </Suspense>
    </div>
  );
}
