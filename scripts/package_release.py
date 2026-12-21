"""Package a prebuilt Windows binary. Only the named public files are used."""

import hashlib
import json
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo


def digest(data):
    return hashlib.sha256(data).hexdigest()


def sums(files):
    return "".join(f"{digest(data)}  {name}\n" for name, data in files.items())


def windows_text(path):
    return path.read_text(encoding="utf-8").replace("\n", "\r\n").encode("utf-8")


def package():
    root = Path(__file__).resolve().parents[1]
    release = root / "release"
    info = json.loads((release / "vram-live.json").read_text(encoding="utf-8"))["release"]
    exe = info["executable"]
    filename = info["windows_zip"].rsplit("/", 1)[-1]
    if not all(n and n == Path(n).name and "/" not in n and "\\" not in n
               and ":" not in n for n in (exe, filename)):
        raise ValueError("Use plain filenames in release/vram-live.json")
    if not exe.endswith(".exe") or not filename.endswith(".zip"):
        raise ValueError("Expected a Windows executable and a ZIP")
    output = root / "dist"
    output.mkdir(exist_ok=True)
    files = {exe: (root / exe).read_bytes()}
    for path in (release / "START-HERE.txt", root / "LICENSE", release / "GO-LICENSE.txt"):
        files[path.name] = windows_text(path)
    files["SHA256SUMS.txt"] = sums(files).replace("\n", "\r\n").encode("ascii")
    archive = output / filename
    with ZipFile(archive, "w") as z:
        for name, data in files.items():
            entry = ZipInfo(name, (2026, 12, 21, 0, 0, 0))
            entry.compress_type = ZIP_DEFLATED
            entry.create_system = 0
            entry.external_attr = 32
            z.writestr(entry, data, compresslevel=9)
    with ZipFile(archive) as z:
        if z.namelist() != list(files) or any(z.read(n) != data for n, data in files.items()):
            raise ValueError("Release archive did not verify")
    manifest = sums({filename: archive.read_bytes(), exe: files[exe]})
    (output / "SHA256SUMS.txt").write_bytes(manifest.encode("ascii"))
    print(manifest, end="")
    if digest(files[exe]) != info["exe_sha256"] or digest(archive.read_bytes()) != info["zip_sha256"]:
        print("Checksums differ from release/vram-live.json. Review the build before publishing.")


if __name__ == "__main__":
    package()
