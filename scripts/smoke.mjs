// End-to-end check over HTTP against a running API and production web build
// (started by scripts/smoke.sh on a throwaway database). It posts the real
// forms without a browser, so it covers the server, not client-side script.
import assert from "node:assert/strict";

const API = `${process.env.SMOKE_API}/api/v1`;
const WEB = process.env.SMOKE_WEB;
const ADMIN = { email: process.env.ADMIN_EMAIL, password: process.env.ADMIN_PASSWORD };

async function api(method, path, { token, body, form } = {}) {
  const headers = {};
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body) headers["Content-Type"] = "application/json";
  const res = await fetch(API + path, { method, headers, body: form ?? (body ? JSON.stringify(body) : undefined) });
  const text = await res.text();
  return { status: res.status, data: text && res.headers.get("content-type")?.includes("json") ? JSON.parse(text) : null };
}

async function must(want, method, path, opts) {
  const res = await api(method, path, opts);
  assert.equal(res.status, want, `${method} ${path}`);
  return res.data;
}

const decode = (s) => s.replace(/&quot;/g, '"').replace(/&#x27;/g, "'").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");

// Submits a server-rendered form the way a browser without script would.
async function postForm(path, fields, headers = {}) {
  const html = await (await fetch(WEB + path)).text();
  const form = new FormData();
  for (const [tag] of html.matchAll(/<input\b[^>]*type="hidden"[^>]*>/g)) {
    const name = tag.match(/\bname="([^"]*)"/)?.[1];
    if (name?.startsWith("$ACTION")) form.set(decode(name), decode(tag.match(/\bvalue="([^"]*)"/)?.[1] ?? ""));
  }
  assert.ok([...form.keys()].length > 0, `no form action found on ${path}`);
  for (const [k, v] of Object.entries(fields)) form.set(k, v);
  return fetch(WEB + path, { method: "POST", body: form, headers, redirect: "manual" });
}

const page = (path, init) => fetch(WEB + path, { redirect: "manual", ...init });

// ---- a public listing, made the way a manager and a reviewer would ----
const admin = (await must(200, "POST", "/auth/login", { body: ADMIN })).token;
const manager = (
  await must(201, "POST", "/auth/signup", {
    body: { email: "smoke-manager@example.test", password: "smoke-password-1", organization_name: "Smoke Test Management", organization_kind: "manager" },
  })
).token;
const building = (await must(200, "GET", "/manager/buildings?q=101%20Fictional", { token: manager })).buildings[0].id;
const auth = await must(201, "POST", "/manager/authorizations", { token: manager, body: { building_id: building, relationship: "managing_agent" } });

const listingBody = (apartment) => ({
  building_id: building, apartment, bedrooms: 1, bathrooms: 1, monthly_rent_cents: 240000, application_fee_cents: 2000,
  security_deposit_cents: 240000, description: "Fictional smoke-test apartment.", contact_email: "leasing@example.test",
  attest_vacant: true, attest_possession: true, attest_ready: true,
});
// Not approved yet: the building cannot be advertised.
await must(403, "POST", "/manager/listings", { token: manager, body: listingBody("1A") });
await must(204, "POST", `/admin/authorizations/${auth.id}/decision`, { token: admin, body: { decision: "approved" } });

async function submit(apartment) {
  const { id } = await must(201, "POST", "/manager/listings", { token: manager, body: listingBody(apartment) });
  return id;
}
async function publish(id) {
  const form = new FormData();
  form.set("claim", "stabilization");
  form.set("listing_id", String(id));
  form.set("file", new Blob(["%PDF-1.4 fictional rider"], { type: "application/pdf" }), "rider.pdf");
  await must(201, "POST", "/manager/evidence", { token: manager, form });
  for (const claim of ["unit_identity", "physical_vacancy", "possession", "ready_available", "stabilization"]) {
    await must(204, "POST", `/admin/listings/${id}/claims`, { token: admin, body: { claim, outcome: "passed" } });
  }
  await must(204, "POST", `/admin/listings/${id}/decision`, { token: admin, body: { decision: "approved" } });
  await must(204, "POST", `/manager/listings/${id}/status`, { token: manager, body: { action: "confirm" } });
}

const shown = await submit("1A");
const pending = await submit("2B");
await publish(shown);

// ---- what a renter can reach ----
let res = await page(`/listings/${shown}`);
assert.equal(res.status, 200, "public listing page");
assert.ok((await res.text()).includes("101 Fictional Avenue"), "public listing page shows the address");

for (const path of [`/listings/${pending}`, "/listings/999999", "/listings/abc"]) {
  res = await page(path);
  assert.equal(res.status, 404, `${path} must not be served`);
  assert.equal(res.headers.get("x-robots-tag"), "noindex", path);
  const body = await res.text();
  assert.ok(!body.includes("Fictional Avenue") && !body.includes("leasing@example.test"), `${path} leaks listing details`);
}
const linksTo = async (id) => (await (await page("/")).text()).includes(`href="/listings/${id}"`);
assert.ok(await linksTo(shown), "home page lists the public apartment");
assert.ok(!(await linksTo(pending)), "home page must not list the unreviewed apartment");

// ---- a made-up X-Forwarded-For does not buy a fresh sign-in allowance ----
let limited = false;
for (let i = 0; i < 12 && !limited; i++) {
  res = await postForm("/login", { email: ADMIN.email, password: "wrong-password" }, { "X-Forwarded-For": `203.0.113.${i + 1}` });
  limited = (await res.text()).includes("Too many attempts");
}
assert.ok(limited, "forged X-Forwarded-For let 12 failed sign-ins through unlimited");

// ---- reporting through the web hides the listing at once ----
res = await postForm(`/listings/${shown}`, { listing_id: String(shown), reason: "occupied", detail: "", contact: "" });
assert.equal(res.status, 303, "report form redirects");
assert.match(res.headers.get("location") ?? "", /\/\?reported=1$/);
assert.equal((await page(`/listings/${shown}`)).status, 404, "reported listing page is gone");
await must(404, "GET", `/listings/${shown}`);
assert.ok(!(await linksTo(shown)), "reported listing left the home page");

console.log("smoke: all checks passed");
