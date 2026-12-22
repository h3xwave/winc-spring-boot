# Maven 3.9 effective project observer

This helper is loaded only into the launcher's installed Maven 3.9 process.
At Maven's SessionStarted event it selects the exact pom.xml from the
workspace reactor and writes Maven's own effective project model as UTF-8 to
the launcher's temporary directory. The application JVM never loads this
helper. No project lifecycle, POM, environment-file values or Maven repository
are changed, and Maven Wrapper, mvnd and existing core extensions keep their
existing launch sequence.

Rebuild the versioned, uncompressed JAR with JDK 21 and a Maven 3.9 installation:

    python3 tools/maven-model-spy/build.py /path/to/apache-maven-3.9.12

Go embeds the result so installed packages require neither Python nor an
extra dependency download. Linux CI rebuilds it and rejects a difference.

## Benchmark

`tools/benchmark-maven-launch.py` is a Linux-only disposable benchmark,
not a production startup or Winc GUI test. Supply the two prebuilt launchers,
the same Apache Maven and Java installation, and an already prepared local
Maven cache. An explicit `--seed-only` populates only a new synthetic
Maven project with public dependencies; it needs Maven Central access.

    python3 tools/benchmark-maven-launch.py /path/to/baseline /path/to/candidate \
      --maven-home /path/to/apache-maven-3.9.12 --java-home /path/to/jdk-21 \
      --seed /path/to/public-maven-cache --pairs 12 --warmups 2 --trace

The measured runs are offline after warm-up. Each pair executes both arms
adjacently, balances AB and BA order, and modifies a sibling reactor module so
the build cannot be skipped. The ready event checks the new module value and
a Profile-only dependency. It records the elapsed time from launching the
command to Spring's real readiness event; it records process exit separately.
Maven process counts are collected from separate strace runs, never timed.
