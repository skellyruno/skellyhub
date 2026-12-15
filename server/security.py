"""Passwords, bearer sessions, signed license grants, Stripe event verification."""
import base64
import hashlib
import hmac
import json
import os
import secrets
import time
from pathlib import Path

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives import serialization
from .database import data_dir


def b64url(b: bytes) -> str:
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode("ascii")


def hash_secret(s: str) -> str:
    return hashlib.sha256(s.encode("utf-8")).hexdigest()


def make_password_hash(password: str) -> tuple[str, str]:
    salt = secrets.token_bytes(16)
    digest = hashlib.scrypt(password.encode(), salt=salt, n=2**14, r=8, p=1)
    return b64url(salt), b64url(digest)


def verify_password(password: str, salt: str, digest: str) -> bool:
    raw_salt = base64.urlsafe_b64decode(salt + "=" * (-len(salt) % 4))
    check = hashlib.scrypt(password.encode(), salt=raw_salt, n=2**14, r=8, p=1)
    return hmac.compare_digest(b64url(check), digest)


def signing_key():
    val = os.environ.get("SKELLY_LICENSE_SIGNING_SEED", "")
    if val:
        data = base64.b64decode(val, validate=True)
        if len(data) != 32:
            raise ValueError("SKELLY_LICENSE_SIGNING_SEED must be base64 of 32 bytes")
    else:
        root = data_dir()
        root.mkdir(parents=True, exist_ok=True)
        path = root / "private_ed25519_seed"
        if not path.exists():
            seed = secrets.token_bytes(32)
            try:
                fd = os.open(str(path), os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
                with os.fdopen(fd, "wb") as f:
                    f.write(seed)
            except FileExistsError:
                pass
        data = path.read_bytes()
        if len(data) != 32:
            raise RuntimeError("Invalid signing key in data directory")
    return Ed25519PrivateKey.from_private_bytes(data)


def public_key_base64() -> str:
    return base64.b64encode(signing_key().public_key().public_bytes(
        encoding=serialization.Encoding.Raw, format=serialization.PublicFormat.Raw)).decode("ascii")


def signed_grant(payload: dict) -> str:
    # Compact canonical payload; a license is not an opaque server API token.
    message = json.dumps(payload, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return b64url(message) + "." + b64url(signing_key().sign(message))


def verify_stripe_signature(body: bytes, header: str, secret: str, now: int | None = None) -> bool:
    if not secret:
        return False
    fields = {}
    for segment in header.split(","):
        k, _, v = segment.strip().partition("=")
        fields.setdefault(k, []).append(v)
    try:
        timestamp = int(fields.get("t", [""])[0])
    except ValueError:
        return False
    now = now or int(time.time())
    if abs(now - timestamp) > 300:
        return False
    signed = str(timestamp).encode() + b"." + body
    expected = hmac.new(secret.encode(), signed, hashlib.sha256).hexdigest()
    return any(hmac.compare_digest(v, expected) for v in fields.get("v1", []))
