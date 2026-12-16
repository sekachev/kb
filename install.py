#!/usr/bin/env python3
"""Install the pinned KB release for this user. Requires Python 3.9+."""

import hashlib
import io
import json
import os
import platform
import shutil
import subprocess
import sys
import tempfile
import urllib.request
import zipfile
from pathlib import Path

VERSION = "0.1.0-alpha.3.1"
RELEASE = f"https://github.com/sekachev/kb/releases/download/v{VERSION}/"
SKILL_FILES = (
    "SKILL.md", "agents/openai.yaml", "scripts/review_mail.py",
    "LICENSE", "THIRD_PARTY_NOTICES.txt",
)


def asset():
    system = platform.system().lower()
    arch = platform.machine().lower()
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(arch, arch)
    if system not in ("darwin", "linux", "windows") or arch not in ("amd64", "arm64"):
        raise ValueError(f"Unsupported system {system}/{arch}")
    return f"kb-{system}-{arch}" + (".exe" if system == "windows" else "")


def fetch(name):
    with urllib.request.urlopen(RELEASE + name, timeout=60) as response:
        return response.read()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def release_files():
    sums = {}
    for line in fetch("SHA256SUMS").decode("ascii").splitlines():
        checksum, name = line.split()
        if name in sums:
            raise ValueError(f"Duplicate checksum for {name}")
        sums[name] = checksum

    def verified(name):
        data = fetch(name)
        if digest(data) != sums.get(name):
            raise ValueError(f"Missing or invalid SHA256 for {name}")
        return data

    binary = verified(asset())
    archive = verified(f"knowledge-base-{VERSION}.zip")
    with zipfile.ZipFile(io.BytesIO(archive)) as package:
        # Never use archive-provided paths as output filenames.
        skill = {name: package.read(f"knowledge-base/{name}") for name in SKILL_FILES}
    return binary, skill


def replace(path, data, executable=False):
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
        staged = Path(tmp) / path.name
        staged.write_bytes(data)
        if executable:
            staged.chmod(0o755)
            version = subprocess.check_output([str(staged), "version"], timeout=15)
            if version.strip() != f"kb {VERSION}".encode():
                raise ValueError("Unexpected CLI version")
        staged.replace(path)


def install(home):
    binary, skill = release_files()
    cli = home / ".local/bin" / ("kb.exe" if os.name == "nt" else "kb")
    target = home / ".agents/skills/knowledge-base"
    receipt = home / ".local/share/kb/install.json"
    files = {cli: binary, **{target / name: data for name, data in skill.items()}}
    for path in [receipt, *files]:
        if path.is_symlink() or (path.exists() and not path.is_file()):
            raise ValueError(f"Expected a regular file at {path}")
    for folder in (target, target / "scripts", target / "agents"):
        if folder.is_symlink():
            raise ValueError(f"Refusing to overwrite a linked skill at {folder}")
        if folder.exists() and not folder.is_dir():
            raise ValueError(f"Expected a directory at {folder}")

    previous = json.loads(receipt.read_text("utf-8")) if receipt.exists() else {}
    if not isinstance(previous, dict):
        raise ValueError(f"Invalid installation receipt {receipt}")
    skill_key = (target / "SKILL.md").relative_to(home).as_posix()
    if target.exists() and skill_key not in previous:
        raise ValueError(
            f"Unmanaged skill at {target}. Move the entire folder to a new backup "
            "outside the skills directory (for example, ~/knowledge-base-backup), "
            "then rerun the installer. Your files have not been changed."
        )
    hashes = {}
    for path, data in files.items():
        key = path.relative_to(home).as_posix()
        hashes[key] = digest(data)
        if path.exists() and digest(path.read_bytes()) not in (hashes[key], previous.get(key)):
            raise ValueError(f"Local changes at {path}. Back up and move this file first.")

    # Validate the staged executable before modifying an existing installation.
    replace(cli, binary, executable=True)
    # A fresh skill needs its receipt first so an interrupted install can be retried.
    fresh = not target.exists()
    record = json.dumps(hashes, indent=2).encode()
    if fresh:
        replace(receipt, record)
    for name, data in skill.items():
        replace(target / name, data)
    if not fresh:
        replace(receipt, record)
    print(f"Installed kb {VERSION} at {cli}\nInstalled knowledge-base at {target}")
    current = shutil.which(cli.name)
    if not current or Path(current).resolve() != cli.resolve():
        print(f"Put {cli.parent} first on PATH or use the full path above.")
        if os.name == "nt":
            print('$env:Path = "$HOME\\.local\\bin;$env:Path"')
        else:
            print('export PATH="$HOME/.local/bin:$PATH"')
    print("Restart your agent to discover the skill.")


if __name__ == "__main__":
    try:
        if sys.version_info < (3, 9):
            raise ValueError("Python 3.9 or later is required")
        install(Path.home())
    except (OSError, ValueError, KeyError, zipfile.BadZipFile, subprocess.SubprocessError) as error:
        sys.exit(f"Installation failed: {error}")
