"""Bundle the agent skill and refresh release checksums after go run ./scripts/build.go."""
import hashlib
import sys
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(root))
from install import SKILL_FILES, VERSION

dist = root / "dist"
archive = dist / f"knowledge-base-{VERSION}.zip"
with zipfile.ZipFile(archive, "w") as package:
    for name in SKILL_FILES:
        source = root if name in ("LICENSE", "THIRD_PARTY_NOTICES.txt") else root / "skill"
        item = zipfile.ZipInfo(f"knowledge-base/{name}")
        item.create_system = 3
        item.external_attr = 0o100644 << 16
        package.writestr(item, (source / name).read_bytes(), zipfile.ZIP_DEFLATED)

binaries = [f"kb-{system}-{arch}" + (".exe" if system == "windows" else "")
            for system in ("darwin", "linux", "windows") for arch in ("amd64", "arm64")]
for name in ("install.py", "LICENSE", "THIRD_PARTY_NOTICES.txt"):
    (dist / name).write_bytes((root / name).read_bytes())
files = [*binaries, archive.name, "install.py", "LICENSE", "THIRD_PARTY_NOTICES.txt"]
checksums = [f"{hashlib.sha256((dist / name).read_bytes()).hexdigest()}  {name}" for name in files]
(dist / "SHA256SUMS").write_bytes(("\n".join(checksums) + "\n").encode())
