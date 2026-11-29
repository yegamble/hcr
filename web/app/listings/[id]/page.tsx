import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { reportAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { Icon, PhotoPlaceholder } from "@/components/icon";
import { Card, buttonClass, Field, Input, Loading, Select, Textarea } from "@/components/ui";
import { api } from "@/lib/api";
import { baths, beds, dateTime, money } from "@/lib/format";
import type { PublicListing } from "@/lib/types";

export const metadata: Metadata = { title: "Apartment" };

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-6 border-b border-line py-3 last:border-0">
      <dt className="text-muted">{label}</dt>
      <dd className="text-right font-medium">{value}</dd>
    </div>
  );
}

async function Listing({ params }: { params: PageProps<"/listings/[id]">["params"] }) {
  const { id } = await params;
  if (!/^\d+$/.test(id)) notFound();
  const res = await api<PublicListing>(`/listings/${id}`);
  // The API answers 404 for anything not publishable at this moment.
  if (!res.ok) notFound();
  const l = res.data;

  return (
    <div className="grid gap-6 lg:grid-cols-3">
      <div className="space-y-6 lg:col-span-2">
        <PhotoPlaceholder className="h-56 overflow-hidden rounded-2xl sm:h-72" />
        <header>
          <p className="text-muted">
            {l.borough} {l.zip}
          </p>
          <h1 className="mt-1 font-serif text-4xl tracking-[-1px] sm:text-[44px]">
            {l.address}, Apt {l.apartment}
          </h1>
          <p className="mt-2 text-xl">
            {beds(l.bedrooms)} · {baths(l.bathrooms)}
          </p>
        </header>

        <section className="space-y-3 rounded-xl bg-good-soft p-5 text-sm">
          <h2 className="font-semibold">What was confirmed, and by whom</h2>
          <ul className="space-y-2">
            {l.labels.map((label) => (
              <li key={label} className="flex items-center gap-2 text-good">
                <Icon name="check" className="h-4 w-4" />
                {label}
              </li>
            ))}
          </ul>
          <p>
            <span className="font-semibold">Last confirmed:</span> {dateTime(l.availability_confirmed_at)}
          </p>
          <p className="leading-relaxed text-muted">
            This listing comes down automatically on {dateTime(l.confirmation_expires_at)} unless management confirms
            again. Management stated the apartment is vacant; we reviewed their documents and did not visit the
            apartment.
          </p>
        </section>

        {l.description && (
          <Card>
            <h2 className="text-lg font-semibold">About this apartment</h2>
            <p className="mt-3 whitespace-pre-line">{l.description}</p>
          </Card>
        )}

        <Card>
          <details>
            <summary className="min-h-11 cursor-pointer content-center text-sm text-muted underline">
              Report an availability or occupancy concern
            </summary>
            <p className="mt-2 text-sm text-muted">
              If someone still lives here, it is already rented, or you doubt it is rent stabilized, tell us. The
              listing is taken down immediately while we review.
            </p>
            <ActionForm action={reportAction} className="mt-4 space-y-4">
              <input type="hidden" name="listing_id" value={l.id} />
              <Field label="What is wrong?">
                <Select name="reason" required defaultValue="">
                  <option value="" disabled>
                    Choose one
                  </option>
                  <option value="occupied">Someone still lives here</option>
                  <option value="already_rented">It is already rented</option>
                  <option value="stabilization_disputed">I doubt it is rent stabilized</option>
                  <option value="other">Something else</option>
                </Select>
              </Field>
              <Field label="Details (optional)">
                <Textarea name="detail" maxLength={2000} />
              </Field>
              <Field label="Your email or phone (optional)" hint="Only used if we need to follow up.">
                <Input name="contact" maxLength={200} autoComplete="email" />
              </Field>
              <Submit tone="danger">Send report</Submit>
            </ActionForm>
          </details>
        </Card>
      </div>

      <aside className="space-y-6">
        <Card>
          <p className="text-3xl font-semibold tracking-tight">
            {money(l.monthly_rent_cents)}
            <span className="text-base font-normal text-muted"> / month</span>
          </p>
          <p className="mt-1 text-sm text-muted">
            Advertised rent. Ask for the registered legal regulated rent and the rent-stabilized lease rider.
          </p>
          <h2 className="mt-6 text-lg font-semibold">Fees and deposits listed by the advertiser</h2>
          <dl className="mt-2">
            <Row
              label="Broker fee you pay"
              value={l.tenant_broker_fee_cents === 0 ? "None" : money(l.tenant_broker_fee_cents)}
            />
            <Row
              label="Application fee"
              value={l.application_fee_cents === 0 ? "None" : money(l.application_fee_cents)}
            />
            <Row label="Security deposit" value={money(l.security_deposit_cents)} />
            <Row label="Other fees" value={l.other_fees || "Advertiser listed no other fees"} />
          </dl>
        </Card>
        <Card>
          <h2 className="text-lg font-semibold">Contact</h2>
          <p className="mt-2">{l.advertiser_name}</p>
          <p className="break-all text-sm text-muted">{l.contact_email}</p>
          <a href={`mailto:${l.contact_email}`} className={`${buttonClass()} mt-4 w-full`}>
            Contact manager
          </a>
        </Card>
      </aside>
    </div>
  );
}

export default function ListingPage({ params }: PageProps<"/listings/[id]">) {
  return (
    <>
      <p className="mb-6">
        <Link href="/" className="inline-flex min-h-11 items-center text-sm text-muted underline underline-offset-4">
          ← All apartments
        </Link>
      </p>
      <Suspense fallback={<Loading />}>
        <Listing params={params} />
      </Suspense>
    </>
  );
}
