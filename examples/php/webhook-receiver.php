<?php
/**
 * Plain-PHP receiver for Danadresse webhooks. Point the webhook URL at this file.
 *
 *   export DANADRESSE_WEBHOOK_SECRET=...   # "secret" from POST /api/v1/webhooks (shown once)
 *   php -S 0.0.0.0:8080 webhook-receiver.php
 *
 * Body: {"entity","sekvensnummer","count","changes":[ids],"timestamp"}
 * Headers: X-Danadresse-Signature (hex HMAC-SHA256 of the raw body), X-Danadresse-Entity.
 *
 * Read the body with php://input (the raw bytes) and verify BEFORE json_decode.
 * Answer fast: the sender waits 6 s and does not retry. In a framework, put the
 * event on a queue and return 200; here we only append it to a file.
 */

declare(strict_types=1);

require __DIR__ . '/WebhookSignature.php';

$secret = trim((string) getenv('DANADRESSE_WEBHOOK_SECRET'));
if ($secret === '') {
    http_response_code(500);
    error_log('DANADRESSE_WEBHOOK_SECRET is not set. Use the "secret" value returned when you created '
        . 'the webhook (POST /api/v1/webhooks).');
    echo "receiver not configured\n";
    exit;
}

if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'POST') {
    http_response_code(405);
    header('Allow: POST');
    exit;
}

$raw = (string) file_get_contents('php://input');
$signature = $_SERVER['HTTP_X_DANADRESSE_SIGNATURE'] ?? null;

if (!danadresse_verify_signature($secret, $raw, $signature)) {
    http_response_code(401);
    echo "invalid signature\n";
    exit;
}

$event = json_decode($raw, true);
if (!is_array($event)) {
    http_response_code(400);
    echo "invalid json\n";
    exit;
}

// Deliveries can repeat or be missed. Keep the highest sekvensnummer per entity
// (in your database) and skip anything at or below it; on a gap, re-pull
// /replikering/<entitet>/haendelser?sekvensnummerfra=<last>.
$stateFile = sys_get_temp_dir() . '/danadresse-webhook-state.json';
$state = is_file($stateFile) ? (json_decode((string) file_get_contents($stateFile), true) ?: []) : [];
$entity = (string) ($event['entity'] ?? '');
$seq = (int) ($event['sekvensnummer'] ?? 0);

if ($seq > 0 && $seq <= ($state[$entity] ?? 0)) {
    http_response_code(200);
    echo "duplicate\n";
    exit;
}
$state[$entity] = max($seq, $state[$entity] ?? 0);
file_put_contents($stateFile, json_encode($state), LOCK_EX);

// Queue the real work (fetch each changed id with GET /adresser/{id} ...).
file_put_contents(sys_get_temp_dir() . '/danadresse-webhook-events.ndjson', $raw . "\n", FILE_APPEND | LOCK_EX);
error_log(sprintf('%s #%d: %d changed', $entity, $seq, (int) ($event['count'] ?? 0)));

http_response_code(200);
echo "ok\n";
