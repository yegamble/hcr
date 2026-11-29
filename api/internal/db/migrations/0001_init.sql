-- Core schema. Each claim about a listing is stored separately; there is
-- deliberately no single "verified" flag anywhere in this schema.

CREATE TABLE source_imports (
    id                bigserial PRIMARY KEY,
    source            text        NOT NULL,
    registration_year int         NOT NULL,
    file_name         text        NOT NULL,
    file_sha256       text        NOT NULL,
    -- When the source file was retrieved from the publisher, not when we ran the import.
    retrieved_at      timestamptz NOT NULL,
    imported_at       timestamptz NOT NULL DEFAULT now(),
    rows_seen         int         NOT NULL DEFAULT 0,
    rows_created      int         NOT NULL DEFAULT 0
);

CREATE TABLE buildings (
    id              bigserial PRIMARY KEY,
    borough         text        NOT NULL,
    display_address text        NOT NULL,
    zip             text        NOT NULL DEFAULT '',
    -- BBL identifies a tax lot and BIN a building; neither is unique here on purpose.
    bbl             text        NOT NULL DEFAULT '',
    bin             text        NOT NULL DEFAULT '',
    hcr_listed      boolean     NOT NULL DEFAULT false,
    last_import_id  bigint      REFERENCES source_imports (id),
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE building_addresses (
    id                 bigserial PRIMARY KEY,
    building_id        bigint NOT NULL REFERENCES buildings (id) ON DELETE CASCADE,
    borough            text   NOT NULL,
    normalized_address text   NOT NULL,
    raw_address        text   NOT NULL,
    UNIQUE (borough, normalized_address)
);

CREATE TABLE organizations (
    id         bigserial PRIMARY KEY,
    name       text        NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('owner', 'manager', 'broker')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id              bigserial PRIMARY KEY,
    email           text        NOT NULL UNIQUE,
    password_hash   text        NOT NULL,
    role            text        NOT NULL CHECK (role IN ('manager', 'admin')),
    organization_id bigint      REFERENCES organizations (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (role = 'admin' OR organization_id IS NOT NULL)
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE property_authorizations (
    id              bigserial PRIMARY KEY,
    organization_id bigint      NOT NULL REFERENCES organizations (id),
    building_id     bigint      NOT NULL REFERENCES buildings (id),
    relationship    text        NOT NULL CHECK (relationship IN ('owner', 'managing_agent', 'authorized_broker')),
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'revoked')),
    note            text        NOT NULL DEFAULT '',
    review_note     text        NOT NULL DEFAULT '',
    reviewed_by     bigint      REFERENCES users (id),
    reviewed_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, building_id)
);

CREATE TABLE units (
    id                   bigserial PRIMARY KEY,
    building_id          bigint NOT NULL REFERENCES buildings (id),
    apartment            text   NOT NULL,
    normalized_apartment text   NOT NULL,
    UNIQUE (building_id, normalized_apartment)
);

CREATE TABLE listings (
    id                         bigserial PRIMARY KEY,
    unit_id                    bigint      NOT NULL REFERENCES units (id),
    organization_id            bigint      NOT NULL REFERENCES organizations (id),
    status                     text        NOT NULL DEFAULT 'pending_review'
        CHECK (status IN ('pending_review', 'approved', 'rejected', 'reserved', 'leased', 'withdrawn')),
    bedrooms                   int         NOT NULL CHECK (bedrooms BETWEEN 0 AND 10),
    bathrooms_half             int         NOT NULL CHECK (bathrooms_half BETWEEN 1 AND 20),
    -- Advertised monthly rent. Legal regulated rent and concessions are separate concepts
    -- and are not inferred from it.
    monthly_rent_cents         bigint      NOT NULL CHECK (monthly_rent_cents > 0),
    tenant_broker_fee_cents    bigint      NOT NULL DEFAULT 0 CHECK (tenant_broker_fee_cents >= 0),
    application_fee_cents      bigint      NOT NULL DEFAULT 0 CHECK (application_fee_cents >= 0),
    security_deposit_cents     bigint      NOT NULL DEFAULT 0 CHECK (security_deposit_cents >= 0),
    other_fees                 text        NOT NULL DEFAULT '',
    description                text        NOT NULL DEFAULT '',
    contact_email              text        NOT NULL,
    -- Dated attestation by the advertiser at submission.
    attested_by                bigint      NOT NULL REFERENCES users (id),
    attested_at                timestamptz NOT NULL,
    -- Last time the advertiser themselves confirmed vacancy and availability.
    -- Never bump this from an import, a review action, or a background job.
    availability_confirmed_at  timestamptz NOT NULL,
    reconfirm_token_hash       text UNIQUE,
    created_at                 timestamptz NOT NULL DEFAULT now(),
    updated_at                 timestamptz NOT NULL DEFAULT now()
);

-- A unit can only have one listing in play at a time.
CREATE UNIQUE INDEX listings_one_live_per_unit
    ON listings (unit_id)
    WHERE status IN ('pending_review', 'approved', 'reserved');

CREATE TABLE evidence (
    id               bigserial PRIMARY KEY,
    organization_id  bigint      NOT NULL REFERENCES organizations (id),
    listing_id       bigint      REFERENCES listings (id),
    authorization_id bigint      REFERENCES property_authorizations (id),
    claim            text        NOT NULL
        CHECK (claim IN ('authorization', 'unit_identity', 'physical_vacancy', 'possession', 'ready_available', 'stabilization')),
    file_name        text        NOT NULL,
    content_type     text        NOT NULL,
    storage_key      text        NOT NULL UNIQUE,
    size_bytes       bigint      NOT NULL,
    uploaded_by      bigint      NOT NULL REFERENCES users (id),
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((listing_id IS NULL) <> (authorization_id IS NULL))
);

-- Append-only: the current state of a claim is its most recent event.
CREATE TABLE verification_events (
    id            bigserial PRIMARY KEY,
    listing_id    bigint      NOT NULL REFERENCES listings (id),
    claim         text        NOT NULL
        CHECK (claim IN ('unit_identity', 'physical_vacancy', 'possession', 'ready_available', 'stabilization')),
    outcome       text        NOT NULL CHECK (outcome IN ('passed', 'failed')),
    note          text        NOT NULL DEFAULT '',
    actor_user_id bigint      NOT NULL REFERENCES users (id),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verification_events_listing ON verification_events (listing_id, claim, created_at DESC, id DESC);

CREATE TABLE listing_events (
    id            bigserial PRIMARY KEY,
    listing_id    bigint      NOT NULL REFERENCES listings (id),
    kind          text        NOT NULL,
    actor_user_id bigint      REFERENCES users (id),
    detail        text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX listing_events_listing ON listing_events (listing_id, id);

CREATE TABLE disputes (
    id               bigserial PRIMARY KEY,
    listing_id       bigint      NOT NULL REFERENCES listings (id),
    reason           text        NOT NULL
        CHECK (reason IN ('occupied', 'already_rented', 'stabilization_disputed', 'other')),
    detail           text        NOT NULL DEFAULT '',
    reporter_contact text        NOT NULL DEFAULT '',
    status           text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'dismissed', 'upheld')),
    resolution_note  text        NOT NULL DEFAULT '',
    resolved_by      bigint      REFERENCES users (id),
    resolved_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX disputes_open ON disputes (listing_id) WHERE status = 'open';

-- Raw facts for the publication rule. This view decides nothing: Go
-- (internal/publication) is the only place eligibility is evaluated.
CREATE VIEW listing_facts AS
SELECT l.id,
       l.unit_id,
       l.organization_id,
       l.status,
       l.bedrooms,
       l.bathrooms_half,
       l.monthly_rent_cents,
       l.tenant_broker_fee_cents,
       l.application_fee_cents,
       l.security_deposit_cents,
       l.other_fees,
       l.description,
       l.contact_email,
       l.attested_at,
       l.availability_confirmed_at,
       l.created_at,
       u.apartment,
       u.building_id,
       b.display_address,
       b.borough,
       b.zip,
       o.name                                   AS organization_name,
       COALESCE(pa.status, 'none')::text        AS authorization_status,
       (SELECT count(*)
        FROM disputes d
        WHERE d.listing_id = l.id
          AND d.status = 'open')::bigint        AS open_disputes,
       COALESCE((SELECT jsonb_object_agg(c.claim, c.outcome)
                 FROM (SELECT DISTINCT ON (ve.claim) ve.claim, ve.outcome
                       FROM verification_events ve
                       WHERE ve.listing_id = l.id
                       ORDER BY ve.claim, ve.created_at DESC, ve.id DESC) c),
                '{}'::jsonb)::jsonb             AS claims
FROM listings l
         JOIN units u ON u.id = l.unit_id
         JOIN buildings b ON b.id = u.building_id
         JOIN organizations o ON o.id = l.organization_id
         LEFT JOIN property_authorizations pa
                   ON pa.organization_id = l.organization_id AND pa.building_id = u.building_id;
