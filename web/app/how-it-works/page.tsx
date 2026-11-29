import type { Metadata } from "next";
import Link from "next/link";
import { PageTitle, buttonClass } from "@/components/ui";

export const metadata: Metadata = { title: "How it works" };

const steps = [
  [
    "01",
    "Unit-level listings, not a building directory",
    "HCR's building lists identify buildings that may contain rent-stabilized apartments. They do not say which apartments are stabilized or vacant. Here, only individual apartments submitted by an authorized owner, managing agent or broker, and reviewed one by one, are published.",
  ],
  [
    "02",
    "Clear checks. Clear limits.",
    "Before an apartment appears, a reviewer checks the advertiser's authority for the building, the exact apartment, that it is physically vacant, that management has possession for a new tenancy, that it is ready and available, and unit-specific stabilization documents. We review documents; we do not inspect apartments, and none of this is an HCR endorsement.",
  ],
  [
    "03",
    "How listings are kept current",
    "Management must reconfirm every 48 hours that the apartment is still vacant and available. A listing disappears the moment that confirmation lapses, or when the apartment is reserved, leased, withdrawn or reported.",
  ],
  [
    "04",
    "If something looks wrong, say so",
    "Every listing has a report link. A report takes the listing down immediately while a reviewer looks into it.",
  ],
];

export default function HowItWorks() {
  return (
    <div className="mx-auto max-w-2xl">
      <PageTitle
        title="How it works"
        lead="What we check before an apartment appears, what the labels mean, and what they do not."
      />
      <ol className="space-y-8">
        {steps.map(([n, title, text]) => (
          <li key={n} className="flex gap-4">
            <span className="pt-1 text-sm text-[#61704f]">{n}</span>
            <div>
              <h2 className="font-semibold">{title}</h2>
              <p className="mt-2 text-sm leading-relaxed text-muted">{text}</p>
            </div>
          </li>
        ))}
      </ol>
      <dl className="mt-10 space-y-4 rounded-xl bg-sage p-5 text-sm">
        <div>
          <dt className="font-semibold">“Vacancy confirmed by management”</dt>
          <dd className="mt-1 text-muted">The owner or manager stated the apartment is vacant and available.</dd>
        </div>
        <div>
          <dt className="font-semibold">“Last confirmed”</dt>
          <dd className="mt-1 text-muted">The last time they said so. Nothing else updates this time.</dd>
        </div>
        <div>
          <dt className="font-semibold">“Stabilization documents reviewed”</dt>
          <dd className="mt-1 text-muted">
            A reviewer examined documents for this apartment. It is not a legal determination; confirm with HCR.
          </dd>
        </div>
      </dl>
      <Link href="/" className={`${buttonClass()} mt-8`}>
        Explore apartments
      </Link>
    </div>
  );
}
