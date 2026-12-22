"""Check an artifact from this build, and optionally smoke-test its native launcher."""
import argparse
import json
import os
from pathlib import Path
import stat
import subprocess
import tempfile
from zipfile import ZipFile

from package import PROGRAM, ROOT, TARGETS


def check(archive_path, target, unpack):
    manifest = json.loads((ROOT / "plugin.json").read_text(encoding="utf-8"))
    name = PROGRAM + (".exe" if target.startswith("windows-") else "")
    entry = "dist/" + name
    with ZipFile(archive_path) as archive:
        # Explicit file allowlist: never extract an unexpected archive path.
        names = {"plugin.json", "LICENSE", "README.md", "README.zh-CN.md",
                 entry}
        names.update(f.relative_to(ROOT).as_posix() for f in (ROOT / "docs").rglob("*.md"))
        names.update("locales/" + f.name for f in (ROOT / "locales").glob("*.json"))
        if sorted(archive.namelist()) != sorted(names):
            raise ValueError("archive file list does not match the package contract")
        if not (archive.getinfo(entry).external_attr >> 16) & stat.S_IXUSR:
            raise ValueError("Unix executable flag is missing")
        packed = json.loads(archive.read("plugin.json"))
        # Only executable names change between a source checkout and local ZIP.
        # Reconstruct the source manifest without maintaining a second list of command locations.
        from_package = '${plugin:dir}/' + entry
        def unbind(value):
            if isinstance(value, dict):
                return {k: (PROGRAM if k == 'command' and v == from_package else unbind(v))
                        for k, v in value.items()}
            if isinstance(value, list):
                return [unbind(i) for i in value]
            return value
        if unbind(packed) != manifest or f'"command": "{PROGRAM}"' in json.dumps(packed):
            raise ValueError("packaged actions, discovery or process permissions do not match source")
        if not unpack:
            return
        unpack.mkdir(parents=True, exist_ok=True)
        archive.extractall(unpack)
    exe = unpack / entry
    exe.chmod(0o755)
    with tempfile.TemporaryDirectory(prefix="winc package smoke ") as tmp:
        root = Path(tmp)
        # A launcher resolved by PATH cannot pass this check. No JDK or Maven
        # is needed merely to discover an explicit application.
        env = dict(os.environ, PATH=str(root / "empty-path"))
        version = subprocess.check_output([str(exe.resolve()), "--version"], cwd=root, env=env, text=True)
        if version.strip() != PROGRAM + " " + packed["version"]:
            raise ValueError("CLI and manifest versions differ")
        (root / ".winc").mkdir()
        (root / ".winc/spring-boot-go.json").write_text(json.dumps({
            "version": 1, "apps": [{"id": "demo", "label": "Demo", "module": ".", "mainClass": "demo.App"}],
            "launchConfigurations": [{"id": "demo-local", "name": "Demo local", "app": "demo"}],
            "defaultLaunch": "demo-local",
        }), encoding="utf-8")
        (root / "pom.xml").write_text("<project/>", encoding="utf-8")
        action = next(i for i in packed["contributes"]["inputs"] if i["key"] == "configuration")["discover"]["command"]
        cmd = action["command"].replace('${plugin:dir}', str(unpack.resolve()))
        argv = [arg.replace('${project:root}', str(root)) for arg in action["args"]]
        output = subprocess.check_output([cmd, *argv], cwd=root, env=env, text=True)
        choices = [line.split("\t", maxsplit=1)[0] for line in output.splitlines()]
        if choices != ["launch:demo-local", "app:demo"]:
            raise ValueError("packaged Winc discovery lost the named or original app selection")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", choices=TARGETS)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--native-unpack", type=Path)
    args = parser.parse_args()
    archives = list(args.directory.glob(f"{PROGRAM}-*-{args.target}.zip"))
    if len(archives) != 1:
        parser.error("expected one exact-target ZIP")
    check(archives[0], args.target, args.native_unpack)
