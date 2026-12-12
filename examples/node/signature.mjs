// Webhook signature check. X-Danadresse-Signature is the hex HMAC-SHA256 of the
// raw request body, keyed with the secret returned once by POST /api/v1/webhooks.
import { createHmac, timingSafeEqual } from "node:crypto";

/**
 * @param {string} secret
 * @param {Buffer|string} rawBody  the bytes exactly as received (never re-serialised JSON)
 * @param {string|undefined|null} signatureHeader
 * @returns {boolean}
 */
export function verifySignature(secret, rawBody, signatureHeader) {
  if (!secret || !signatureHeader) return false;
  const expected = createHmac("sha256", secret).update(rawBody).digest();
  const given = Buffer.from(String(signatureHeader).trim().toLowerCase(), "hex");
  // timingSafeEqual throws on different lengths; a malformed header is just "invalid".
  if (given.length !== expected.length) return false;
  return timingSafeEqual(expected, given);
}
