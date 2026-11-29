-- name: CreateSourceImport :one
INSERT INTO source_imports (source, registration_year, file_name, file_sha256, retrieved_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: FinishSourceImport :exec
UPDATE source_imports SET rows_seen = $2, rows_created = $3 WHERE id = $1;

-- name: FindBuildingByAddress :one
SELECT building_id FROM building_addresses WHERE borough = $1 AND normalized_address = $2;

-- name: CreateBuilding :one
INSERT INTO buildings (borough, display_address, zip, bbl, bin, hcr_listed, last_import_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: TouchBuildingFromImport :exec
UPDATE buildings
SET hcr_listed     = true,
    last_import_id = $2,
    zip            = CASE WHEN sqlc.arg(zip)::text <> '' THEN sqlc.arg(zip)::text ELSE zip END,
    bbl            = CASE WHEN sqlc.arg(bbl)::text <> '' THEN sqlc.arg(bbl)::text ELSE bbl END,
    bin            = CASE WHEN sqlc.arg(bin)::text <> '' THEN sqlc.arg(bin)::text ELSE bin END
WHERE id = $1;

-- name: CreateBuildingAddress :exec
INSERT INTO building_addresses (building_id, borough, normalized_address, raw_address)
VALUES ($1, $2, $3, $4);

-- name: SearchBuildings :many
SELECT DISTINCT b.id, b.borough, b.display_address, b.zip, b.hcr_listed
FROM buildings b
         JOIN building_addresses a ON a.building_id = b.id
WHERE a.normalized_address LIKE '%' || sqlc.arg(needle)::text || '%'
ORDER BY b.display_address
LIMIT 20;

-- name: GetBuilding :one
SELECT id, borough, display_address, zip, hcr_listed FROM buildings WHERE id = $1;

-- name: CreateOrganization :one
INSERT INTO organizations (name, kind) VALUES ($1, $2) RETURNING id;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, role, organization_id)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, role, organization_id FROM users WHERE email = $1;

-- name: UpsertAdmin :exec
INSERT INTO users (email, password_hash, role)
VALUES ($1, $2, 'admin')
ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash
WHERE users.role = 'admin';

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: GetSessionUser :one
SELECT u.id, u.email, u.role, u.organization_id, COALESCE(o.name, '')::text AS organization_name
FROM sessions s
         JOIN users u ON u.id = s.user_id
         LEFT JOIN organizations o ON o.id = u.organization_id
WHERE s.token_hash = $1
  AND s.expires_at > sqlc.arg(now)::timestamptz;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: CreateAuthorization :one
INSERT INTO property_authorizations (organization_id, building_id, relationship, note)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetAuthorization :one
SELECT pa.id, pa.organization_id, pa.building_id, pa.relationship, pa.status, pa.note, pa.review_note,
       pa.reviewed_at, pa.created_at, b.display_address, b.borough, b.hcr_listed, o.name AS organization_name
FROM property_authorizations pa
         JOIN buildings b ON b.id = pa.building_id
         JOIN organizations o ON o.id = pa.organization_id
WHERE pa.id = $1;

-- name: ListAuthorizationsByOrg :many
SELECT pa.id, pa.organization_id, pa.building_id, pa.relationship, pa.status, pa.note, pa.review_note,
       pa.reviewed_at, pa.created_at, b.display_address, b.borough, b.hcr_listed, o.name AS organization_name
FROM property_authorizations pa
         JOIN buildings b ON b.id = pa.building_id
         JOIN organizations o ON o.id = pa.organization_id
WHERE pa.organization_id = $1
ORDER BY pa.created_at DESC;

-- name: ListAuthorizationsByStatus :many
SELECT pa.id, pa.organization_id, pa.building_id, pa.relationship, pa.status, pa.note, pa.review_note,
       pa.reviewed_at, pa.created_at, b.display_address, b.borough, b.hcr_listed, o.name AS organization_name
FROM property_authorizations pa
         JOIN buildings b ON b.id = pa.building_id
         JOIN organizations o ON o.id = pa.organization_id
WHERE pa.status = $1
ORDER BY pa.created_at;

-- name: GetAuthorizationStatus :one
SELECT status, relationship FROM property_authorizations WHERE organization_id = $1 AND building_id = $2;

-- name: SetAuthorizationStatus :execrows
UPDATE property_authorizations
SET status = sqlc.arg(status), review_note = sqlc.arg(review_note), reviewed_by = sqlc.arg(reviewed_by), reviewed_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: CreateAuthorizationEvent :exec
INSERT INTO authorization_events (authorization_id, status, note, actor_user_id, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: UpsertUnit :one
INSERT INTO units (building_id, apartment, normalized_apartment)
VALUES ($1, $2, $3)
ON CONFLICT (building_id, normalized_apartment) DO UPDATE SET apartment = units.apartment
RETURNING id;

-- name: CreateListing :one
INSERT INTO listings (unit_id, organization_id, bedrooms, bathrooms_half, monthly_rent_cents,
                      tenant_broker_fee_cents, application_fee_cents, security_deposit_cents, other_fees,
                      description, contact_email, attested_by, attested_at, availability_confirmed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: GetListingFacts :one
SELECT * FROM listing_facts WHERE id = $1;

-- name: ListListingFactsByStatus :many
SELECT * FROM listing_facts WHERE status = $1 ORDER BY availability_confirmed_at DESC, id DESC;

-- name: ListListingFactsByOrg :many
SELECT * FROM listing_facts WHERE organization_id = $1 ORDER BY created_at DESC, id DESC;

-- name: ListListingFactsWithOpenDisputes :many
SELECT * FROM listing_facts WHERE open_disputes > 0 ORDER BY id;

-- name: LockListing :one
SELECT id, organization_id, status FROM listings WHERE id = $1 FOR UPDATE;

-- name: SetListingStatus :exec
-- A listing that reaches a final status also loses its reconfirm link.
UPDATE listings
SET status                     = sqlc.arg(status),
    updated_at                 = sqlc.arg(now),
    reconfirm_token_hash       = CASE WHEN sqlc.arg(status)::text IN ('leased', 'withdrawn', 'rejected') THEN NULL ELSE reconfirm_token_hash END,
    reconfirm_token_expires_at = CASE WHEN sqlc.arg(status)::text IN ('leased', 'withdrawn', 'rejected') THEN NULL ELSE reconfirm_token_expires_at END
WHERE id = sqlc.arg(id);

-- name: ConfirmListingAvailability :exec
UPDATE listings
SET availability_confirmed_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = $1;

-- name: SetReconfirmToken :exec
UPDATE listings SET reconfirm_token_hash = $2, reconfirm_token_expires_at = $3 WHERE id = $1;

-- name: GetListingIDByReconfirmToken :one
SELECT id
FROM listings
WHERE reconfirm_token_hash = $1
  AND reconfirm_token_expires_at > sqlc.arg(now)::timestamptz;

-- name: CreateEvidence :one
INSERT INTO evidence (organization_id, listing_id, authorization_id, claim, file_name, content_type,
                      storage_key, size_bytes, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id;

-- name: GetEvidence :one
SELECT id, organization_id, listing_id, authorization_id, claim, file_name, content_type, storage_key, size_bytes, created_at
FROM evidence
WHERE id = $1;

-- name: ListEvidenceByListing :many
SELECT id, organization_id, listing_id, authorization_id, claim, file_name, content_type, storage_key, size_bytes, created_at
FROM evidence
WHERE listing_id = $1
ORDER BY id;

-- name: CountEvidenceForClaim :one
SELECT count(*) FROM evidence WHERE listing_id = $1 AND claim = $2;

-- name: ListEvidenceByAuthorization :many
SELECT id, organization_id, listing_id, authorization_id, claim, file_name, content_type, storage_key, size_bytes, created_at
FROM evidence
WHERE authorization_id = $1
ORDER BY id;

-- name: CreateVerificationEvent :exec
INSERT INTO verification_events (listing_id, claim, outcome, note, actor_user_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListVerificationEvents :many
SELECT ve.id, ve.claim, ve.outcome, ve.note, ve.created_at, u.email AS actor_email
FROM verification_events ve
         JOIN users u ON u.id = ve.actor_user_id
WHERE ve.listing_id = $1
ORDER BY ve.id DESC;

-- name: CreateListingEvent :exec
INSERT INTO listing_events (listing_id, kind, actor_user_id, detail, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: ListListingEvents :many
SELECT le.id, le.kind, le.detail, le.created_at, COALESCE(u.email, '')::text AS actor_email
FROM listing_events le
         LEFT JOIN users u ON u.id = le.actor_user_id
WHERE le.listing_id = $1
ORDER BY le.id DESC;

-- name: CreateDispute :one
INSERT INTO disputes (listing_id, reason, detail, reporter_contact, created_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: ListDisputesByListing :many
SELECT id, listing_id, reason, detail, reporter_contact, status, resolution_note, resolved_at, created_at
FROM disputes
WHERE listing_id = $1
ORDER BY id DESC;

-- name: GetDispute :one
SELECT id, listing_id, status FROM disputes WHERE id = $1 FOR UPDATE;

-- name: ResolveDispute :exec
UPDATE disputes
SET status = $2, resolution_note = $3, resolved_by = $4, resolved_at = sqlc.arg(now)
WHERE id = $1;
