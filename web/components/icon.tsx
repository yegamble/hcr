export type IconName = "search" | "arrow" | "check" | "document" | "bed" | "bath" | "key";

const paths: Record<IconName, React.ReactNode> = {
  search: (
    <>
      <circle cx="10.5" cy="10.5" r="6.5" />
      <path d="m16 16 4.5 4.5" />
    </>
  ),
  arrow: <path d="M4 12h16m-6-6 6 6-6 6" />,
  check: <path d="m5 12 4 4L19 6" />,
  document: (
    <>
      <path d="M6 3h8l4 4v14H6Zm8 0v4h4" />
      <path d="M9 12h6m-6 4h6" />
    </>
  ),
  bed: (
    <>
      <path d="M3 19V6m18 13v-8H3m0 5h18" />
      <path d="M6 11V7h6v4m0-4h6v4" />
    </>
  ),
  bath: <path d="M3 12h18l-2 7H5Zm3 7v2m12-2v2M5 12V5a2 2 0 0 1 4 0" />,
  key: (
    <>
      <circle cx="8" cy="15" r="4" />
      <path d="m11 12 9-9m-4 4 3 3" />
    </>
  ),
};

export function Icon({ name, className = "" }: { name: IconName; className?: string }) {
  return (
    <svg
      className={`h-5 w-5 shrink-0 ${className}`}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name]}
    </svg>
  );
}

// Shown where a photograph would go. Listings carry no photographs yet, and a
// stock interior would misrepresent the apartment.
export function PhotoPlaceholder({ className = "" }: { className?: string }) {
  return (
    <div className={`bg-[#e6e5dc] ${className}`}>
      <svg viewBox="0 0 200 100" className="h-full w-full" role="img" aria-label="No photograph provided">
        <path
          d="M25 65V15h50v50m50 0V15h50v50M0 80h200M50 15v50m100-50v50"
          fill="none"
          stroke="#b7beb0"
          strokeWidth="3"
        />
      </svg>
    </div>
  );
}
