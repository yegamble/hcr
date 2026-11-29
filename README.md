# Open Door NYC

An MVP for advertising **currently vacant, rent-stabilized NYC apartments**, supplied by authorized owners, managers and brokers. It is an independent project, not affiliated with or endorsed by New York State Homes and Community Renewal (HCR).

The whole product is one workflow:

1. A manager requests authority to advertise a building and uploads proof.
2. Once that authority is approved, they submit one apartment, attest it is vacant, in their possession for a new tenancy and ready, and upload documents.
3. A reviewer records five separate checks and approves the authorization and the listing.
4. The apartment appears in public search with accurately worded labels.
5. The manager reconfirms availability (dashboard or a private link). Without a confirmation in the last 48 hours the listing disappears. It also disappears at once when marked reserved, leased or withdrawn, or when anyone reports it.

**Not ready for public launch.** Label wording, the 48-hour window, fee handling and fair-housing screening need review by a New York real-estate lawyer. The 48-hour window is a product rule, not a statutory safe harbor.

## Layout

| Path | What |
| --- | --- |
| `api/` | Go, Echo, sqlc, PostgreSQL. Owns every publication rule (`internal/publication`). |
| `web/` | Next.js, TypeScript, Tailwind. Renders what the API returns. |
| `fixtures/` | Fictional building list for local use. |
| `scripts/check.sh` | The gate: Go vet and tests, sqlc drift, web unit tests, lint, typecheck, build, then `scripts/smoke.sh`. CI runs the same script. |
| `scripts/smoke.sh` | Starts the API and the built web on a throwaway database and checks them together over HTTP. |
| `.agents/`, `.claude/` | `/war-room` and `/war-room-loop` skills, reviewer seats, findings ledger. |

## Run it locally

Needs Docker, Go 1.26+, Node 20+.

```sh
docker compose up -d db

# API on 127.0.0.1:8080. Migrations run at start.
cd api
ADMIN_EMAIL=reviewer@example.test ADMIN_PASSWORD='choose-10-or-more-chars' go run ./cmd/hcr serve

# Load the fictional buildings (other terminal, from api/)
go run ./cmd/hcr import-buildings -file ../fixtures/buildings-fictional.csv \
  -year 2024 -retrieved 2026-11-01 -source "fictional fixture"

# Web on localhost:3000
cd ../web
npm install
npm run dev
```

Then: sign up as a manager at `/signup`, search "Fictional" under *Add a building*, request authorization, submit an apartment, sign in as the reviewer at `/login`, record the checks and approve.

API settings (environment): `DATABASE_URL`, `LISTEN_ADDR` (default `127.0.0.1:8080`), `EVIDENCE_DIR` (default `./data/evidence`), `CONFIRMATION_WINDOW` (default `48h`), `ADMIN_EMAIL` and `ADMIN_PASSWORD` (creates the reviewer account; none exists without them). Web: `API_URL` (default `http://127.0.0.1:8080`), `PUBLIC_ORIGIN` (the site's own address, used in reconfirm links; required in a production build).

### Client addresses and rate limits

Reports, sign-ins and sign-ups are limited per client address. The API believes `X-Forwarded-For` only from a loopback or private peer, so the web has to tell it the truth. `npm start` runs `web/server.mjs`, which replaces any `X-Forwarded-For` a visitor sends with the address of the connection itself. Do not serve production with `next start`: it keeps the visitor's header.

If you put proxies or a load balancer in front of the web, set `TRUSTED_PROXY_HOPS` to how many there are (each must append or set `X-Forwarded-For`). Setting it higher than the real number lets visitors choose their own address again. The limits are held in memory by one API process.

## Checks

```sh
bash scripts/check.sh
```

The Go integration tests run the HTTP workflow against a real PostgreSQL database (`hcr_test`, created by the script) with a controllable clock, including expiry at the 48-hour boundary, search parameters, rate limits and the append-only history tables. Nothing in the gate drives a browser.

## Rules the code holds to

- A listing is public only when `publication.Evaluate` passes all of: authorization approved, unit identified, physically vacant, possession for a new tenancy, ready and available, stabilization documents passed review, confirmation not expired, no open report. Search and listing pages both use it, evaluated on every request.
- There is no single "verified" flag; each check has its own status and review record.
- Only a manager's explicit confirmation sets the confirmation time. Imports and reviews never refresh it.
- Uploaded documents are private: only the uploading organization and reviewers can open them.
- Labels say "Vacancy confirmed by management", "Last confirmed: …", "Stabilization documents reviewed". Never "inspected".
- Every fee is an explicit field shown to renters. Search is free.
- An organization can submit apartments only in a building where its authorization is approved.
- The newest review of a check decides it. Review, listing and authorization history cannot be edited or deleted in the database.
- Reconfirm links last 14 days and stop working when a listing is leased, withdrawn or rejected.
- A listing URL that is not public right now answers 404 (503 if the API cannot be reached).

## Known gaps

Tracked in `.agents/war-room/ledger.json` (`python3 scripts/ledger.py live`):

- No legal review yet.
- Rate limits are per address and in memory: many addresses, or more than one API process, get around them. A wrong `TRUSTED_PROXY_HOPS` defeats them.
- The wording screen is a keyword backstop. It misses look-alike spellings and is not a fair-housing compliance check.
- No email: reconfirm links are copied by hand and nothing reminds a manager before expiry.
- The web is checked over HTTP by the smoke run (forms posted without a browser). Nothing automated drives a real browser, so client-side script is untested.
- "Stabilization documents reviewed" requires a document on file; what it says is a reviewer's judgement.
- From the design, not built: listing photos, saved apartments, search alerts, map view, pet filter, square footage.
- No password reset, no multi-user organizations, no real HCR data import schedule, no deployment setup.
