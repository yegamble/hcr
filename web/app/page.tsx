import Link from "next/link";
import { Suspense } from "react";
import { AutoSubmitSelect } from "@/components/auto-submit-select";
import { Icon, PhotoPlaceholder } from "@/components/icon";
import { Loading, Notice } from "@/components/ui";
import { api } from "@/lib/api";
import { baths, beds, dateTime, money } from "@/lib/format";
import type { PublicListing } from "@/lib/types";

const BOROUGHS = ["Brooklyn", "Manhattan", "Queens", "Bronx", "Staten Island"];
const BUDGETS = [1800, 2200, 2500, 3000];
const control = "min-h-11 rounded-xl border border-[#dedfd8] bg-white px-3 text-sm";

function ListingCard({ l }: { l: PublicListing }) {
  return (
    <article className="group relative min-w-0 overflow-hidden rounded-2xl border border-line bg-white transition-shadow hover:shadow-lg hover:shadow-[#263c2c]/5">
      <div className="relative h-56 overflow-hidden xl:h-60">
        <PhotoPlaceholder className="h-full w-full" />
        <div className="absolute bottom-3 left-4 flex items-center gap-1.5 rounded-full bg-paper px-2.5 py-1.5 text-xs font-medium text-good">
          <span className="h-1.5 w-1.5 rounded-full bg-[#3f7a4d]" />
          {l.labels[0]}
        </div>
      </div>
      <div className="p-5">
        <div className="flex items-center justify-between gap-2">
          <p>
            <span className="text-[25px] font-semibold tracking-tight">{money(l.monthly_rent_cents)}</span>
            <span className="ml-1 text-sm text-muted">/ month</span>
          </p>
          <span className="rounded-md bg-[#f2f3ec] px-2 py-1 text-xs text-[#505c4d]">
            {l.tenant_broker_fee_cents === 0 ? "No broker fee" : `Broker fee ${money(l.tenant_broker_fee_cents)}`}
          </span>
        </div>
        <h3 className="mt-2 text-base font-semibold">
          {/* The stretched link makes the whole card one target. */}
          <Link
            href={`/listings/${l.id}`}
            className="inline-flex min-h-11 items-center underline-offset-4 after:absolute after:inset-0 after:rounded-2xl hover:underline"
          >
            <span>
              {l.address} <span className="font-normal text-muted">· Apt {l.apartment}</span>
            </span>
          </Link>
        </h3>
        <p className="text-sm text-muted">
          {l.borough} {l.zip}
        </p>
        <div className="mt-4 flex flex-wrap items-center gap-4 text-sm text-[#4c554a]">
          <span className="flex items-center gap-1.5">
            <Icon name="bed" />
            {beds(l.bedrooms)}
          </span>
          <span className="flex items-center gap-1.5">
            <Icon name="bath" />
            {baths(l.bathrooms)}
          </span>
        </div>
        <div className="mt-5 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-[#eceee6] pt-3 text-xs text-muted">
          <span className="flex items-center gap-1 text-[#3a6346]">
            <Icon name="document" className="h-4 w-4" />
            {l.labels.slice(1).join(" · ")}
          </span>
          <span>Last confirmed: {dateTime(l.availability_confirmed_at)}</span>
        </div>
      </div>
    </article>
  );
}

async function Search({ searchParams }: { searchParams: PageProps<"/">["searchParams"] }) {
  const sp = await searchParams;
  const one = (key: string) => (typeof sp[key] === "string" ? (sp[key] as string) : "");
  const filters = {
    q: one("q"),
    borough: one("borough"),
    max_rent: one("max_rent"),
    bedrooms: one("bedrooms"),
    sort: one("sort"),
  };
  const query = new URLSearchParams(Object.entries(filters).filter(([, v]) => v !== ""));
  const res = await api<{ listings: PublicListing[] }>(`/listings?${query}`);
  const listings = res.ok ? res.data.listings : [];

  return (
    <>
      {one("reported") && <Notice>Thank you. The listing is hidden while a reviewer looks into your report.</Notice>}

      <form id="search" method="get" role="search" aria-label="Apartment filters">
        <div className="rounded-2xl border border-[#dfe2d6] bg-white p-3 shadow-[0_3px_16px_0_#263a2d04]">
          <div className="flex flex-wrap items-center gap-2 lg:flex-nowrap">
            <div className="relative min-w-[210px] flex-1">
              <Icon name="search" className="absolute left-3 top-3 text-[#65715f]" />
              <input
                name="q"
                defaultValue={filters.q}
                aria-label="Search address, borough or ZIP code"
                placeholder="Address, borough or ZIP code"
                className="min-h-11 w-full rounded-xl bg-field pl-11 pr-3 text-sm placeholder:text-[#687060]"
              />
            </div>
            <select name="borough" aria-label="Borough" defaultValue={filters.borough} className={control}>
              <option value="">All boroughs</option>
              {BOROUGHS.map((b) => (
                <option key={b}>{b}</option>
              ))}
            </select>
            <select name="max_rent" aria-label="Maximum monthly rent" defaultValue={filters.max_rent} className={control}>
              <option value="">Any price</option>
              {BUDGETS.map((v) => (
                <option key={v} value={v}>
                  Up to ${v.toLocaleString("en-US")}
                </option>
              ))}
            </select>
            <select name="bedrooms" aria-label="Bedrooms" defaultValue={filters.bedrooms} className={control}>
              <option value="">Any beds</option>
              <option value="0">Studio</option>
              <option value="1">1 bedroom</option>
              <option value="2">2 bedrooms</option>
              <option value="3">3 bedrooms</option>
            </select>
            <button
              type="submit"
              className="flex min-h-11 items-center justify-center gap-2 rounded-xl bg-accent px-5 text-sm font-medium text-white transition-colors hover:bg-[#203b26]"
            >
              <Icon name="search" className="h-4 w-4" />
              Search
            </button>
          </div>
        </div>
      </form>

      <div className="mt-5 flex flex-wrap items-center gap-x-6 gap-y-2 text-xs text-[#52634a]">
        {[
          "Stabilization documents reviewed",
          "Vacancy confirmed by management, reconfirmed every 48 hours",
          "Free for renters",
        ].map((t) => (
          <span key={t} className="flex items-center gap-1.5">
            <Icon name="check" className="h-4 w-4" />
            {t}
          </span>
        ))}
        <Link href="/how-it-works" className="ml-auto inline-flex min-h-11 items-center underline underline-offset-4">
          What we review, and what we don&apos;t
        </Link>
      </div>

      <section className="mt-7">
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-baseline gap-3">
            <h2 className="text-[22px] font-semibold tracking-tight">Find your next chapter</h2>
            <span className="text-sm text-[#697060]" aria-live="polite">
              {listings.length} {listings.length === 1 ? "apartment" : "apartments"}
            </span>
          </div>
          <label className="flex items-center gap-1 text-sm text-muted">
            <span className="hidden sm:inline">Sort:</span>
            <AutoSubmitSelect
              form="search"
              name="sort"
              aria-label="Sort apartments"
              defaultValue={filters.sort}
              className="min-h-11 max-w-[190px] bg-transparent text-[#3b4736]"
            >
              <option value="">Recently confirmed</option>
              <option value="rent_asc">Price: low to high</option>
              <option value="rent_desc">Price: high to low</option>
            </AutoSubmitSelect>
          </label>
        </div>

        {!res.ok ? (
          <Notice tone="bad">{res.error}</Notice>
        ) : listings.length > 0 ? (
          <div className="grid min-w-0 gap-6 md:grid-cols-2 xl:grid-cols-3">
            {listings.map((l) => (
              <ListingCard key={l.id} l={l} />
            ))}
          </div>
        ) : (
          <div className="rounded-2xl border border-[#dfe2d6] bg-white px-6 py-16 text-center">
            <h3 className="text-xl font-semibold">No apartments match just yet.</h3>
            <p className="mx-auto mt-2 max-w-md text-sm text-muted">
              An apartment appears here only while its manager has confirmed, within the last 48 hours, that it is
              still vacant and available. Try widening your search, or check back soon.
            </p>
            <Link href="/" className={`${control} mt-6 inline-flex items-center`}>
              Explore all apartments
            </Link>
          </div>
        )}
      </section>
    </>
  );
}

export default function Home({ searchParams }: PageProps<"/">) {
  return (
    <>
      <section className="relative pb-9 lg:pt-2">
        <div className="mb-4 flex items-center gap-2 text-xs font-semibold uppercase tracking-[.14em] text-[#546447]">
          <span className="h-1.5 w-1.5 rounded-full bg-[#687d45]" />A fairer way to find home
        </div>
        <div className="flex items-end justify-between gap-6">
          <div>
            <h1 className="font-serif text-[42px] leading-[1.13] tracking-[-1.6px] sm:text-[54px]">
              A place in New York.
              <br />A little peace of mind.
            </h1>
            <p className="mt-5 max-w-xl text-base leading-relaxed text-muted">
              Rent-stabilized apartments listed by authorized owners and managers.
              <br className="hidden sm:block" /> Clear rents. Vacancies reconfirmed every 48 hours. A fresh start.
            </p>
          </div>
          <div className="mb-1 hidden max-w-[245px] -rotate-3 rounded-2xl border border-sage-line bg-sage px-6 py-5 lg:block">
            <Icon name="document" className="mb-3 h-7 w-7 text-[#4d6843]" />
            <p className="font-serif text-xl">
              Less guesswork.
              <br />
              More open doors.
            </p>
            <p className="mt-2 text-xs leading-relaxed text-[#58654e]">
              Every listing has its documents reviewed before it appears. We do not inspect apartments.
            </p>
          </div>
        </div>
      </section>

      <Suspense fallback={<Loading />}>
        <Search searchParams={searchParams} />
      </Suspense>

      <section className="mt-10 flex flex-col items-start justify-between gap-5 rounded-2xl border border-[#dfe4d2] bg-[#edf1e4] p-7 sm:flex-row sm:items-center">
        <div className="flex gap-4">
          <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-[#dfe8cd]">
            <Icon name="key" />
          </span>
          <div>
            <h2 className="font-serif text-2xl tracking-tight">Have a vacant stabilized apartment?</h2>
            <p className="mt-1 text-sm text-[#58634f]">
              Owners, managing agents and authorized brokers can list it once their documents are reviewed.
            </p>
          </div>
        </div>
        <Link
          href="/signup"
          className="flex min-h-11 shrink-0 items-center gap-5 rounded-xl border border-[#b9c5a7] px-5 text-sm font-medium hover:bg-[#dfe8cd]"
        >
          List an apartment
          <Icon name="arrow" className="h-4 w-4" />
        </Link>
      </section>
    </>
  );
}
