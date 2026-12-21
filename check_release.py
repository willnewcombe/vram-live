"""Catch mismatched public download links and versions, offline, without running the app."""

import hashlib
import json
import re
import sys
from pathlib import Path


def check():
    root = Path(__file__).resolve().parent

    def read(name):
        return (root / name).read_text(encoding="utf-8")

    def require(condition, message):
        if not condition:
            raise ValueError(message)

    project = json.loads(read("vram-live.json"))
    info = project["release"]
    tag = info["tag"]
    match = re.fullmatch(r"v(\d+)\.(\d+)\.\d+-beta\.\d+", tag)
    require(match, "Expected a versioned beta tag")
    version = ".".join(match.groups())
    stem = "VRAM-Live" + version.replace(".", "")
    filename, program = stem + "-windows-amd64.zip", stem + ".exe"
    page = project["repository"] + "/releases"
    url = f"{page}/download/{tag}/{filename}"
    require(info["page"] == f"{page}/tag/{tag}", "Release page does not match tag")
    require(info["windows_zip"] == url, "Incorrect Windows ZIP URL")
    require(info["executable"] == program, "Incorrect Windows executable name")
    for name in ["README.md", "llms.txt", "docs/llms.txt", "docs/index.html"]:
        body = read(name)
        require(url in body, f"{name} needs a direct link to {filename}")
        require(program in body, f"{name} needs to identify {program}")
    site = read("docs/index.html")
    schema = json.loads(site.split('<script type="application/ld+json">', 1)[1].split("</script>", 1)[0])
    require(schema["downloadUrl"] == url and f'href="{url}"' in site, "Incorrect website download")
    require(schema["softwareVersion"] == tag[1:], "Update the website version")
    for name in ["START-HERE.txt", "CONTRIBUTING.md", "startup.go"]:
        require(program in read(name), f"{name} needs the current app filename")
    for name in ["application_windows.go", "docs/status-guide.md", "CHANGELOG.md"]:
        require(version in read(name), f"{name} needs a version update")
    for name in ["README.md", "docs/status-guide.md", "START-HERE.txt"]:
        body = read(name).lower()
        for word in ["teal", "amber", "red", "blue", "grey", "shifted", "f1"]:
            require(word in body, f"{name} is missing status guidance for {word}")
    for name in ["README.md", "llms.txt", *root.glob("docs/*.md")]:
        for link in re.findall(r"\]\(([^ )]+)\)", read(name)):
            if "://" in link:
                continue
            path, _, _ = link.partition("#")
            if path:
                require(((root / name).parent / path).is_file(), f"Broken link in {name} to {path}")
    sums = {line.split("  ")[1]: line.split("  ")[0] for line in read("SHA256SUMS").splitlines()}
    for name, field in [(filename, "zip_sha256"), (program, "exe_sha256")]:
        require(re.fullmatch("[a-f0-9]{64}", info[field]) and sums.get(name) == info[field],
                f"Missing or conflicting checksum for {name}")
    if len(sys.argv) > 1:
        require(sys.argv[1] == tag, "Git tag differs from release metadata")
        require(hashlib.sha256((root / program).read_bytes()).hexdigest() == sums[program],
                "Windows build differs from published executable")
    print("Checked the Windows download, status guides and metadata for", tag)


if __name__ == "__main__":
    check()
