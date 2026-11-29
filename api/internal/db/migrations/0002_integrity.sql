-- Integrity tightening after the first war-room review.

-- The current state of a claim is its most recently inserted event. Ordering
-- by the insertion sequence, not the wall clock, means a clock that steps
-- backwards can never let an older "passed" outrank a newer "failed".
DROP INDEX verification_events_listing;
CREATE INDEX verification_events_listing ON verification_events (listing_id, claim, id DESC);

CREATE OR REPLACE VIEW listing_facts AS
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
                       ORDER BY ve.claim, ve.id DESC) c),
                '{}'::jsonb)::jsonb             AS claims
FROM listings l
         JOIN units u ON u.id = l.unit_id
         JOIN buildings b ON b.id = u.building_id
         JOIN organizations o ON o.id = l.organization_id
         LEFT JOIN property_authorizations pa
                   ON pa.organization_id = l.organization_id AND pa.building_id = u.building_id;

-- Reconfirm links are bearer credentials, so they expire.
ALTER TABLE listings ADD COLUMN reconfirm_token_expires_at timestamptz;
UPDATE listings SET reconfirm_token_hash = NULL;

-- Every authorization decision is kept, not just the latest one.
CREATE TABLE authorization_events (
    id               bigserial PRIMARY KEY,
    authorization_id bigint      NOT NULL REFERENCES property_authorizations (id),
    status           text        NOT NULL CHECK (status IN ('approved', 'rejected', 'revoked')),
    note             text        NOT NULL DEFAULT '',
    actor_user_id    bigint      NOT NULL REFERENCES users (id),
    created_at       timestamptz NOT NULL
);
CREATE INDEX authorization_events_authorization ON authorization_events (authorization_id, id);

-- The review and history tables are append-only in the database itself, not
-- only by convention in the application.
CREATE FUNCTION forbid_change() RETURNS trigger
    LANGUAGE plpgsql AS
$$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END
$$;

CREATE TRIGGER verification_events_append_only
    BEFORE UPDATE OR DELETE ON verification_events
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER listing_events_append_only
    BEFORE UPDATE OR DELETE ON listing_events
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER authorization_events_append_only
    BEFORE UPDATE OR DELETE ON authorization_events
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
