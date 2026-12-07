"""Sign the three native update archives before publishing a Clipory release."""

import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile


TARGETS = {
    "macOS-arm64": "darwin-arm64",
    "macOS-x86_64": "darwin-amd64",
    "Windows-x64": "windows-amd64",
}


def sign_updates(tag, dist):
    if not re.fullmatch(r"v?(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}", tag):
        raise ValueError(f"Invalid release tag: {tag}")
    version = tag.removeprefix("v")
    key = os.environ.pop("CLIPORY_UPDATE_SIGNING_KEY").encode()
    public_key = Path(__file__).resolve().parents[1] / "packaging/update-public.key"
    raw_public = base64.b64decode(public_key.read_text().strip(), validate=True)
    # SubjectPublicKeyInfo prefix for an Ed25519 public key (RFC 8410).
    expected = bytes.fromhex("302a300506032b6570032100") + raw_public
    actual = subprocess.run(
        ["openssl", "pkey", "-pubout", "-outform", "DER"],
        input=key, capture_output=True, check=True,
    ).stdout
    if actual != expected:
        raise ValueError("Release signing key does not match the public key in Clipory")
    for package, target in TARGETS.items():
        archive = dist / f"Clipory-{version}-{package}.tar.gz"
        with archive.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").digest()
        with tempfile.NamedTemporaryFile() as message:
            message.write(digest)
            message.flush()
            signature = subprocess.run(
                ["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", "/dev/stdin",
                 "-in", message.name],
                input=key, capture_output=True, check=True,
            ).stdout
        manifest = {
            "version": version,
            "url": f"https://github.com/D-xuanmo/Clipory/releases/download/{tag}/{archive.name}",
            "size": archive.stat().st_size,
            "signature": base64.b64encode(signature).decode(),
        }
        (dist / f"update-{target}.json").write_text(json.dumps(manifest, indent=2) + "\n")


if __name__ == "__main__":
    sign_updates(sys.argv[1], Path(sys.argv[2]))
