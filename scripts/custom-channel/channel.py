import datetime
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import time


ROOT = Path("/var/lib/dujiao-channel")
PUBLIC = ROOT / "public"
TRUST = Path("/etc/dujiao-channel/allowed_signers")
INSTALL = Path("/usr/local/lib/dujiao-channel/install.py")
CURRENT = "dujiaonext-api"
os.umask(0o077)


def require(condition, message):
    if not condition:
        raise ValueError(message)


def version_key(version):
    require(isinstance(version, str) and len(version) <= 80, "invalid version")
    match = re.fullmatch(r"v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)\+custom\.([1-9]\d*)", version, re.ASCII)
    require(match, "not a custom release")
    return tuple(map(int, match.groups()))


def tag(version):
    version_key(version)
    return "localhost/dujiao-next:" + version[1:].replace("+", "-")


def atomic(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())
    os.replace(stream.name, path)


def locked():
    lock = (ROOT / "install.lock").open("a")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        lock.close()
        raise
    return lock


def state(status, target="", stage="idle", percent=0, error=""):
    record = dict(status=status, stage=stage, percent=percent, target_version=target,
                  restart_required=False, error=error)
    atomic(PUBLIC / "status.json", json.dumps(record).encode())
    return record


def verify(directory):
    raw = (directory / "release.json").read_bytes()
    subprocess.run(["ssh-keygen", "-Y", "verify", "-f", TRUST, "-I", "publisher",
                    "-n", "dujiao-custom-release", "-s", directory / "release.sig"],
                   input=raw, capture_output=True, check=True, timeout=10)
    release = json.loads(raw)
    version_key(release["version"])
    require(re.fullmatch("sha256:[0-9a-f]{64}", release["image_id"]), "invalid image ID")
    require(re.fullmatch("[0-9a-f]{64}", release["binary"]), "invalid binary hash")
    require(re.fullmatch("[0-9a-f]{64}", release["sha256"]), "invalid archive hash")
    require(0 < release["size"] <= 256 * 1024**2, "invalid archive size")
    require(isinstance(release["notes"], str) and len(release["notes"].encode()) <= 4096, "invalid notes")
    require(datetime.datetime.fromisoformat(release["published_at"]).tzinfo, "invalid release time")
    return release


def running_version():
    data = subprocess.check_output(["docker", "inspect", "-f",
        '{{.State.Health.Status}} {{.Config.Image}} {{index .Config.Labels "org.opencontainers.image.version"}}',
        CURRENT], timeout=5).decode().strip().split()
    require(len(data)==3 and data[0]=="healthy" and data[1]==tag(data[2]), "unexpected running build")
    return data[2]


def verify_image(release):
    image = tag(release["version"])
    info = subprocess.check_output(["docker", "image", "inspect", "-f",
        '{{.Id}} {{.Architecture}} {{index .Config.Labels "org.opencontainers.image.version"}}', image], timeout=10)
    require(info.decode().strip().split()==[release["image_id"], "amd64", release["version"]], "image mismatch")
    executable = subprocess.check_output(["docker","run","--pull","never","--rm","--network","none",
        "--entrypoint","sha256sum",release["image_id"],"/app/dujiao-next"],timeout=30)
    require(executable.decode().split()[0]==release["binary"], "binary mismatch")


def publish(source):
    raw = source.readline(16385)
    require(raw.endswith(b"\n") and len(raw)<=16384, "bad manifest")
    size = int(source.readline(8))
    require(0 < size < 4096, "bad signature length")
    with locked(), tempfile.TemporaryDirectory(dir=ROOT) as tmp:
        directory = Path(tmp)
        (directory/"release.json").write_bytes(raw[:-1])
        (directory/"release.sig").write_bytes(source.read(size))
        release = verify(directory)
        target = release["version"]
        require(version_key(target)>version_key(running_version()), "not newer than installed version")
        if (PUBLIC/"latest.json").exists():
            previous = json.loads((PUBLIC/"latest.json").read_bytes())
            require(version_key(target)>version_key(previous["version"]), "cannot supersede a published version")
        require(shutil.disk_usage(ROOT).free > 1300*1024**2 + release["size"]*3, "insufficient disk space")
        archive = directory/"image.tar.gz"
        digest = hashlib.sha256()
        remaining = release["size"]
        with archive.open("xb") as stream:
            while remaining:
                block = source.read(min(1024*1024,remaining))
                require(block, "truncated archive")
                remaining -= len(block)
                digest.update(block)
                stream.write(block)
        require(not source.read(1) and digest.hexdigest()==release["sha256"], "archive mismatch")
        subprocess.run(["docker","image","load","-i",archive],check=True,timeout=150)
        verify_image(release)
        signed = ROOT/"releases"/target
        signed.mkdir(exist_ok=True)
        for filename in ("release.json","release.sig"):
            atomic(signed/filename,(directory/filename).read_bytes())
        state("idle")
        atomic(PUBLIC/"latest.json",raw[:-1])
        print("Verified and staged",target)


def install(request, reply, bootstrap=False):
    try:
        lock = locked()
    except BlockingIOError:
        reply({"error":"busy"})
        return
    with lock:
        require(set(request)=={"current","target"},"unexpected request")
        current,target = request["current"],request["target"]
        require(version_key(target)>version_key(current),"not an upgrade")
        require(running_version()==current,"stale running version")
        if not bootstrap:
            require(current!="v1.6.2+custom.1","first installation must run on the host")
        release = verify(ROOT/"releases"/target)
        require(release["version"]==target and release==json.loads((PUBLIC/"latest.json").read_bytes()),"stale release")
        run_id = str(time.time_ns())
        job = Path("/var/backups/dujiao-channel")/("bootstrap2" if bootstrap else run_id)
        job.mkdir(mode=0o700)
        try:
            reply(state("running",target,"verifying",5))
            verify_image(release)
            result = subprocess.run(["/usr/bin/python3","-I",INSTALL,current,target,release["image_id"],run_id],
                                    cwd=job,pass_fds=(lock.fileno(),))
            if result.returncode!=0 or running_version()!=target:
                state("failed",target,error="busy_store" if (job/"busy").exists() else "failed")
                raise RuntimeError("installation stopped; see "+str(job))
            state("succeeded",target,"done",100)
        except Exception:
            if not (job/"busy").exists():
                state("failed",target,error="failed")
            raise


def accept():
    with socket.socket(fileno=0) as client:
        client.settimeout(4)
        line = client.makefile("rb").readline(513)
        require(len(line)<=512 and line.endswith(b"\n"),"invalid request")
        request = json.loads(line)
        def reply(record):
            client.sendall(json.dumps(record).encode()+b"\n")
            client.shutdown(socket.SHUT_WR)
        install(request,reply)


if __name__=="__main__":
    if sys.argv[1:]==["publish"]:
        publish(sys.stdin.buffer)
    elif sys.argv[1:]==["accept"]:
        accept()
    elif sys.argv[1:]==["bootstrap"]:
        install({"current":"v1.6.2+custom.1","target":"v1.6.2+custom.2"},print,True)
    else:
        raise SystemExit("expected publish, accept or bootstrap")
