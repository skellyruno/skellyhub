"""SQLite store. Use a persistent volume; SQLite is intended for a small single VPS."""
import os
import sqlite3
from pathlib import Path
from .catalog import PROJECTS


def data_dir() -> Path:
    return Path(os.environ.get("SKELLY_DATA_DIR", "./instance")).resolve()


def connect() -> sqlite3.Connection:
    root = data_dir()
    root.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(root / "hub.sqlite", timeout=20, isolation_level=None, check_same_thread=False)
    db.row_factory = sqlite3.Row
    db.execute("PRAGMA foreign_keys = ON")
    db.execute("PRAGMA busy_timeout = 20000")
    db.execute("PRAGMA journal_mode = WAL")
    return db


SCHEMA = """
CREATE TABLE IF NOT EXISTS products (
 slug TEXT PRIMARY KEY, name TEXT NOT NULL, kind TEXT NOT NULL,
 repo TEXT, tier TEXT NOT NULL DEFAULT 'unconfigured'
 CHECK (tier IN ('free','paid','unconfigured')),
 trial_days INTEGER NOT NULL DEFAULT 0 CHECK (trial_days BETWEEN 0 AND 365),
 display_price TEXT,
 stripe_price_id TEXT, description TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS releases (
 id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL REFERENCES products(slug),
 version TEXT NOT NULL, file_name TEXT NOT NULL, sha256 TEXT NOT NULL,
 size_bytes INTEGER NOT NULL, published_at INTEGER NOT NULL,
 UNIQUE(slug, version)
);
CREATE TABLE IF NOT EXISTS users (
 id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE,
 password_salt TEXT NOT NULL, password_hash TEXT NOT NULL, created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id),
 expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS entitlements (
 id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users(id),
 slug TEXT NOT NULL REFERENCES products(slug), kind TEXT NOT NULL CHECK (kind IN ('trial','paid')),
 started_at INTEGER NOT NULL, expires_at INTEGER, revoked_at INTEGER,
 UNIQUE(user_id, slug)
);
CREATE TABLE IF NOT EXISTS activations (
 entitlement_id INTEGER NOT NULL REFERENCES entitlements(id),
 device_id TEXT NOT NULL, created_at INTEGER NOT NULL, last_seen INTEGER NOT NULL,
 PRIMARY KEY (entitlement_id,device_id)
);
CREATE TABLE IF NOT EXISTS redeem_codes (
 code_hash TEXT PRIMARY KEY, slug TEXT NOT NULL REFERENCES products(slug),
 redeemed_user_id INTEGER REFERENCES users(id), redeemed_at INTEGER,
 created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS orders (
 session_id TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id),
 slug TEXT NOT NULL REFERENCES products(slug), payment_intent TEXT,
 refunded INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS refunded_intents (payment_intent TEXT PRIMARY KEY, refunded_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS stripe_events (event_id TEXT PRIMARY KEY, event_type TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS idx_ent_user ON entitlements(user_id);
CREATE INDEX IF NOT EXISTS idx_rel_slug ON releases(slug, id);
"""


def initialize() -> None:
    with connect() as db:
        db.executescript(SCHEMA)
        # Small migration for existing installation databases.
        fields = {r["name"] for r in db.execute("PRAGMA table_info(products)")}
        if "display_price" not in fields:
            db.execute("ALTER TABLE products ADD COLUMN display_price TEXT")
        for slug, name, kind, repo in PROJECTS:
            url = f"https://github.com/skellyruno/{repo}" if repo else None
            db.execute(
                "INSERT OR IGNORE INTO products(slug,name,kind,repo) VALUES(?,?,?,?)",
                (slug, name, kind, url),
            )
