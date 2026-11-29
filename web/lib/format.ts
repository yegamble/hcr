export const SITE_NAME = "Open Door NYC";

export function money(cents: number) {
  return (cents / 100).toLocaleString("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: cents % 100 === 0 ? 0 : 2,
  });
}

// Always New York time, stated explicitly, regardless of the reader's device.
export function dateTime(iso: string) {
  return (
    new Date(iso).toLocaleString("en-US", {
      timeZone: "America/New_York",
      month: "short",
      day: "numeric",
      year: "numeric",
      hour: "numeric",
      minute: "2-digit",
    }) + " ET"
  );
}

export function beds(n: number) {
  return n === 0 ? "Studio" : `${n} bed`;
}

export function baths(n: number) {
  return `${n} bath`;
}

export const CLAIMS: { key: string; label: string; help: string }[] = [
  { key: "unit_identity", label: "Exact apartment identified", help: "Building and apartment number match the documents." },
  { key: "physical_vacancy", label: "Physically vacant", help: "Previous occupants have moved out." },
  { key: "possession", label: "Possession for a new tenancy", help: "No tenancy, succession or possession claim prevents re-letting." },
  { key: "ready_available", label: "Ready and available", help: "Offered now; not reserved, leased or held off the market." },
  { key: "stabilization", label: "Stabilization documents", help: "Unit-level evidence that this apartment is rent stabilized." },
];

export const EVIDENCE_CLAIMS = CLAIMS;

const REASONS: Record<string, string> = {
  listing_not_approved: "Not approved by a reviewer (or no longer active)",
  advertiser_authorization_not_valid: "Advertiser authorization for this building is not approved",
  availability_confirmation_expired: "Availability confirmation has expired — reconfirm to restore",
  unresolved_dispute: "A report about this listing is under review",
};

export function reasonText(reason: string) {
  if (reason.startsWith("claim_not_passed:")) {
    const claim = CLAIMS.find((c) => c.key === reason.slice("claim_not_passed:".length));
    return `Review not passed: ${claim?.label ?? reason}`;
  }
  return REASONS[reason] ?? reason;
}

export const STATUS_LABEL: Record<string, string> = {
  pending_review: "In review",
  approved: "Approved",
  rejected: "Rejected",
  reserved: "Reserved",
  leased: "Leased",
  withdrawn: "Withdrawn",
  pending: "Pending",
  revoked: "Revoked",
};
