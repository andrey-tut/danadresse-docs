<?php
/**
 * Offline tests for danadresse_verify_signature():  php test-signature.php
 */

declare(strict_types=1);

require __DIR__ . '/WebhookSignature.php';

$secret = 'whsec_example_not_a_real_secret';
$body = '{"entity":"adresse","sekvensnummer":123456,"count":1,'
    . '"changes":["0a3f50ae-b4ee-32b8-e044-0003ba298018"],"timestamp":"2026-10-15T08:00:00Z"}';
$sign = static fn (string $s, string $b): string => hash_hmac('sha256', $b, $s);

$failures = 0;
$check = static function (string $name, bool $ok) use (&$failures): void {
    echo ($ok ? 'ok   ' : 'FAIL '), $name, "\n";
    if (!$ok) {
        $failures++;
    }
};

$check('valid signature is accepted',
    danadresse_verify_signature($secret, $body, $sign($secret, $body)));
$check('uppercase hex and whitespace are accepted',
    danadresse_verify_signature($secret, $body, ' ' . strtoupper($sign($secret, $body)) . "\n"));
$check('tampered body is rejected',
    !danadresse_verify_signature($secret, str_replace('123456', '123457', $body), $sign($secret, $body)));
$check('wrong secret is rejected',
    !danadresse_verify_signature($secret, $body, $sign('another-secret', $body)));
$check('missing header is rejected',
    !danadresse_verify_signature($secret, $body, null) && !danadresse_verify_signature($secret, $body, ''));
$check('empty secret is rejected',
    !danadresse_verify_signature('', $body, $sign('', $body)));
$reserialised = json_encode(json_decode($body, true), JSON_PRETTY_PRINT);
$check('re-serialised JSON does not match (verify the raw bytes)',
    $reserialised !== $body && !danadresse_verify_signature($secret, $reserialised, $sign($secret, $body)));

if ($failures > 0) {
    echo "$failures failed\n";
    exit(1);
}
echo "all passed\n";
