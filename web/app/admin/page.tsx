import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { decideAuthorizationAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { EvidenceList } from "@/components/evidence";
import { Badge, Card, Field, Input, Loading, Notice, PageTitle, StatusBadge } from "@/components/ui";
import { api } from "@/lib/api";
import { dateTime } from "@/lib/format";
import { requireRole } from "@/lib/session";
import type { Authorization, ListingView } from "@/lib/types";

export const metadata: Metadata = { title: "Review queue" };

type Queue = {
  authorizations: Authorization[];
  pending_listings: ListingView[];
  disputed_listings: ListingView[];
  approved_listings: ListingView[];
};

function ListingRows({ title, listings, empty }: { title: string; listings: ListingView[]; empty: string }) {
  return (
    <section className="mt-12">
      <h2 className="mb-4 text-[22px] font-semibold tracking-tight">
        {title} <span className="text-sm font-normal text-muted">{listings.length}</span>
      </h2>
      <Card className="py-2">
        {listings.length === 0 ? (
          <p className="py-4 text-sm text-muted">{empty}</p>
        ) : (
          <ul className="divide-y divide-line">
            {listings.map((l) => (
              <li key={l.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                <div>
                  <Link href={`/admin/listings/${l.id}`} className="inline-flex min-h-11 items-center font-medium underline underline-offset-4">
                    {l.address}, Apt {l.apartment}
                  </Link>
                  <p className="text-sm text-muted">
                    {l.organization_name} · {l.borough}
                    {l.availability_confirmed_at && ` · Last confirmed: ${dateTime(l.availability_confirmed_at)}`}
                  </p>
                </div>
                <div className="flex flex-wrap gap-2">
                  <StatusBadge status={l.status} />
                  {l.open_disputes > 0 && <Badge tone="bad">Reported</Badge>}
                  <Badge tone={l.public ? "good" : "neutral"}>{l.public ? "Public" : "Not public"}</Badge>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </section>
  );
}

async function QueueView() {
  const { token } = await requireRole("admin");
  const res = await api<Queue>("/admin/queue", { token });
  if (!res.ok) return <Notice tone="bad">{res.error}</Notice>;
  const q = res.data;

  return (
    <>
      <section>
        <h2 className="mb-4 text-[22px] font-semibold tracking-tight">
          Authority to advertise <span className="text-sm font-normal text-muted">{q.authorizations.length}</span>
        </h2>
        {q.authorizations.length === 0 && (
          <Card>
            <p className="text-sm text-muted">No requests waiting.</p>
          </Card>
        )}
        <div className="space-y-4">
          {q.authorizations.map((a) => (
            <Card key={a.id}>
              <h3 className="text-lg font-semibold">{a.organization_name}</h3>
              <p className="text-sm text-muted">
                {a.relationship.replaceAll("_", " ")} · {a.address}, {a.borough}
                {a.hcr_listed ? " · on an HCR building list" : " · not on an HCR building list"}
              </p>
              {a.note && <p className="mt-2 text-sm">Note: {a.note}</p>}
              <div className="mt-3">
                <EvidenceList files={a.evidence} />
              </div>
              <ActionForm action={decideAuthorizationAction} className="mt-4 border-t border-line pt-4">
                <input type="hidden" name="authorization_id" value={a.id} />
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
          ))}
        </div>
      </section>

      <ListingRows title="Reported listings" listings={q.disputed_listings} empty="No open reports." />
      <ListingRows title="Apartments awaiting review" listings={q.pending_listings} empty="Nothing waiting." />
      <ListingRows title="Approved apartments" listings={q.approved_listings} empty="None yet." />
    </>
  );
}

export default function AdminPage() {
  return (
    <div className="mx-auto max-w-4xl">
      <PageTitle title="Review queue" />
      <Suspense fallback={<Loading />}>
        <QueueView />
      </Suspense>
    </div>
  );
}
