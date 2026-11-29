import type { Metadata } from "next";
import { Suspense } from "react";
import { reconfirmAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { Card, Loading, StatusBadge } from "@/components/ui";
import { api } from "@/lib/api";
import { dateTime } from "@/lib/format";

// The token is the credential, so it must never leak through a Referer header
// or a search index.
export const metadata: Metadata = {
  title: "Confirm availability",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
};

type Reconfirm = {
  address: string;
  apartment: string;
  status: string;
  availability_confirmed_at: string | null;
  confirmation_expires_at: string | null;
  public: boolean;
};

async function Reconfirm({ params }: { params: PageProps<"/reconfirm/[token]">["params"] }) {
  const { token } = await params;
  const res = await api<Reconfirm>(`/reconfirm/${encodeURIComponent(token)}`);
  if (!res.ok) {
    return (
      <Card>
        <h1 className="text-2xl font-semibold tracking-tight">This link is no longer valid</h1>
        <p className="mt-3 text-sm text-muted">
          A newer link may have replaced it. Sign in to your dashboard to update the listing or create a new link.
        </p>
      </Card>
    );
  }
  const l = res.data;
  const open = l.status === "approved" || l.status === "reserved";

  return (
    <Card>
      <p className="text-sm text-muted">Availability check</p>
      <h1 className="mt-1 font-serif text-3xl tracking-[-0.5px]">
        {l.address}, Apt {l.apartment}
      </h1>
      <dl className="mt-5 space-y-2 text-sm">
        <div className="flex items-center gap-2">
          <dt className="text-muted">Status:</dt>
          <dd>
            <StatusBadge status={l.status} />
          </dd>
        </div>
        <div className="flex gap-2">
          <dt className="text-muted">Shown to renters now:</dt>
          <dd className="font-medium">{l.public ? "Yes" : "No"}</dd>
        </div>
        {l.availability_confirmed_at && (
          <div className="flex gap-2">
            <dt className="text-muted">Last confirmed:</dt>
            <dd className="font-medium">{dateTime(l.availability_confirmed_at)}</dd>
          </div>
        )}
        {l.confirmation_expires_at && (
          <div className="flex gap-2">
            <dt className="text-muted">Confirmation runs out:</dt>
            <dd className="font-medium">{dateTime(l.confirmation_expires_at)}</dd>
          </div>
        )}
      </dl>

      {open ? (
        <ActionForm action={reconfirmAction} className="mt-6">
          <input type="hidden" name="token" value={token} />
          <p className="text-sm leading-relaxed">
            Is this apartment still vacant and available for a new tenant, right now? Only confirm if you know it is.
          </p>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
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
              Withdrawn
            </Submit>
          </div>
          <p className="mt-4 text-xs leading-relaxed text-muted">
            Reserved, leased and withdrawn take the listing down immediately. Leased and withdrawn are final.
          </p>
        </ActionForm>
      ) : (
        <p className="mt-6 rounded-xl bg-field px-4 py-3 text-sm">
          This listing is closed, so there is nothing more to confirm.
        </p>
      )}
    </Card>
  );
}

export default function ReconfirmPage({ params }: PageProps<"/reconfirm/[token]">) {
  return (
    <div className="mx-auto max-w-xl">
      <Suspense fallback={<Loading />}>
        <Reconfirm params={params} />
      </Suspense>
    </div>
  );
}
