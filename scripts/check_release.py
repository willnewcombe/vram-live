"""Catch mismatched public download links and versions, offline, without running the app."""

import hashlib
import json
import re
import sys
from pathlib import Path


def check():
    root = Path(__file__).resolve().parents[1]

    def read(name):
        return (root / name).read_text(encoding="utf-8")

    def require(condition, message):
        if not condition:
            raise ValueError(message)

    project = json.loads(read("release/stable.json"))
    info = project["release"]
    tag = info["tag"]
    match = re.fullmatch(r"v(\d+)\.(\d+)\.\d+", tag)
    require(match, "Expected a numbered release tag")
    require(info["prerelease"] is False, "The stable updater requires a regular release")
    version = ".".join(match.groups())
    stem = "VRAM-Live" + version.replace(".", "")
    filename, program = stem + "-windows-amd64.zip", "VRAM-Live.exe"
    repo = project["repository"]
    page = repo + "/releases"
    require(repo == 'https://github.com/willnewcombe/vram-live', "Unexpected publisher")
    feed = read("internal/updater/feed.go")
    require(tag in feed and program in feed, "The updater must match this version and executable")
    updates = project["behaviour"]["updates"]
    require(updates["automatic_default"] is False and updates["interval_hours_when_enabled"] == 24
            and updates["file_replaced"] == program, "Unexpected automatic update policy")
    checksums = f"{repo}/blob/{tag}/release/SHA256SUMS"
    url = f"{page}/download/{tag}/{filename}"
    require(info["page"] == f"{page}/tag/{tag}", "Release page does not match tag")
    require(info["windows_zip"] == url, "Incorrect Windows ZIP URL")
    require(info["executable"] == program, "Incorrect Windows executable name")
    for name in ["README.md", "llms.txt", "docs/llms.txt", "docs/index.html"]:
        body = read(name)
        require(url in body, f"{name} needs a direct link to {filename}")
        require(program in body, f"{name} needs to identify {program}")
        require(checksums in body, f"{name} needs the tagged checksums")
    # Only 3.12 serves as the bridge from the older prerelease-only parser.
    # Later versions keep that file pinned so old clients can always upgrade.
    if tag == "v3.12.0":
        bridge = json.loads(read("release/vram-live.json"))
        old = bridge["release"]
        alias = "v3.12.0-beta.2"
        require(bridge["repository"] == repo and bridge["name"] == project["name"] and
                old["tag"] == alias and old["prerelease"] is True and
                old["page"] == info["page"].replace(tag, alias) and
                old["windows_zip"] == url.replace(tag, alias) and
                all(old[key] == info[key] for key in
                    ("published", "zip_sha256", "exe_sha256", "executable", "code_signed")),
                "The one-time compatibility download must be identical to 3.12")
    site = read("docs/index.html")
    schema = json.loads(site.split('<script type="application/ld+json">', 1)[1].split("</script>", 1)[0])
    require(schema["downloadUrl"] == url and f'href="{url}"' in site, "Incorrect website download")
    require(schema["softwareVersion"] == tag[1:], "Update the website version")
    for name in ["release/START-HERE.txt", "CONTRIBUTING.md", "internal/startup/startup.go"]:
        require(program in read(name), f"{name} needs the current app filename")
    quick_start = read("release/START-HERE.txt")
    require(checksums in quick_start, "Update the quick start checksum URL")
    guide = f"{repo}/blob/{tag}/docs/status-guide.md"
    require(project["status_guide"] == guide and guide in quick_start, "Update the tagged status guide")
    for name in ["cmd/vram-live/main_windows.go", "docs/status-guide.md", "CHANGELOG.md"]:
        require(version in read(name), f"{name} needs a version update")
    for name in ["README.md", "docs/status-guide.md", "release/START-HERE.txt"]:
        body = read(name).lower()
        for word in ["scan only", "teal", "amber", "red", "blue", "grey", "shifted", "f1", "learn & hold"]:
            require(word in body, f"{name} is missing status guidance for {word}")
    for name in ["README.md", "llms.txt", *root.glob("docs/*.md")]:
        for link in re.findall(r"\]\(([^ )]+)\)", read(name)):
            if "://" in link:
                continue
            path, _, _ = link.partition("#")
            if path:
                require(((root / name).parent / path).is_file(), f"Broken link in {name} to {path}")
    sums = {}
    for line in read("release/SHA256SUMS").splitlines():
        digest, _, name = line.partition("  ")
        require(name and name not in sums and re.fullmatch("[a-f0-9]{64}", digest),
                "Invalid or duplicate checksum in release/SHA256SUMS")
        sums[name] = digest
    for name in ["internal/worker/gpu/mem.cubin", "cmd/vram-live/icon_windows_amd64.syso"]:
        require(hashlib.sha256((root / name).read_bytes()).hexdigest() == sums.get(name),
                f"Missing or conflicting checksum for {name}")
    for name, field in [(filename, "zip_sha256"), (program, "exe_sha256")]:
        require(name in sums and sums[name] == info[field] and info[field] != "0" * 64,
                f"Missing or conflicting checksum for {name}")
    if len(sys.argv) > 1:
        require(info["published"] is True, "Publish the release metadata before tagging")
        require(sys.argv[1] == tag or (tag == "v3.12.0" and sys.argv[1] == alias),
                "Git tag differs from release metadata")
        require(hashlib.sha256((root / program).read_bytes()).hexdigest() == sums[program],
                "Windows build differs from published executable")
    print("Checked the Windows download, status guides and metadata for", tag)


if __name__ == "__main__":
    check()
