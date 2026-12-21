"""Run with Python 3 + JDK 17 + Maven. Uses only a disposable local Maven repository."""
import os
from pathlib import Path
import subprocess
import tempfile

SCRIPTS = Path(__file__).resolve().parents[1] / 'scripts'
PLUGINS = '<build><plugins>' + ''.join(
    f'<plugin><artifactId>maven-{name}-plugin</artifactId><version>{version}</version></plugin>'
    for name, version in [('compiler', '3.13.0'), ('resources', '3.3.1'), ('dependency', '3.7.0')]
) + '</plugins></build>'


def pom(module, extra=''):
    return ('<project><modelVersion>4.0.0</modelVersion><groupId>test.winc</groupId>'
            f'<artifactId>{module}</artifactId><version>1.0</version>'
            '<properties><maven.compiler.release>17</maven.compiler.release></properties>'
            + extra + PLUGINS + '</project>')


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding='utf-8')


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp).resolve()
    repo = root / 'repo'
    project = root / 'reactor'
    artifact = repo / 'test/winc/lib/1.0'
    write(project / 'pom.xml', pom('parent', '<packaging>pom</packaging><modules><module>app</module></modules>'
          '<profiles><profile><id>workspace</id><modules><module>lib</module></modules></profile></profiles>'))
    write(project / 'app/pom.xml', pom('app', '<dependencies><dependency><groupId>test.winc</groupId>'
          '<artifactId>lib</artifactId><version>1.0</version></dependency></dependencies>'))
    write(project / 'lib/pom.xml', pom('lib'))
    write(artifact / 'lib-1.0.pom', pom('lib'))
    write(project / 'app/src/main/java/Main.java', 'public class Main {public static void main(String[] a) '
          '{System.out.println("loaded="+Lib.message());}}')
    lib = 'public class Lib {public static String message(){return "OLD";}}'
    write(project / 'lib/src/main/java/Lib.java', lib.replace('OLD', 'NEW'))
    write(root / 'Lib.java', lib)
    subprocess.run(['javac', 'Lib.java'], cwd=root, check=True)
    jar = artifact / 'lib-1.0.jar'
    subprocess.run(['jar', 'cf', str(jar), 'Lib.class'], cwd=root, check=True)
    env = {k: v for k, v in os.environ.items() if not k.startswith('SB_')}
    env.update(LOCALAPPDATA=tmp, XDG_STATE_HOME=tmp, SB_APP='maven|app|Main', TEST_REPO=str(repo))
    if os.name == 'nt':
        write(project / 'mvnw.cmd', '@call mvn.cmd -q -B "-Dmaven.repo.local=%TEST_REPO%" %*\n')
        cmd = ['powershell', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File',
               str(SCRIPTS / 'spring-boot.ps1'), '-ProjectRoot', str(project), '-Action']
    else:
        write(project / 'mvnw', '#!/bin/sh\nexec mvn -q -B "-Dmaven.repo.local=$TEST_REPO" "$@"\n')
        (project / 'mvnw').chmod(0o755)
        cmd = ['sh', str(SCRIPTS / 'spring-boot.sh')]

    def launch(action, expected):
        result = subprocess.run(cmd + [action] + ([] if os.name == 'nt' else [str(project)]),
                                env=env, cwd=project, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        print(result.stdout.decode('utf-8', errors='replace'))
        if expected is None:
            assert result.returncode == 2 and b'loaded=' not in result.stdout
        else:
            assert result.returncode == 0 and b'loaded=' + expected in result.stdout

    launch('run', b'OLD')
    env['SB_BUILD_PROFILES'] = 'workspace'
    launch('reuse', None)
    launch('run', b'NEW')
    launch('reuse', b'NEW')
    cp = project / 'app/target/winc-spring-boot-cp.txt'
    cp.write_text(str(jar), encoding='utf-8')  # Another reactor build overwrote this export.
    launch('reuse', None)
    launch('run', b'NEW')
    (project / 'lib/target/classes').rename(project / 'lib/target/old-classes')
    launch('reuse', None)
