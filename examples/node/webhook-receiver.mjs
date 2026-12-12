// Express receiver for Danadresse webhooks.
//
//   npm install
//   export DANADRESSE_WEBHOOK_SECRET=...   # "secret" from POST /api/v1/webhooks (shown once)
//   node webhook-receiver.mjs              # listens on :8080 (PORT to change)
//
// Body: {"entity","sekvensnummer","count","changes":[ids],"timestamp"}
// Headers: X-Danadresse-Signature (hex HMAC-SHA256 of the raw body), X-Danadresse-Entity.
//
// express.raw() keeps the body as a Buffer so the HMAC is computed over the exact
// bytes that were signed. express.json() would parse first and the bytes are gone.
// Answer quickly: the sender waits 6 s and does not retry.

import express from "express";
import { verifySignature } from "./signature.mjs";

const secret = (process.env.DANADRESSE_WEBHOOK_SECRET ?? "").trim();
if (!secret) {
  console.error(
    'DANADRESSE_WEBHOOK_SECRET is not set. Use the "secret" value returned when you created ' +
      "the webhook (POST /api/v1/webhooks).",
  );
  process.exit(2);
}

// Highest sekvensnummer handled per entity. Use a database in production, and on a
// gap re-pull /replikering/<entitet>/haendelser?sekvensnummerfra=<last>.
const lastSeen = new Map();

function handle(event) {
  const seq = Number(event.sekvensnummer ?? 0);
  if (seq && seq <= (lastSeen.get(event.entity) ?? 0)) {
    console.log(`skip duplicate ${event.entity} #${seq}`);
    return;
  }
  lastSeen.set(event.entity, Math.max(seq, lastSeen.get(event.entity) ?? 0));
  // Real work: fetch each changed id (GET /adresser/{id}) and update your copy.
  console.log(`${event.entity} #${seq}: ${event.count} changed, first ids`, (event.changes ?? []).slice(0, 3));
}

const app = express();

app.post("/webhooks/danadresse", express.raw({ type: "*/*", limit: "1mb" }), (req, res) => {
  const raw = Buffer.isBuffer(req.body) ? req.body : Buffer.alloc(0);
  if (!verifySignature(secret, raw, req.get("X-Danadresse-Signature"))) {
    return res.status(401).send("invalid signature");
  }
  let event;
  try {
    event = JSON.parse(raw.toString("utf8"));
  } catch {
    return res.status(400).send("invalid json");
  }
  res.status(200).send("ok");
  setImmediate(() => handle(event)); // work after the response is sent
});

const port = Number(process.env.PORT ?? 8080);
app.listen(port, () => console.log(`listening on http://0.0.0.0:${port}/webhooks/danadresse`));
