"""Owner-only publishing operations. Never expose this CLI via HTTP."""
import argparse
import hashlib
import json
import os
import secrets
import shutil
import sys
import time
import zipfile
from pathlib import Path

from .database import connect, data_dir, initialize
from .security import hash_secret, public_key_base64


def validate_vst3_zip(path: Path) -> None:
    if not zipfile.is_zipfile(path):
        raise ValueError("Release must be a ZIP file")
    with zipfile.ZipFile(path) as z:
        entries = z.infolist()
        if len(entries) > 5000:
            raise ValueError("Too many archive entries")
        if sum(i.file_size for i in entries) > 2 * 1024 ** 3:
            raise ValueError("Release uncompressed size exceeds 2 GiB")
        roots = set()
        wrapper_dirs = []
        for i in entries:
            name = i.filename.replace("\\", "/")
            segments = name.rstrip("/").split("/")
            if name.startswith("/") or any(s in ("", ".", "..") for s in segments) or ":" in name:
                raise ValueError(f"Unsafe archive path: {name!r}")
            if (i.external_attr >> 16) & 0o170000 == 0o120000:
                raise ValueError("Symlink entry not allowed")
            idx = next((j for j, part in enumerate(segments) if part.lower().endswith(".vst3")), -1)
            if idx < 0:
                if i.is_dir():
                    wrapper_dirs.append(name.rstrip("/"))
                    continue
                raise ValueError("Only .vst3 bundles or files can be published")
            if not i.is_dir():
                roots.add("/".join(segments[:idx + 1]))
        if len(roots) != 1:
            raise ValueError("Exactly one VST3 bundle/file is required")
        root = next(iter(roots))
        if any(not root.startswith(folder + "/") for folder in wrapper_dirs):
            raise ValueError("Unrelated directory outside VST3 bundle")


def main():
    parser = argparse.ArgumentParser(description="Skelly Hub owner publishing utilities")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("init")
    sub.add_parser("public-key")
    product = sub.add_parser("product-set", help="Set free or paid license tier and trial options")
    product.add_argument("slug")
    product.add_argument("--tier", choices=("free", "paid", "unconfigured"), required=True)
    product.add_argument("--trial-days", type=int, default=0)
    product.add_argument("--stripe-price-id", default=None)
    product.add_argument("--display-price", default=None, help="Shown price; must match your configured Stripe Price")
    release = sub.add_parser("release-add", help="Publish an OWNED verified VST3 ZIP; source stays private")
    release.add_argument("slug")
    release.add_argument("version")
    release.add_argument("zip_path", type=Path)
    hub = sub.add_parser("hub-publish", help="Publish SkellyHub.exe or SkellyHubSetup.exe for public website downloads")
    hub.add_argument("version")
    hub.add_argument("exe_path", type=Path)
    hub.add_argument("--setup", action="store_true", help="EXE is an Inno Setup installer, not portable")
    mint = sub.add_parser("key-mint", help="Create one-time paid license keys")
    mint.add_argument("slug")
    mint.add_argument("--count", type=int, default=1)
    args = parser.parse_args()
    initialize()
    if args.command == "init":
        print("Initialized:", data_dir()); print("Public key:", public_key_base64())
        return
    if args.command == "public-key":
        print(public_key_base64())
        return
    if args.command == "hub-publish":
        if not args.exe_path.is_file() or args.exe_path.suffix.lower() != '.exe':
            parser.error("Expected an existing Windows .exe")
        if args.exe_path.stat().st_size > 250 * 1024 ** 2:
            parser.error("Hub executable larger than 250 MiB")
        with args.exe_path.open('rb') as f:
            if f.read(2) != b'MZ':
                parser.error("Not a Windows executable")
        content_hash = hashlib.sha256(args.exe_path.read_bytes()).hexdigest()
        folder = data_dir() / "public"
        folder.mkdir(exist_ok=True)
        kind = "SkellyHubSetup" if args.setup else "SkellyHub"
        file_name = f"{kind}-{content_hash[:16]}.exe"
        shutil.copyfile(args.exe_path, folder / file_name)
        metadata = {"file_name": file_name,"sha256": content_hash,"size_bytes": args.exe_path.stat().st_size,
                    "version": args.version,"is_setup": args.setup, "published_at": int(time.time())}
        tmp = folder / "hub-current.json.tmp"
        tmp.write_text(json.dumps(metadata,indent=2),encoding='utf-8')
        os.replace(tmp,folder / "hub-current.json")
        print("Published public hub installer:",kind,args.version,"sha256",content_hash)
        return
    with connect() as db:
        if args.command == "product-set":
            if not 0 <= args.trial_days <= 365:
                parser.error("trial-days must be 0..365")
            if args.tier != "paid" and args.trial_days:
                parser.error("Only paid products can have trials")
            if args.tier != "paid" and args.stripe_price_id:
                parser.error("Stripe price only applies to paid products")
            if not db.execute("SELECT 1 FROM products WHERE slug=?", (args.slug,)).fetchone():
                parser.error("Unknown slug; see /v1/catalog")
            db.execute("UPDATE products SET tier=?, trial_days=?, stripe_price_id=?, display_price=? WHERE slug=?",
                       (args.tier, args.trial_days, args.stripe_price_id, args.display_price, args.slug))
            print("Updated", args.slug, "tier=", args.tier, "trial days=", args.trial_days)
        elif args.command == "release-add":
            if not args.zip_path.is_file():
                parser.error("ZIP file not found")
            if not args.version or len(args.version) > 32 or not all(c.isalnum() or c in '.-_' for c in args.version):
                parser.error("Bad version identifier")
            row = db.execute("SELECT * FROM products WHERE slug=?", (args.slug,)).fetchone()
            if not row:
                parser.error("Unknown product slug")
            if row["kind"] != "plugin":
                parser.error("Only VST3 plugin ZIPs are supported by this first installer")
            validate_vst3_zip(args.zip_path)
            sha = hashlib.sha256()
            with args.zip_path.open('rb') as f:
                for chunk in iter(lambda: f.read(1024 * 1024), b''):
                    sha.update(chunk)
            suffix = sha.hexdigest()[:16]
            dest = data_dir() / 'releases' / f"{args.slug}-{args.version}-{suffix}.zip"
            dest.parent.mkdir(parents=True, exist_ok=True)
            if db.execute("SELECT 1 FROM releases WHERE slug=? AND version=?", (args.slug, args.version)).fetchone():
                parser.error("Version already published; use a new version to avoid silent mutation")
            shutil.copyfile(args.zip_path, dest)
            db.execute("INSERT INTO releases(slug,version,file_name,sha256,size_bytes,published_at) VALUES(?,?,?,?,?,?)",
                       (args.slug, args.version, dest.name, sha.hexdigest(), dest.stat().st_size, int(time.time())))
            print("Published", args.slug, args.version, "sha256", sha.hexdigest())
        elif args.command == "key-mint":
            row = db.execute("SELECT tier FROM products WHERE slug=?", (args.slug,)).fetchone()
            if not row or row['tier'] != 'paid':
                parser.error("Product must have paid tier")
            if args.count < 1 or args.count > 100:
                parser.error("count must be between 1 and 100")
            for _ in range(args.count):
                token = secrets.token_hex(20).upper()
                code = "SKELL-" + "-".join(token[i:i+8] for i in range(0, len(token), 8))
                db.execute("INSERT INTO redeem_codes VALUES(?,?,NULL,NULL,?)",
                           (hash_secret(code), args.slug, int(time.time())))
                print(code)
            print("STORE THESE KEYS SAFELY; they are NOT recoverable from the database.", file=sys.stderr)


if __name__ == '__main__':
    main()
