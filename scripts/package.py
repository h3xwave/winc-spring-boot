"""Build one self-contained plugin ZIP using the version and commands in plugin.json."""
import argparse
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
PROGRAM = "winc-spring-boot-go"
TARGETS = [f"{system}-{arch}" for system in ("darwin", "linux", "windows")
           for arch in ("amd64", "arm64")]


def bind_launcher(manifest, binary_name):
    """Preserve all action IDs and permission prefixes; only bind the executable."""
    bundled = "${plugin:dir}/dist/" + binary_name
    contributes = manifest["contributes"]
    commands = [*manifest["permissions"], *contributes["commands"]]
    for item in contributes.get("inputs", []):
        if "command" in item.get("discover", {}):
            commands.append(item["discover"]["command"])
    for command in commands:
        if command.get("command") == PROGRAM:
            command["command"] = bundled


def zip_entry(archive, path, data, mode=0o644):
    info = ZipInfo(path)
    info.create_system = 3
    info.external_attr = (stat.S_IFREG | mode) << 16
    archive.writestr(info, data, compress_type=ZIP_DEFLATED)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", choices=TARGETS)
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    parser.add_argument("--tag", help="Refuse to build when the tag does not match the manifest")
    args = parser.parse_args()
    manifest = json.loads((ROOT / "plugin.json").read_text(encoding="utf-8"))
    version = manifest["version"]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", version):
        parser.error("invalid plugin.json version")
    if args.tag is not None and args.tag != "v" + version:
        parser.error(f"tag {args.tag!r} does not match plugin.json version {version}")
    system, arch = args.target.split("-")
    name = PROGRAM + (".exe" if system == "windows" else "")
    bind_launcher(manifest, name)
    args.output.mkdir(parents=True, exist_ok=True)
    dest = args.output / f"{PROGRAM}-{version}-{args.target}.zip"
    with tempfile.TemporaryDirectory() as scratch:
        exe = Path(scratch) / name
        subprocess.run(["go", "build", "-trimpath", "-ldflags", "-X main.launcherVersion=" + version,
                        "-o", str(exe), "./cmd/winc-spring-boot-go"],
                       cwd=ROOT, env=dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0"), check=True)
        with ZipFile(dest, "w") as archive:
            zip_entry(archive, "plugin.json", (json.dumps(manifest, ensure_ascii=False, indent=2) + "\n").encode())
            zip_entry(archive, "dist/" + name, exe.read_bytes(), 0o755)
            files = [*sorted((ROOT / "locales").glob("*.json")), ROOT / "README.md",
                     ROOT / "README.zh-CN.md", ROOT / "LICENSE", *sorted((ROOT / "docs").rglob("*.md"))]
            for path in files:
                zip_entry(archive, path.relative_to(ROOT).as_posix(), path.read_bytes())
    print(dest)


if __name__ == "__main__":
    main()
