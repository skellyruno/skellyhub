import hashlib
import hmac
import io
import json
import time
import zipfile

import pytest
from fastapi.testclient import TestClient

from server.database import connect, data_dir
from server.main import app, _attempts
from server.security import public_key_base64, verify_stripe_signature
from server.cli import validate_vst3_zip


@pytest.fixture
def client(tmp_path, monkeypatch):
    monkeypatch.setenv("SKELLY_DATA_DIR", str(tmp_path))
    monkeypatch.delenv("SKELLY_LICENSE_SIGNING_SEED", raising=False)
    monkeypatch.setenv("STRIPE_WEBHOOK_SECRET", "whsec_testsecret")
    _attempts.clear()
    with TestClient(app) as c:
        yield c


def account(c, email):
    response = c.post("/v1/auth/register", json={"email": email, "password": "VeryStrongPassword123!"})
    assert response.status_code == 200, response.text
    response = c.post("/v1/auth/login", json={"email": email, "password": "VeryStrongPassword123!"})
    assert response.status_code == 200, response.text
    return {"Authorization": "Bearer " + response.json()["token"]}


def publish(slug):
    stream = io.BytesIO()
    with zipfile.ZipFile(stream, "w") as z:
        z.writestr("SkellyTest.vst3/Contents/x86_64-win/Test.vst3", b"test plugin bytes")
    content = stream.getvalue()
    digest = hashlib.sha256(content).hexdigest()
    folder = data_dir() / "releases"
    folder.mkdir(exist_ok=True)
    file_name = slug + "-0.1.0-demo.zip"
    (folder / file_name).write_bytes(content)
    with connect() as db:
        db.execute("INSERT INTO releases (slug,version,file_name,sha256,size_bytes,published_at) VALUES(?,?,?,?,?,?)",
                   (slug, "0.1.0", file_name, digest, len(content), int(time.time())))
    return content


def set_tier(slug, tier, trial_days=0, stripe_price_id=None):
    with connect() as db:
        db.execute("UPDATE products SET tier=?,trial_days=?,stripe_price_id=? WHERE slug=?",
                   (tier, trial_days, stripe_price_id, slug))


def signed_stripe(payload, secret="whsec_testsecret"):
    raw = json.dumps(payload, separators=(",", ":")).encode()
    stamp = int(time.time())
    signed = hmac.new(secret.encode(), str(stamp).encode() + b"." + raw, hashlib.sha256).hexdigest()
    return raw, {"Stripe-Signature": f"t={stamp},v1={signed}", "Content-Type": "application/json"}


def test_catalog_unpublished_and_public_key(client):
    result = client.get("/v1/catalog").json()
    assert len(result["products"]) >= 20
    p = next(p for p in result["products"] if p["slug"] == "skellytune-mini")
    assert p["tier"] == "unconfigured"
    assert p["release"] is None
    assert len(public_key_base64()) > 30
    assert client.get("/v1/downloads/skellytune-mini").status_code == 404


def test_free_download(client):
    set_tier("skelly-eq", "free")
    content = publish("skelly-eq")
    response = client.get("/v1/downloads/skelly-eq")
    assert response.status_code == 200
    assert response.content == content
    assert response.headers["Cache-Control"] == "private, no-store"


def test_paid_trial_activation_expiry_and_device_limit(client):
    set_tier("skelly-deesser", "paid", 14)
    publish("skelly-deesser")
    h = account(client, "customer@example.com")
    assert client.get("/v1/downloads/skelly-deesser").status_code == 403
    started = client.post("/v1/trials/start", headers=h, json={"slug":"skelly-deesser"})
    assert started.status_code == 200
    assert started.json()["expires_at"] > int(time.time())
    assert client.post("/v1/trials/start", headers=h, json={"slug":"skelly-deesser"}).status_code == 409
    assert client.get("/v1/downloads/skelly-deesser", headers=h).status_code == 200
    licenses = []
    for i in ("a", "b"):
        r = client.post("/v1/licenses/activate", headers=h, json={"slug":"skelly-deesser", "device_id":i*32})
        assert r.status_code == 200, r.text
        licenses.append(r.json()["license"])
    assert "." in licenses[0]
    freed = client.post("/v1/licenses/deactivate", headers=h, json={"slug":"skelly-deesser", "device_id":"b"*32})
    assert freed.status_code == 200 and freed.json()["released"] is True
    moved = client.post("/v1/licenses/activate", headers=h, json={"slug":"skelly-deesser", "device_id":"c"*32})
    assert moved.status_code == 200
    too_many = client.post("/v1/licenses/activate", headers=h, json={"slug":"skelly-deesser","device_id":"d"*32})
    assert too_many.status_code == 403
    with connect() as db:
        db.execute("UPDATE entitlements SET expires_at=? WHERE slug='skelly-deesser'", (int(time.time())-10,))
    assert client.get("/v1/downloads/skelly-deesser", headers=h).status_code == 403
    assert client.post("/v1/licenses/activate", headers=h, json={"slug":"skelly-deesser", "device_id":"a"*32}).status_code == 403
    assert client.post("/v1/trials/start", headers=h, json={"slug":"skelly-deesser"}).status_code == 409


def test_key_redeem_only_once(client):
    set_tier("skelly-master", "paid")
    publish("skelly-master")
    h1 = account(client, "first@example.com")
    h2 = account(client, "second@example.com")
    code = "SKELL-" + "ABCD1234-"*4 + "EFGH5678"
    from server.security import hash_secret
    with connect() as db:
        db.execute("INSERT INTO redeem_codes(code_hash,slug,created_at) VALUES(?,?,?)",(hash_secret(code),"skelly-master",int(time.time())))
    assert client.post("/v1/keys/redeem", json={"code": code}, headers=h1).status_code == 200
    assert client.post("/v1/keys/redeem", json={"code": code}, headers=h2).status_code == 400
    assert client.get("/v1/downloads/skelly-master", headers=h1).status_code == 200
    assert client.get("/v1/downloads/skelly-master", headers=h2).status_code == 403


def test_stripe_webhook_tamper_duplicate_and_refund(client):
    set_tier("skelly-deesser", "paid",14,"price_unit_test")
    publish("skelly-deesser")
    h=account(client,"buyer@example.com")
    with connect() as db:
        uid=db.execute("SELECT id FROM users WHERE email='buyer@example.com'").fetchone()[0]
    sess={"id":"cs_test_1","mode":"payment","payment_status":"paid","client_reference_id":str(uid),"payment_intent":"pi_1","metadata":{"slug":"skelly-deesser","price_id":"price_unit_test"}}
    event={"id":"evt_1","type":"checkout.session.completed","data":{"object":sess}}
    raw,headers=signed_stripe(event)
    assert client.post("/v1/stripe/webhook", content=raw,headers={"Stripe-Signature":"t=1,v1=bad"}).status_code == 400
    assert client.post("/v1/stripe/webhook", content=raw,headers=headers).status_code == 200
    assert client.post("/v1/stripe/webhook", content=raw,headers=headers).json()=={"duplicate":True}
    assert client.get("/v1/downloads/skelly-deesser",headers=h).status_code == 200
    refund={"id":"evt_2","type":"charge.refunded","data":{"object":{"payment_intent":"pi_1"}}}
    raw,headers=signed_stripe(refund)
    assert client.post("/v1/stripe/webhook",content=raw,headers=headers).status_code == 200
    assert client.get("/v1/downloads/skelly-deesser",headers=h).status_code == 403


def test_price_mismatch_never_grants(client):
    set_tier("skelly-master", "paid", 0, "price_legit")
    publish("skelly-master")
    h = account(client, "buyer2@example.com")
    with connect() as db:
        uid=db.execute("SELECT id FROM users WHERE email='buyer2@example.com'").fetchone()[0]
    event={"id":"evt_bad","type":"checkout.session.completed","data":{"object":{"id":"cs_1","mode":"payment","payment_status":"paid","client_reference_id":str(uid),"metadata":{"slug":"skelly-master","price_id":"price_wrong"}}}}
    raw,headers=signed_stripe(event)
    assert client.post("/v1/stripe/webhook",content=raw,headers=headers).status_code == 400
    assert client.get("/v1/downloads/skelly-master",headers=h).status_code == 403


def test_traversal_rejected_in_publish(tmp_path):
    z=tmp_path/"evil.zip"
    with zipfile.ZipFile(z,"w") as f:f.writestr("../evil.vst3", "oops")
    with pytest.raises(ValueError):validate_vst3_zip(z)


def test_bad_stripe_time_rejected():
    assert not verify_stripe_signature(b"{}", "t=1,v1=abc", "secret", now=int(time.time()))


def test_late_paid_event_cannot_resurrect_refund(client):
    set_tier("skelly-master", "paid", 0, "price_test")
    publish("skelly-master")
    h=account(client,"refund-race@example.com")
    with connect() as db:
        uid=db.execute("SELECT id FROM users WHERE email='refund-race@example.com'").fetchone()[0]
    refund={"id":"evt_race1","type":"charge.refunded","data":{"object":{"payment_intent":"pi_race"}}}
    raw,headers=signed_stripe(refund)
    assert client.post("/v1/stripe/webhook",content=raw,headers=headers).status_code == 200
    purchase={"id":"evt_race2","type":"checkout.session.completed","data":{"object":{"id":"cs_race","mode":"payment","payment_status":"paid","client_reference_id":str(uid),"payment_intent":"pi_race","metadata":{"slug":"skelly-master","price_id":"price_test"}}}}
    raw,headers=signed_stripe(purchase)
    assert client.post("/v1/stripe/webhook",content=raw,headers=headers).status_code == 200
    assert client.get("/v1/downloads/skelly-master",headers=h).status_code == 403
    # Even a second, differently identified webhook for the same session cannot regrant.
    purchase["id"]="evt_race3"
    raw,headers=signed_stripe(purchase)
    assert client.post("/v1/stripe/webhook",content=raw,headers=headers).status_code == 200
    assert client.get("/v1/downloads/skelly-master",headers=h).status_code == 403


def test_public_storefront_and_hub_publish(client, tmp_path, monkeypatch):
    response=client.get("/")
    assert response.status_code == 200
    assert "SKELLY" in response.text and "HUB" in response.text
    assert client.get("/v1/hub-release").status_code == 404
    assert client.get("/download-hub").status_code == 404
    # The publishing CLI copies an EXE to the *public* store, separate from private plugins.
    from server.cli import main
    exe=tmp_path / 'SkellyHub.exe'
    exe.write_bytes(b'MZ' + b'fake test executable' * 10)
    monkeypatch.setattr('sys.argv', ['skelly-hub-admin','hub-publish','0.1.0',str(exe)])
    main()
    result=client.get('/v1/hub-release').json()
    assert result['version']=='0.1.0'
    assert result['sha256']==hashlib.sha256(exe.read_bytes()).hexdigest()
    assert client.get('/download-hub').content==exe.read_bytes()


def test_license_signature_is_real_ed25519(client):
    from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
    import base64
    set_tier('skelly-eq','free')
    h=account(client,'signed@example.com')
    license_data=client.post('/v1/licenses/activate',headers=h,json={'slug':'skelly-eq','device_id':'a'*32}).json()
    payload,sig=license_data['license'].split('.')
    decode=lambda s:base64.urlsafe_b64decode(s+'='*(-len(s)%4))
    key=Ed25519PublicKey.from_public_bytes(base64.b64decode(client.get('/v1/public-key').json()['key_base64']))
    key.verify(decode(sig),decode(payload))
    tampered=bytearray(decode(payload));tampered[3]^=1
    import pytest
    with pytest.raises(Exception):key.verify(decode(sig),bytes(tampered))
