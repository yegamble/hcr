import type { Metadata } from "next";
import { DM_Sans, Lora } from "next/font/google";
import Link from "next/link";
import { Suspense } from "react";
import { logoutAction } from "./actions";
import { Icon } from "@/components/icon";
import { SITE_NAME } from "@/lib/format";
import { currentUser } from "@/lib/session";
import "./globals.css";

const dmSans = DM_Sans({ subsets: ["latin"], variable: "--font-dm-sans" });
const lora = Lora({ subsets: ["latin"], weight: ["400", "500"], variable: "--font-lora" });

export const metadata: Metadata = {
  title: { default: SITE_NAME, template: `%s · ${SITE_NAME}` },
  description:
    "New York City apartments advertised as vacant and rent stabilized by their owners and managers, with documents reviewed and availability reconfirmed every 48 hours.",
};

const navLink = "inline-flex min-h-11 items-center text-sm text-muted hover:text-ink";
const pill =
  "flex min-h-11 items-center gap-3 rounded-full border border-[#cfd4c6] px-4 text-sm font-medium transition-colors hover:bg-sage";

function ManagerPill() {
  return (
    <Link href="/signup" className={pill}>
      <span className="hidden sm:inline">For property managers</span>
      <span className="sm:hidden">For managers</span>
      <Icon name="arrow" className="h-4 w-4" />
    </Link>
  );
}

async function Account() {
  const user = await currentUser();
  if (!user) return <ManagerPill />;
  return (
    <div className="flex items-center gap-4">
      <form action={logoutAction}>
        <button type="submit" className={navLink}>
          Sign out
        </button>
      </form>
      <Link href={user.role === "admin" ? "/admin" : "/manager"} className={pill}>
        {user.role === "admin" ? "Review queue" : "Dashboard"}
        <Icon name="arrow" className="h-4 w-4" />
      </Link>
    </div>
  );
}

const links = [
  { href: "/", label: "Explore apartments", short: "Explore" },
  { href: "/how-it-works", label: "How it works", short: "How it works" },
];

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className={`${dmSans.variable} ${lora.variable} h-full antialiased`}>
      <body className="flex min-h-full flex-col overflow-x-hidden">
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-10 focus:rounded-full focus:bg-surface focus:px-4 focus:py-2"
        >
          Skip to content
        </a>
        <header className="border-b border-[#e1e3da] bg-paper">
          <div className="mx-auto flex h-[88px] max-w-[1440px] items-center justify-between gap-4 px-5 sm:px-10 lg:px-14">
            <Link
              href="/"
              aria-label={`${SITE_NAME} home`}
              className="flex min-h-11 items-center gap-2.5 text-2xl font-semibold tracking-[-1px]"
            >
              <span className="flex h-9 w-8 items-center justify-center rounded-t-full border-2 border-[#35543b]">
                <span className="ml-1 h-5 w-3 border-l-2 border-t-2 border-[#35543b]" />
              </span>
              open door<span className="self-start pt-2 text-xs tracking-normal">NYC</span>
            </Link>
            <nav className="hidden items-center gap-8 md:flex" aria-label="Main navigation">
              {links.map((l) => (
                <Link key={l.href} href={l.href} className={navLink}>
                  {l.label}
                </Link>
              ))}
            </nav>
            <Suspense fallback={<ManagerPill />}>
              <Account />
            </Suspense>
          </div>
          <nav className="flex justify-center gap-5 border-t border-[#eceee5] md:hidden" aria-label="Mobile navigation">
            {links.map((l) => (
              <Link key={l.href} href={l.href} className="inline-flex min-h-11 items-center text-sm">
                {l.short}
              </Link>
            ))}
          </nav>
        </header>
        <main id="main" className="mx-auto w-full max-w-[1440px] flex-1 px-5 pb-16 pt-12 sm:px-10 lg:px-14">
          {children}
        </main>
        <footer className="mx-auto w-full max-w-[1440px] px-5 pb-10 sm:px-10 lg:px-14">
          <div className="space-y-2 border-t border-line pt-6 text-xs leading-relaxed text-muted">
            <p>
              {SITE_NAME} is an independent service. It is not affiliated with, endorsed by, or operated by New York
              State Homes and Community Renewal (HCR) or any government agency.
            </p>
            <p>
              Listings are statements by the owner or manager. We review the documents they provide; we do not inspect
              apartments. Searching is free. Confirm the legal regulated rent and lease terms with the owner, and with
              HCR, before you sign.
            </p>
          </div>
        </footer>
      </body>
    </html>
  );
}
