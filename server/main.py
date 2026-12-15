"""Skelly Hub API: catalog, release downloads, account licensing, and payments.

Run with: python -m uvicorn server.main:app --host 127.0.0.1 --port 8765
Set SKELLY_DATA_DIR to a persistent directory; never publicly expose development HTTP.
"""
from __future__ import annotations

import json
import os
import re
import secrets
import time
from collections import defaultdict, deque
from contextlib import asynccontextmanager, contextmanager
from pathlib import Path

import httpx
from fastapi import Depends, FastAPI, Header, HTTPException, Request
from fastapi.responses import FileResponse, HTMLResponse
from pydantic import BaseModel, Field

from .database import connect, data_dir, initialize
from .security import (hash_secret, make_password_hash, public_key_base64,
                       signed_grant, verify_password, verify_stripe_signature)


def now() -> int:
    return int(time.time())


@contextmanager
def db_session():
    db = connect()
    try:
        yield db
    finally:
        db.close()


@asynccontextmanager
async def lifespan(app: FastAPI):
    initialize()
    # Generate or load a PERSISTENT signing seed. Back it up outside of this instance.
    public_key_base64()
    yield


app = FastAPI(title="Skelly Hub API", version="0.1.0", lifespan=lifespan,
              docs_url=None if os.environ.get("SKELLY_PRODUCTION") == "1" else "/docs")


class AuthRequest(BaseModel):
    email: str = Field(min_length=3, max_length=254)
    password: str = Field(min_length=12, max_length=128)


class SlugRequest(BaseModel):
    slug: str = Field(pattern=r"^[a-z0-9][a-z0-9-]{1,60}$")


class ActivationRequest(SlugRequest):
    device_id: str = Field(pattern=r"^[a-f0-9]{32}$")


class RedeemRequest(BaseModel):
    code: str = Field(min_length=20, max_length=100)


# Single-process, best-effort throttling. Put proper auth abuse protection at the gateway.
_attempts: dict[tuple[str, str], deque] = defaultdict(deque)


def auth_throttle(request: Request, action: str):
    key = (request.client.host if request.client else "unknown", action)
    queue = _attempts[key]
    stamp = now()
    while queue and queue[0] < stamp - 600:
        queue.popleft()
    if len(queue) >= 15:
        raise HTTPException(429, "Too many requests; try again later")
    queue.append(stamp)


def email_normalized(raw: str) -> str:
    email = raw.strip().lower()
    if not re.fullmatch(r"[^\s@]+@[^\s@]+\.[^\s@]+", email):
        raise HTTPException(422, "Enter a valid email address")
    return email


def get_user(authorization: str | None = Header(default=None)):
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(401, "Sign in to continue")
    token = authorization.removeprefix("Bearer ").strip()
    if not token or len(token) > 256:
        raise HTTPException(401, "Invalid session")
    with db_session() as db:
        row = db.execute("""
            SELECT u.id,u.email FROM sessions s JOIN users u ON s.user_id=u.id
            WHERE s.token_hash=? AND s.expires_at>?
        """, (hash_secret(token), now())).fetchone()
        if not row:
            raise HTTPException(401, "Session expired; sign in again")
        return dict(row)


def optional_user(authorization: str | None = Header(default=None)):
    if not authorization:
        return None
    return get_user(authorization)


def product_or_404(db, slug):
    p = db.execute("SELECT * FROM products WHERE slug=?", (slug,)).fetchone()
    if p is None:
        raise HTTPException(404, "Unknown product")
    return p


def latest_release(db, slug):
    return db.execute("SELECT * FROM releases WHERE slug=? ORDER BY id DESC LIMIT 1", (slug,)).fetchone()


def available_entitlement(db, user_id: int, slug: str):
    row = db.execute("SELECT * FROM entitlements WHERE user_id=? AND slug=?", (user_id, slug)).fetchone()
    if row is None or row["revoked_at"] is not None:
        return None
    if row["expires_at"] is not None and row["expires_at"] <= now():
        return None
    return row


def entitlement_status(db, user_id: int, slug: str) -> dict:
    row = db.execute("SELECT * FROM entitlements WHERE user_id=? AND slug=?", (user_id, slug)).fetchone()
    if not row:
        return {"plan": "none", "expires_at": None}
    state = "revoked" if row["revoked_at"] else "expired" if row["expires_at"] and row["expires_at"] <= now() else row["kind"]
    return {"plan": state, "expires_at": row["expires_at"]}


def release_dict(r):
    if not r:
        return None
    return {"version": r["version"], "sha256": r["sha256"],
            "size_bytes": r["size_bytes"], "published_at": r["published_at"]}


@app.get("/", response_class=HTMLResponse)
def home():
    page = Path(__file__).parent / "static" / "index.html"
    return HTMLResponse(page.read_text(encoding="utf-8"), headers={"Cache-Control": "public, max-age=300"})


@app.get("/v1/hub-release")
def hub_release():
    path = data_dir() / "public" / "hub-current.json"
    if not path.is_file():
        raise HTTPException(404, "Hub installer not published")
    metadata = json.loads(path.read_text(encoding="utf-8"))
    return {"file_name": metadata["file_name"], "sha256": metadata["sha256"],
            "size_bytes": metadata["size_bytes"], "version": metadata["version"]}


@app.get("/download-hub")
def download_hub():
    path = data_dir() / "public" / "hub-current.json"
    if not path.is_file():
        raise HTTPException(404, "Hub installer not published")
    metadata = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(metadata.get("file_name"), str) or not re.fullmatch(r"SkellyHub(?:Setup)?-[0-9a-f]{16}\.exe",metadata["file_name"]):
        raise HTTPException(503, "Invalid publisher installer metadata")
    target = path.parent / metadata["file_name"]
    if not target.is_file():
        raise HTTPException(503, "Installer binary is unavailable")
    label = "SkellyHubSetup.exe" if metadata["is_setup"] else "SkellyHub.exe"
    return FileResponse(target, media_type="application/octet-stream", filename=label,
                        headers={"Cache-Control": "public, max-age=300", "X-Content-Type-Options": "nosniff"})


@app.get("/purchase-success", response_class=HTMLResponse)
def purchase_success():
    return """<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Skelly checkout</title><body style="background:#0d120d;color:#e9f6df;font-family:sans-serif;padding:48px;max-width:680px;margin:auto"><h1>Thanks for your Skelly purchase.</h1><p>Payment is being verified by the server. Open Skelly Hub and select Refresh to see your license when the payment confirmation arrives.</p><p>If you do not see your license, contact support and include your Stripe receipt.</p></body></html>"""


@app.get("/purchase-cancelled", response_class=HTMLResponse)
def purchase_cancelled():
    return """<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Checkout cancelled</title><body style="background:#0d120d;color:#e9f6df;font-family:sans-serif;padding:48px;max-width:680px;margin:auto"><h1>Checkout cancelled.</h1><p>You were not granted a paid license. Return to Skelly Hub whenever you are ready.</p></body></html>"""


@app.get("/v1/health")
def health():
    return {"status": "ok", "server": "skelly-hub", "version": "0.1.0"}


@app.get("/v1/public-key")
def pubkey():
    return {"algorithm": "Ed25519", "key_base64": public_key_base64()}


@app.get("/v1/catalog")
def catalog():
    with db_session() as db:
        products = []
        for p in db.execute("SELECT * FROM products ORDER BY name COLLATE NOCASE"):
            r = latest_release(db, p["slug"])
            products.append({"slug": p["slug"], "name": p["name"], "kind": p["kind"],
                             "repo": p["repo"], "tier": p["tier"],
                             "trial_days": p["trial_days"], "display_price": p["display_price"], "description": p["description"],
                             "release": release_dict(r)})
    return {"products": products, "updated_at": now()}


@app.post("/v1/auth/register")
def register(body: AuthRequest, request: Request):
    auth_throttle(request, "register")
    email = email_normalized(body.email)
    salt, digest = make_password_hash(body.password)
    with db_session() as db:
        try:
            db.execute("INSERT INTO users(email,password_salt,password_hash,created_at) VALUES(?,?,?,?)",
                       (email, salt, digest, now()))
        except Exception as e:
            if "UNIQUE constraint failed" in str(e):
                raise HTTPException(409, "Account already exists") from None
            raise
    return {"registered": True, "next": "login", "email_verification": "not_configured"}


@app.post("/v1/auth/login")
def login(body: AuthRequest, request: Request):
    auth_throttle(request, "login")
    email = email_normalized(body.email)
    with db_session() as db:
        row = db.execute("SELECT * FROM users WHERE email=?", (email,)).fetchone()
        if not row or not verify_password(body.password, row["password_salt"], row["password_hash"]):
            raise HTTPException(401, "Invalid email or password")
        token = secrets.token_urlsafe(48)
        expiry = now() + 30 * 86400
        db.execute("INSERT INTO sessions VALUES (?,?,?)", (hash_secret(token), row["id"], expiry))
    return {"token": token, "expires_at": expiry, "email": email}


@app.post("/v1/auth/logout")
def logout(authorization: str | None = Header(default=None), user=Depends(get_user)):
    with db_session() as db:
        db.execute("DELETE FROM sessions WHERE token_hash=?", (hash_secret(authorization.removeprefix("Bearer ").strip()),))
    return {"logged_out": True}


@app.get("/v1/me")
def me(user=Depends(get_user)):
    with db_session() as db:
        entitlements = {p["slug"]: entitlement_status(db, user["id"], p["slug"])
                        for p in db.execute("SELECT slug FROM products")}
    return {"email": user["email"], "entitlements": entitlements}


@app.post("/v1/trials/start")
def trial(body: SlugRequest, user=Depends(get_user)):
    with db_session() as db:
        db.execute("BEGIN IMMEDIATE")
        p = product_or_404(db, body.slug)
        if p["tier"] != "paid" or p["trial_days"] <= 0:
            raise HTTPException(400, "This product does not offer a trial")
        if latest_release(db, body.slug) is None:
            raise HTTPException(409, "Trial has not been published yet")
        existing = db.execute("SELECT * FROM entitlements WHERE user_id=? AND slug=?", (user["id"], body.slug)).fetchone()
        if existing:
            if existing["kind"] == "paid" and existing["revoked_at"] is None:
                return {"plan": "paid", "message": "Already owned"}
            raise HTTPException(409, "Trial has already been used for this account")
        expires = now() + p["trial_days"] * 86400
        db.execute("INSERT INTO entitlements(user_id,slug,kind,started_at,expires_at) VALUES(?,?,?,?,?)",
                   (user["id"], body.slug, "trial", now(), expires))
        db.commit()
    return {"plan": "trial", "expires_at": expires}


@app.post("/v1/keys/redeem")
def redeem(body: RedeemRequest, user=Depends(get_user)):
    code_hash = hash_secret(body.code.strip().upper())
    with db_session() as db:
        db.execute("BEGIN IMMEDIATE")
        row = db.execute("SELECT * FROM redeem_codes WHERE code_hash=?", (code_hash,)).fetchone()
        if row is None or row["redeemed_user_id"] is not None:
            raise HTTPException(400, "Invalid or already redeemed license key")
        changed = db.execute("UPDATE redeem_codes SET redeemed_user_id=?, redeemed_at=? WHERE code_hash=? AND redeemed_user_id IS NULL",
                             (user["id"], now(), code_hash))
        if changed.rowcount != 1:
            raise HTTPException(409, "License key already claimed")
        db.execute("""INSERT INTO entitlements(user_id,slug,kind,started_at,expires_at,revoked_at)
                      VALUES(?,?, 'paid',?,NULL,NULL) ON CONFLICT(user_id,slug) DO UPDATE SET
                      kind='paid',expires_at=NULL,revoked_at=NULL""", (user["id"], row["slug"], now()))
        db.commit()
    return {"redeemed": True, "slug": row["slug"], "plan": "paid"}


@app.post("/v1/licenses/activate")
def activate(body: ActivationRequest, user=Depends(get_user)):
    with db_session() as db:
        db.execute("BEGIN IMMEDIATE")
        p = product_or_404(db, body.slug)
        if p["tier"] == "unconfigured":
            raise HTTPException(409, "Licensing has not been configured")
        if p["tier"] == "free":
            kind, expires, entitlement_id = "free", None, None
        else:
            ent = available_entitlement(db, user["id"], body.slug)
            if ent is None:
                raise HTTPException(403, "No active paid license or trial")
            kind, expires, entitlement_id = ent["kind"], ent["expires_at"], ent["id"]
            activation = db.execute("SELECT 1 FROM activations WHERE entitlement_id=? AND device_id=?",
                                    (entitlement_id, body.device_id)).fetchone()
            if not activation:
                count = db.execute("SELECT COUNT(*) FROM activations WHERE entitlement_id=?", (entitlement_id,)).fetchone()[0]
                if count >= 2:
                    raise HTTPException(403, "Two devices already activated; contact support to reset")
                db.execute("INSERT INTO activations VALUES(?,?,?,?)", (entitlement_id, body.device_id, now(), now()))
            else:
                db.execute("UPDATE activations SET last_seen=? WHERE entitlement_id=? AND device_id=?",
                           (now(), entitlement_id, body.device_id))
        db.commit()
    grant = signed_grant({"iss": "Skelly Hub", "version": 1, "product_id": body.slug,
                          "user_id": str(user["id"]), "entitlement_id": str(entitlement_id) if entitlement_id else "free",
                          "device_id": body.device_id, "plan": kind, "issued_at": now(),
                          "expires_at": expires, "nonce": secrets.token_hex(8)})
    return {"license": grant, "plan": kind, "expires_at": expires,
            "algorithm": "Ed25519"}


@app.post("/v1/licenses/deactivate")
def deactivate(body: ActivationRequest, user=Depends(get_user)):
    with db_session() as db:
        ent = db.execute("SELECT id FROM entitlements WHERE user_id=? AND slug=?", (user["id"], body.slug)).fetchone()
        if ent is None:
            raise HTTPException(404, "No license for this product")
        deleted = db.execute("DELETE FROM activations WHERE entitlement_id=? AND device_id=?",
                             (ent["id"], body.device_id))
    return {"released": bool(deleted.rowcount), "note": "This stops future renewals; a copied offline license remains valid until its signed expiry"}


@app.get("/v1/downloads/{slug}")
def download(slug: str, user=Depends(optional_user)):
    with db_session() as db:
        p = product_or_404(db, slug)
        r = latest_release(db, slug)
        if r is None:
            raise HTTPException(404, "No published release")
        if p["tier"] == "unconfigured":
            raise HTTPException(409, "License tier is not configured")
        if p["tier"] == "paid" and (user is None or available_entitlement(db, user["id"], slug) is None):
            raise HTTPException(403, "Sign in and purchase or start a trial to download")
        file_name = r["file_name"]
        # Publisher uploads only via trusted CLI; no user-supplied paths from this API.
        path = data_dir() / "releases" / file_name
        if not path.is_file():
            raise HTTPException(503, "Release is listed but its storage file is missing")
    return FileResponse(path, filename=f"{slug}-{r['version']}.zip", media_type="application/zip",
                        headers={"Cache-Control": "private, no-store", "X-Content-Type-Options": "nosniff"})


@app.post("/v1/checkout/{slug}")
async def checkout(slug: str, user=Depends(get_user)):
    secret = os.environ.get("STRIPE_SECRET_KEY", "")
    base = os.environ.get("SKELLY_CHECKOUT_BASE", "")
    if not secret or not base.startswith("https://"):
        raise HTTPException(503, "Checkout not configured")
    with db_session() as db:
        p = product_or_404(db, slug)
        if p["tier"] != "paid" or not p["stripe_price_id"] or not latest_release(db, slug):
            raise HTTPException(409, "Paid release is not configured")
        ent = available_entitlement(db, user["id"], slug)
        if ent and ent["kind"] == "paid":
            raise HTTPException(409, "Product already owned")
        price_id = p["stripe_price_id"]
    payload = {
        "mode": "payment", "line_items[0][price]": price_id, "line_items[0][quantity]": "1",
        "success_url": base.rstrip("/") + "/purchase-success?session_id={CHECKOUT_SESSION_ID}",
        "cancel_url": base.rstrip("/") + "/purchase-cancelled",
        "client_reference_id": str(user["id"]), "metadata[slug]": slug,
        "metadata[price_id]": price_id,
    }
    try:
        async with httpx.AsyncClient(timeout=15) as client:
            resp = await client.post("https://api.stripe.com/v1/checkout/sessions", data=payload,
                                     auth=(secret, ""))
        if resp.status_code >= 400:
            raise HTTPException(502, "Payment provider rejected the checkout request")
        remote = resp.json()
        url = remote.get("url", "")
        if not isinstance(url, str) or not url.startswith("https://checkout.stripe.com/"):
            raise HTTPException(502, "Unexpected checkout URL")
        return {"checkout_url": url}
    except httpx.RequestError:
        raise HTTPException(502, "Could not reach payment provider") from None


@app.post("/v1/stripe/webhook")
async def stripe_webhook(request: Request):
    raw = await request.body()
    if len(raw) > 1024 * 1024:
        raise HTTPException(413, "Event too large")
    if not verify_stripe_signature(raw, request.headers.get("Stripe-Signature", ""),
                                   os.environ.get("STRIPE_WEBHOOK_SECRET", "")):
        raise HTTPException(400, "Invalid payment signature")
    try:
        event = json.loads(raw)
    except ValueError:
        raise HTTPException(400, "Invalid event JSON") from None
    event_id = event.get("id")
    event_type = event.get("type")
    obj = event.get("data", {}).get("object", {})
    if not isinstance(event_id, str) or not isinstance(event_type, str) or not isinstance(obj, dict):
        raise HTTPException(400, "Malformed event")
    with db_session() as db:
        db.execute("BEGIN IMMEDIATE")
        if db.execute("SELECT 1 FROM stripe_events WHERE event_id=?", (event_id,)).fetchone():
            return {"duplicate": True}
        if event_type in ("checkout.session.completed", "checkout.session.async_payment_succeeded"):
            if obj.get("mode") == "payment" and obj.get("payment_status") == "paid":
                slug = obj.get("metadata", {}).get("slug")
                price_id = obj.get("metadata", {}).get("price_id")
                user_ref = obj.get("client_reference_id")
                sess = obj.get("id")
                if not isinstance(slug, str) or not isinstance(user_ref, str) or not user_ref.isdecimal() or not isinstance(sess, str):
                    raise HTTPException(400, "Invalid purchase metadata")
                p = db.execute("SELECT * FROM products WHERE slug=?", (slug,)).fetchone()
                if not p or p["tier"] != "paid" or not p["stripe_price_id"] or p["stripe_price_id"] != price_id:
                    raise HTTPException(400, "Price mismatch for checkout")
                uid = int(user_ref)
                if not db.execute("SELECT 1 FROM users WHERE id=?", (uid,)).fetchone():
                    raise HTTPException(400, "Unknown purchasing account")
                payment_intent = obj.get("payment_intent")
                if not isinstance(payment_intent, str) or not payment_intent:
                    raise HTTPException(400, "Missing payment intent")
                refunded = db.execute("SELECT 1 FROM refunded_intents WHERE payment_intent=?", (payment_intent,)).fetchone()
                prior = db.execute("SELECT refunded FROM orders WHERE session_id=?", (sess,)).fetchone()
                was_refunded = bool(refunded or (prior and prior["refunded"]))
                db.execute("""INSERT OR IGNORE INTO orders(session_id,user_id,slug,payment_intent,refunded,created_at)
                              VALUES(?,?,?,?,?,?)""", (sess, uid, slug, payment_intent, int(was_refunded), now()))
                # A replayed or out-of-order paid event cannot restore a refunded license.
                if not was_refunded:
                    db.execute("""INSERT INTO entitlements(user_id,slug,kind,started_at,expires_at,revoked_at)
                                  VALUES(?,?,'paid',?,NULL,NULL) ON CONFLICT(user_id,slug) DO UPDATE SET
                                  kind='paid',expires_at=NULL,revoked_at=NULL""", (uid, slug, now()))
        elif event_type in ("charge.refunded", "charge.dispute.created"):
            intent = obj.get("payment_intent")
            if isinstance(intent, str) and intent:
                db.execute("INSERT OR IGNORE INTO refunded_intents VALUES(?,?)", (intent, now()))
                orders = db.execute("SELECT * FROM orders WHERE payment_intent=?", (intent,)).fetchall()
                for o in orders:
                    db.execute("UPDATE orders SET refunded=1 WHERE session_id=?", (o["session_id"],))
                    db.execute("UPDATE entitlements SET revoked_at=? WHERE user_id=? AND slug=? AND kind='paid'",
                               (now(), o["user_id"], o["slug"]))
        db.execute("INSERT INTO stripe_events VALUES(?,?,?)", (event_id, event_type, now()))
        db.commit()
    return {"received": True}
