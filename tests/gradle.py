"""Run with JDK + Gradle on PATH. Set SH to Git sh on Windows; TEST_SPRING_BOOT=1 adds the real plugin."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parents[1] / 'scripts'


class GradleTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory(prefix='winc gradle ')
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        (self.root / 'settings.gradle').write_text("rootProject.name = 'fixture'\n")
        boot = os.getenv('TEST_SPRING_BOOT') == '1'
        setup = """
buildscript {
    repositories { mavenCentral() }
    dependencies { classpath 'org.springframework.boot:spring-boot-gradle-plugin:3.4.5' }
}
plugins { id 'java' }
apply plugin: 'org.springframework.boot'
tasks.named('bootRun') {
""" if boot else """
plugins { id 'java' }
tasks.register('bootRun', JavaExec) {
"""
        (self.root / 'build.gradle').write_text(setup + """
    classpath = sourceSets.main.runtimeClasspath
    mainClass.set('Demo')
    doFirst { assert workingDir.isDirectory() : workingDir }
}
""")
        src = self.root / 'src/main/java'
        src.mkdir(parents=True)
        (src / 'Demo.java').write_text('''public class Demo {
    public static void main(String[] args) {
        System.out.println("Demo: " + System.getProperty("message") + " in " + new java.io.File(".").getAbsoluteFile().getParentFile().getName());
    }
}''')

    def launch(self, expected, action='run', *, fail=False, **inputs):
        env = {k: v for k, v in os.environ.items() if not k.startswith('SB_')}
        env.update(SB_APP='gradle|.|Demo', LOCALAPPDATA=str(self.root), XDG_STATE_HOME=str(self.root))
        env.update(inputs)
        root = self.root.as_posix()
        commands = []
        if os.name == 'nt':
            commands.append(['powershell', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', str(SCRIPTS / 'spring-boot.ps1'),
                             '-Action', action, '-ProjectRoot', root])
        if os.name != 'nt' or os.getenv('SH'):
            commands.append([os.getenv('SH', 'sh'), (SCRIPTS / 'spring-boot.sh').as_posix(), action, root])
        for cmd in commands:
            with self.subTest(launcher=cmd[0]):
                result = subprocess.run(cmd, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                        encoding='utf-8', errors='replace', timeout=120)
                self.assertEqual(result.returncode == 0, not fail, result.stdout)
                self.assertIn(expected, result.stdout)

    def test_literal_inputs(self):
        (self.root / "John's folder").mkdir()
        self.launch(r"Demo: it's a\path $value in John's folder", SB_WORK_DIR="John's folder",
                    SB_JVM_ARGS=r'''-Dmessage="it's a\path $value"''')

    def test_only_selected_project(self):
        (self.root / 'settings.gradle').write_text("include 'nested:app', 'other'\n")
        (self.root / 'other').mkdir()
        (self.root / 'nested/app').mkdir(parents=True)
        with (self.root / 'build.gradle').open('a') as build:
            build.write('''
project(':other') {
    tasks.register('bootRun', JavaExec) { doFirst { throw new GradleException('started other') } }
}
project(':nested:app') {
    tasks.register('bootRun', JavaExec) {
        classpath = rootProject.sourceSets.main.runtimeClasspath
        mainClass.set('Demo')
    }
}
gradle.taskGraph.whenReady {
    assert project(':other').tasks.bootRun.systemProperties.message == null
}
''')
        self.launch('Demo: root in ', SB_JVM_ARGS='-Dmessage=root')
        self.launch('Demo: nested in app', SB_APP='gradle|nested/app|Demo', SB_JVM_ARGS='-Dmessage=nested')

    def test_main_overrides_project_default(self):
        (self.root / 'src/main/java/Other.java').write_text('''public class Other {
    public static void main(String[] args) { System.out.println("Other: " + args[0]); }
}''')
        self.launch('Other: --ok', SB_APP='gradle|.|Other', SB_APP_ARGS='--ok')

    def test_reuse_runs_existing_bytecode_only(self):
        (self.root / 'settings.gradle').write_text("include 'lib'\n")
        lib = self.root / 'lib/src/main/java/Lib.java'
        lib.parent.mkdir(parents=True)
        lib.write_text('public class Lib { public static String value() { return "previous"; } }')
        with (self.root / 'build.gradle').open('a') as build:
            build.write("project(':lib') { apply plugin: 'java' }\ndependencies { implementation project(':lib') }\n")
        main = self.root / 'src/main/java/Demo.java'
        main.write_text('''public class Demo {
    public static void main(String[] args) { System.out.println(Lib.value() + ":" + System.getProperty("message")); }
}''')
        self.launch('Run without Fast Restart first', 'reuse', fail=True)
        self.launch('previous:null')
        main.write_text('not valid java')
        lib.write_text('not valid java either')
        (self.root / 'gradle.properties').write_text('org.gradle.configuration-cache=true\n')
        with (self.root / 'build.gradle').open('a') as build:
            build.write('''
tasks.register('prepareLaunch') { doLast { throw new GradleException('unexpected prerequisite') } }
tasks.named('bootRun') { dependsOn 'prepareLaunch' }
''')
        self.launch('previous:existing', 'reuse', SB_JVM_ARGS='-Dmessage=existing')


if __name__ == '__main__':
    unittest.main()
