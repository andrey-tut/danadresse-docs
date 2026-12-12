// Offline tests for signature.mjs:  node --test test-signature.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { verifySignature } from "./signature.mjs";

const SECRET = "whsec_example_not_a_real_secret";
const BODY = Buffer.from(
  '{"entity":"adresse","sekvensnummer":123456,"count":1,' +
    '"changes":["0a3f50ae-b4ee-32b8-e044-0003ba298018"],"timestamp":"2026-10-15T08:00:00Z"}',
);
const sign = (secret, body) => createHmac("sha256", secret).update(body).digest("hex");

test("valid signature is accepted", () => {
  assert.equal(verifySignature(SECRET, BODY, sign(SECRET, BODY)), true);
});

test("uppercase hex and surrounding whitespace are accepted", () => {
  assert.equal(verifySignature(SECRET, BODY, ` ${sign(SECRET, BODY).toUpperCase()}\n`), true);
});

test("tampered body is rejected", () => {
  const tampered = Buffer.from(BODY.toString().replace("123456", "123457"));
  assert.equal(verifySignature(SECRET, tampered, sign(SECRET, BODY)), false);
});

test("wrong secret is rejected", () => {
  assert.equal(verifySignature(SECRET, BODY, sign("another-secret", BODY)), false);
});

test("missing or malformed header is rejected without throwing", () => {
  assert.equal(verifySignature(SECRET, BODY, undefined), false);
  assert.equal(verifySignature(SECRET, BODY, ""), false);
  assert.equal(verifySignature(SECRET, BODY, "abc"), false);
  assert.equal(verifySignature(SECRET, BODY, "zz".repeat(32)), false);
});

test("re-serialised JSON does not match (verify the raw bytes)", () => {
  const reserialised = Buffer.from(JSON.stringify(JSON.parse(BODY.toString()), null, 1));
  assert.notDeepEqual(reserialised, BODY);
  assert.equal(verifySignature(SECRET, reserialised, sign(SECRET, BODY)), false);
});
