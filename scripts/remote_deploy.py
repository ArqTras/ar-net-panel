#!/usr/bin/env python3
"""Deploy ar-net-panel to LAN host via SSH password auth.

Env: ARNET_SSH_HOST, ARNET_SSH_USER, ARNET_SSH_PASS
"""
from __future__ import annotations

import os
import sys
import tarfile
import tempfile
import time
from pathlib import Path

import paramiko

HOST = os.environ.get("ARNET_SSH_HOST", "192.168.2.9")
USER = os.environ.get("ARNET_SSH_USER", "arek")
PASSWORD = os.environ.get("ARNET_SSH_PASS", "")
ROOT = Path(__file__).resolve().parents[1]
REMOTE_SRC = f"/home/{USER}/ar-net-panel"

SKIP_PREFIXES = (
    ".git/",
    "node_modules/",
    "agent-windows/dist/",
    "agent-windows/installer/bin/",
    "agent-windows/installer/obj/",
    "scripts/i18n-en-cache.json",
    "scripts/i18n-chunk-",
    "scripts/i18n-need-",
    "scripts/i18n-gap-",
    "scripts/i18n-hard-pl.json",
    "scripts/i18n-still-pl.json",
    "scripts/i18n-remaining",
    "scripts/i18n-template-en.json",
)


def should_skip(rel: str) -> bool:
    rel = rel.replace("\\", "/")
    if any(rel == p.rstrip("/") or rel.startswith(p) for p in SKIP_PREFIXES):
        return True
    if rel.endswith((".zip", ".msi", ".zip.sig")):
        return True
    return False


def connect() -> paramiko.SSHClient:
    if not PASSWORD:
        raise SystemExit("Set ARNET_SSH_PASS")
    c = paramiko.SSHClient()
    c.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    c.connect(HOST, username=USER, password=PASSWORD, timeout=25, allow_agent=False, look_for_keys=False)
    return c


def run(c: paramiko.SSHClient, cmd: str, timeout: int = 120) -> tuple[int, str]:
    print("+", cmd[:200])
    stdin, stdout, stderr = c.exec_command(cmd, timeout=timeout, get_pty=True)
    out = stdout.read().decode("utf-8", "replace")
    code = stdout.channel.recv_exit_status()
    if out.strip():
        print(out.rstrip()[-12000:])
    return code, out


def make_tarball() -> Path:
    tmp = Path(tempfile.mkdtemp(prefix="arnet-deploy-"))
    tar_path = tmp / "ar-net-panel.tgz"
    print("packing", ROOT)
    n = 0
    with tarfile.open(tar_path, "w:gz") as tar:
        for dirpath, dirnames, filenames in os.walk(ROOT):
            rel_dir = os.path.relpath(dirpath, ROOT).replace("\\", "/")
            if rel_dir == ".":
                rel_dir = ""
            keep = []
            for d in dirnames:
                rel = f"{rel_dir}/{d}".lstrip("/") if rel_dir else d
                if should_skip(rel + "/"):
                    continue
                keep.append(d)
            dirnames[:] = keep
            for fn in filenames:
                rel = f"{rel_dir}/{fn}".lstrip("/") if rel_dir else fn
                if should_skip(rel):
                    continue
                tar.add(Path(dirpath) / fn, arcname=f"ar-net-panel/{rel}")
                n += 1
    print("files", n, "size_mb", round(tar_path.stat().st_size / 1e6, 1))
    return tar_path


def sftp_put(c: paramiko.SSHClient, local: Path, remote: str) -> None:
    print("upload", remote)
    sftp = c.open_sftp()
    try:
        sftp.put(str(local), remote)
    finally:
        sftp.close()


def main() -> int:
    c = connect()
    try:
        run(c, "hostname; cat /home/arek/ar-net-panel/VERSION 2>/dev/null || true")
        tar_path = make_tarball()
        remote_tar = f"/tmp/ar-net-panel-{int(time.time())}.tgz"
        sftp_put(c, tar_path, remote_tar)
        code, _ = run(
            c,
            f"rm -rf {REMOTE_SRC} && mkdir -p /home/{USER} && tar -xzf {remote_tar} -C /home/{USER} && rm -f {remote_tar} && cat {REMOTE_SRC}/VERSION",
            timeout=180,
        )
        if code != 0:
            return code

        # Write install helper on remote to avoid shell quoting issues with sudo password.
        helper = f"""#!/bin/bash
set -euo pipefail
cd {REMOTE_SRC}
bash ./install-local.sh --domain panel.kolbaskowo.local --domain-alias {HOST} --skip-checksums
echo INSTALL_OK
cat /opt/arnet/VERSION
docker ps --format '{{{{.Names}}}} {{{{.Status}}}}' | head -20
docker logs --tail 40 arnet-worker-1 2>&1 | tail -25 || true
"""
        helper_path = "/tmp/arnet-install-run.sh"
        sftp = c.open_sftp()
        with sftp.file(helper_path, "w") as f:
            f.write(helper)
        sftp.chmod(helper_path, 0o755)
        sftp.close()

        # Feed sudo password on stdin
        print("+ sudo install-local")
        stdin, stdout, stderr = c.exec_command(
            f"sudo -S -p '' bash {helper_path}",
            timeout=2400,
            get_pty=True,
        )
        stdin.write(PASSWORD + "\n")
        stdin.flush()
        # stream output
        chunks = []
        while True:
            if stdout.channel.recv_ready():
                data = stdout.channel.recv(4096).decode("utf-8", "replace")
                sys.stdout.write(data)
                sys.stdout.flush()
                chunks.append(data)
            if stdout.channel.exit_status_ready():
                # drain
                while stdout.channel.recv_ready():
                    data = stdout.channel.recv(4096).decode("utf-8", "replace")
                    sys.stdout.write(data)
                    sys.stdout.flush()
                    chunks.append(data)
                break
            time.sleep(0.2)
        code = stdout.channel.recv_exit_status()
        text = "".join(chunks)
        if code != 0 or "INSTALL_OK" not in text:
            print("\ninstall failed", code, file=sys.stderr)
            return code or 1
        print("\nDEPLOY OK")
        return 0
    finally:
        c.close()


if __name__ == "__main__":
    raise SystemExit(main())
