import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { submitListingAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { Card, Field, Input, Loading, PageTitle, Select, Textarea } from "@/components/ui";
import { api } from "@/lib/api";
import { requireRole } from "@/lib/session";
import type { Authorization } from "@/lib/types";

export const metadata: Metadata = { title: "Submit an apartment" };

function Attest({ name, children }: { name: string; children: React.ReactNode }) {
  return (
    <label className="flex min-h-11 items-start gap-3 text-sm">
      <input type="checkbox" name={name} required className="mt-1 h-4 w-4 shrink-0 accent-[#2f4c35]" />
      <span>{children}</span>
    </label>
  );
}

function Dollars({ name, label, hint, required }: { name: string; label: string; hint?: string; required?: boolean }) {
  return (
    <Field label={label} hint={hint}>
      <Input name={name} type="number" min={0} step="0.01" inputMode="decimal" required={required} defaultValue={required ? undefined : 0} />
    </Field>
  );
}

async function NewListing() {
  const { token } = await requireRole("manager");
  const res = await api<{ authorizations: Authorization[] }>("/manager/authorizations", { token });
  if (!res.ok) {
    return (
      <Card>
        <p className="text-sm text-bad">{res.error} Your buildings could not be loaded. Try again shortly.</p>
      </Card>
    );
  }
  const mine = res.data.authorizations;
  // The API refuses a submission until the building's authorization is approved.
  const buildings = mine.filter((a) => a.status === "approved");

  if (buildings.length === 0) {
    return (
      <Card>
        <p className="text-sm">
          {mine.some((a) => a.status === "pending")
            ? "Your authorization request is still in review. You can submit apartments once it is approved. "
            : "You need an approved building first. "}
          <Link href="/manager" className="underline underline-offset-4">
            {mine.some((a) => a.status === "pending") ? "Check its status" : "Request authorization for a building"}
          </Link>{" "}
          on your dashboard.
        </p>
      </Card>
    );
  }

  return (
    <Card>
      <ActionForm action={submitListingAction} className="space-y-8">
        <fieldset className="grid gap-4 sm:grid-cols-2">
          <legend className="mb-3 text-lg font-semibold">The apartment</legend>
          <div className="sm:col-span-2">
            <Field label="Building">
              <Select name="building_id" required>
                {buildings.map((a) => (
                  <option key={a.id} value={a.building_id}>
                    {a.address}, {a.borough}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label="Apartment number" hint="Exactly as on the lease and rent registration.">
            <Input name="apartment" required maxLength={20} />
          </Field>
          <Field label="Bedrooms" hint="0 for a studio.">
            <Input name="bedrooms" type="number" min={0} max={10} required defaultValue={1} />
          </Field>
          <Field label="Bathrooms">
            <Input name="bathrooms" type="number" min={0.5} max={10} step={0.5} required defaultValue={1} />
          </Field>
        </fieldset>

        <fieldset className="grid gap-4 sm:grid-cols-2">
          <legend className="mb-1 text-lg font-semibold">Rent and every fee</legend>
          <p className="text-sm text-muted sm:col-span-2">
            Renters see all of these. Enter 0 where there is no charge. In dollars.
          </p>
          <Dollars name="monthly_rent" label="Monthly rent" required />
          <Dollars name="security_deposit" label="Security deposit" hint="No more than one month's rent." />
          <Dollars
            name="tenant_broker_fee"
            label="Broker fee charged to the tenant"
            hint="Must be 0 if the broker was hired by the owner or is advertising with the owner's authorization."
          />
          <Dollars name="application_fee" label="Application fee" hint="At most $20." />
          <div className="sm:col-span-2">
            <Field label="Any other fees (optional)" hint="Name and amount of each, or leave blank.">
              <Input name="other_fees" maxLength={500} />
            </Field>
          </div>
        </fieldset>

        <fieldset className="space-y-4">
          <legend className="mb-3 text-lg font-semibold">For renters</legend>
          <Field label="Description" hint="Describe the apartment, not the tenant you want.">
            <Textarea name="description" maxLength={4000} rows={5} />
          </Field>
          <Field label="Contact email shown to renters" hint="Public on the listing. Use a leasing address, not a personal one.">
            <Input name="contact_email" type="email" required autoComplete="off" />
          </Field>
        </fieldset>

        <fieldset className="space-y-2 rounded-xl bg-sage p-5">
          <legend className="float-left mb-3 w-full text-lg font-semibold">Your statement</legend>
          <Attest name="attest_vacant">The apartment is physically vacant. Nobody lives there.</Attest>
          <Attest name="attest_possession">
            We have lawful possession for a new tenancy. No tenancy, succession or possession claim prevents
            re-letting.
          </Attest>
          <Attest name="attest_ready">It is ready and available to rent now, and is not reserved or leased.</Attest>
        </fieldset>

        <Submit>Submit for review</Submit>
      </ActionForm>
    </Card>
  );
}

export default function NewListingPage() {
  return (
    <div className="mx-auto max-w-3xl">
      <PageTitle
        title="Submit an apartment"
        lead="One vacant, rent-stabilized apartment. A reviewer checks your documents before renters can see it."
      />
      <Suspense fallback={<Loading />}>
        <NewListing />
      </Suspense>
    </div>
  );
}
