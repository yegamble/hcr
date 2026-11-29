export type PublicListing = {
  id: number;
  borough: string;
  address: string;
  zip: string;
  apartment: string;
  bedrooms: number;
  bathrooms: number;
  monthly_rent_cents: number;
  tenant_broker_fee_cents: number;
  application_fee_cents: number;
  security_deposit_cents: number;
  other_fees: string;
  description: string;
  advertiser_name: string;
  contact_email: string;
  availability_confirmed_at: string;
  confirmation_expires_at: string;
  labels: string[];
};

export type ListingView = Omit<PublicListing, "advertiser_name" | "labels"> & {
  status: string;
  building_id: number;
  organization_id: number;
  organization_name: string;
  authorization_status: string;
  claims: Record<string, string>;
  open_disputes: number;
  attested_at: string;
  public: boolean;
  withheld_reasons: string[];
};

export type EvidenceFile = { id: number; claim: string; file_name: string; content_type: string; size_bytes: number };

export type Authorization = {
  id: number;
  organization_id: number;
  organization_name: string;
  building_id: number;
  borough: string;
  address: string;
  hcr_listed: boolean;
  relationship: string;
  status: string;
  note: string;
  review_note: string;
  evidence: EvidenceFile[];
};

export type Building = { id: number; borough: string; address: string; zip: string; hcr_listed: boolean };

export type FormState = { error?: string; problems?: string[]; ok?: string; link?: string };
