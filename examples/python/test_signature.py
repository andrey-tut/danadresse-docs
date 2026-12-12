"""Offline tests for webhook_receiver.verify_signature.

    pytest test_signature.py
    python test_signature.py        # same tests without pytest
"""
from __future__ import annotations

import hashlib
import hmac
import json

from webhook_receiver import verify_signature

SECRET = "whsec_example_not_a_real_secret"
BODY = (b'{"entity":"adresse","sekvensnummer":123456,"count":1,'
        b'"changes":["0a3f50ae-b4ee-32b8-e044-0003ba298018"],'
        b'"timestamp":"2026-10-15T08:00:00Z"}')


def sign(secret: str, body: bytes) -> str:
    # Same computation the sender does: hex HMAC-SHA256 over the raw body.
    return hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()


def test_valid_signature_is_accepted():
    assert verify_signature(SECRET, BODY, sign(SECRET, BODY))


def test_uppercase_hex_and_whitespace_are_accepted():
    assert verify_signature(SECRET, BODY, "  " + sign(SECRET, BODY).upper() + "\n")


def test_tampered_body_is_rejected():
    tampered = BODY.replace(b"123456", b"123457")
    assert not verify_signature(SECRET, tampered, sign(SECRET, BODY))


def test_wrong_secret_is_rejected():
    assert not verify_signature(SECRET, BODY, sign("another-secret", BODY))


def test_missing_header_or_secret_is_rejected():
    assert not verify_signature(SECRET, BODY, None)
    assert not verify_signature(SECRET, BODY, "")
    assert not verify_signature("", BODY, sign("", BODY))


def test_reserialised_json_does_not_match():
    # Why you must verify the raw bytes: parsing and dumping again changes them.
    reserialised = json.dumps(json.loads(BODY)).encode()
    assert reserialised != BODY
    assert not verify_signature(SECRET, reserialised, sign(SECRET, BODY))


if __name__ == "__main__":
    tests = [(n, f) for n, f in sorted(globals().items()) if n.startswith("test_") and callable(f)]
    for name, fn in tests:
        fn()
        print("ok  ", name)
    print(f"{len(tests)} passed")
