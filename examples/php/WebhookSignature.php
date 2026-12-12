<?php
/**
 * Webhook signature check. X-Danadresse-Signature is the hex HMAC-SHA256 of the raw
 * request body, keyed with the secret returned once by POST /api/v1/webhooks.
 */

declare(strict_types=1);

function danadresse_verify_signature(string $secret, string $rawBody, ?string $signatureHeader): bool
{
    if ($secret === '' || $signatureHeader === null || $signatureHeader === '') {
        return false;
    }
    $expected = hash_hmac('sha256', $rawBody, $secret);
    // hash_equals is constant time; never compare signatures with == or ===.
    return hash_equals($expected, strtolower(trim($signatureHeader)));
}
