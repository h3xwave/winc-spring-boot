#!/usr/bin/env python3
"""Rebuild the embedded model observer with JDK 17+ and a local Maven 3.9 installation."""
import os
import pathlib
import subprocess
import sys
import tempfile
import zipfile

def member(archive, name, data):
    info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
    info.create_system = 3
    info.external_attr = 0o100644 << 16
    archive.writestr(info, data)


here = pathlib.Path(__file__).resolve().parent
maven = pathlib.Path(sys.argv[1]).resolve()
libs = sorted((maven / "lib").glob("*.jar"))
if not any(p.name.startswith("maven-core-3.9.") for p in libs):
    raise SystemExit("Pass the path to an Apache Maven 3.9 distribution")
java = pathlib.Path(os.environ["JAVA_HOME"]) / "bin" / ("java.exe" if os.name == "nt" else "java") if "JAVA_HOME" in os.environ else "java"
with tempfile.TemporaryDirectory() as out:
    subprocess.run([
        str(java), "-m", "jdk.compiler/com.sun.tools.javac.Main",
        "-source", "8", "-target", "8", "-Xlint:-options", "-g:none",
        "-cp", os.pathsep.join(map(str, libs)), "-d", out, str(here / "WincModelSpy.java"),
    ], check=True)
    product = here.parents[1] / "cmd" / "winc-spring-boot-go" / "maven_model_spy.jar"
    with zipfile.ZipFile(product, "w", zipfile.ZIP_STORED) as archive:
        for path in sorted(pathlib.Path(out).rglob("*.class")):
            member(archive, path.relative_to(out).as_posix(), path.read_bytes())
        member(archive, "META-INF/plexus/components.xml", (here / "components.xml").read_bytes())
