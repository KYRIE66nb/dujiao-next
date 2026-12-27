import argparse
import datetime
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description="Sign a custom build and stage it without installing it.")
    parser.add_argument("directory", type=Path)
    parser.add_argument("--key", required=True, type=Path)
    destination = parser.add_mutually_exclusive_group(required=True)
    destination.add_argument("--host")
    destination.add_argument("--assets", action="store_true", help="prepare signed files for GitHub Releases")
    parser.add_argument("--ssh-config", type=Path)
    parser.add_argument("--notes", required=True)
    args = parser.parse_args()
    folder = args.directory.resolve()
    version = (folder / "version").read_text().strip()
    image = (folder / "image.id").read_text().strip()
    archive = folder / "image.tar.gz"
    if not re.fullmatch(r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\+custom\.[1-9]\d*", version, re.ASCII):
        parser.error("expected vX.Y.Z+custom.N")
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", image) or not args.notes.strip() or len(args.notes.encode()) > 4096:
        parser.error("invalid image ID or release notes")
    manifest = dict(version=version, image_id=image, notes=args.notes.strip(),
                    published_at=datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
                    size=archive.stat().st_size, sha256=digest(archive), binary=digest(folder / "dujiao-next"))
    payload = json.dumps(manifest, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    signature = subprocess.check_output(["ssh-keygen", "-Y", "sign", "-f", args.key,
                                         "-n", "dujiao-custom-release"], input=payload)
    if args.assets:
        (folder / "release.json").write_bytes(payload)
        (folder / "release.sig").write_bytes(signature)
        return
    command = ["ssh", "-o", "StrictHostKeyChecking=yes", "-o", "BatchMode=yes"]
    if args.ssh_config:
        command += ["-F", args.ssh_config]
    command += ["--", args.host, "/usr/bin/python3 -I /usr/local/lib/dujiao-channel/channel.py publish"]
    with subprocess.Popen(command, stdin=subprocess.PIPE) as connection:
        connection.stdin.write(payload + b"\n")
        connection.stdin.write(str(len(signature)).encode() + b"\n" + signature)
        with archive.open("rb") as stream:
            shutil.copyfileobj(stream, connection.stdin, length=1024 * 1024)
        connection.stdin.close()
        if connection.wait():
            raise SystemExit("Publication failed. Check the host log and current channel before retrying.")


if __name__ == "__main__":
    main()
