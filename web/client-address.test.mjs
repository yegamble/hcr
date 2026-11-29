import assert from "node:assert/strict";
import { test } from "node:test";
import { clientAddress, trustedHopsFrom } from "./client-address.mjs";

test("with no proxy in front, a visitor's header is ignored", () => {
  assert.equal(clientAddress("203.0.113.7", "198.51.100.9", 0), "198.51.100.9");
  assert.equal(clientAddress(undefined, "::ffff:198.51.100.9", 0), "198.51.100.9");
  assert.equal(clientAddress(["1.1.1.1", "2.2.2.2"], "198.51.100.9", 0), "198.51.100.9");
});

test("with one proxy, only the entry it appended is believed", () => {
  assert.equal(clientAddress("198.51.100.9", "10.0.0.2", 1), "198.51.100.9");
  assert.equal(clientAddress("203.0.113.7, 198.51.100.9", "10.0.0.2", 1), "198.51.100.9");
  assert.equal(clientAddress(["203.0.113.7", "6.6.6.6, 198.51.100.9"], "10.0.0.2", 1), "198.51.100.9");
});

test("with two proxies, the visitor cannot push their own entry into place", () => {
  assert.equal(clientAddress("203.0.113.7, 198.51.100.9, 10.0.0.3", "10.0.0.2", 2), "198.51.100.9");
});

test("a header shorter than the proxy chain falls back to the socket", () => {
  assert.equal(clientAddress("", "10.0.0.2", 1), "10.0.0.2");
  assert.equal(clientAddress("198.51.100.9", "10.0.0.2", 2), "10.0.0.2");
});

test("the hop count is 0 unless set to a small whole number", () => {
  for (const v of [undefined, "", "abc", "-1", "0", "99"]) assert.equal(trustedHopsFrom(v), 0);
  assert.equal(trustedHopsFrom("1"), 1);
  assert.equal(trustedHopsFrom("2"), 2);
});
