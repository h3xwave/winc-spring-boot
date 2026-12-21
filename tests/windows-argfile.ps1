# Requires JDK 9+ on PATH. Use a real Java launcher so it must resolve @argfile.
$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot ('long cp ' + [guid]::NewGuid().ToString('N'))
try {
    $null = New-Item -ItemType Directory -Path "$root\target\classes", "$root\run here"
    Set-Content "$root\pom.xml" '<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>app</artifactId><version>1</version></project>' -Encoding Ascii
    Set-Content "$root\Main.java" 'class Main { public static void main(String[] a) { System.out.println(System.getProperty("user.dir")); } }' -Encoding Ascii
    javac -d "$root\target\classes" "$root\Main.java"
    if ($LASTEXITCODE) { throw 'javac failed' }
    $deps = (1..1200 | ForEach-Object { "C:\fake-dependency\library-$_.jar" }) -join ';'
    Set-Content "$root\deps.txt" $deps -Encoding Ascii
    Set-Content "$root\mvnw.cmd" '@copy /y deps.txt target\winc-spring-boot-cp.txt >nul' -Encoding Ascii
    $out = powershell -NoProfile -Command {
        param($root, $script)
        $env:LOCALAPPDATA = "$root\state"
        $env:SB_APP = 'maven|.|Main'
        $env:SB_LAUNCH_MODE = 'direct'
        $env:SB_USE_WRAPPER = 'true'
        $env:SB_WORK_DIR = 'run here'
        & $script -Action run -ProjectRoot $root
    } -Args $root, "$PSScriptRoot\..\scripts\spring-boot.ps1"
    if ($LASTEXITCODE -or $out -notcontains "$root\run here") { throw "Launch failed: $out" }
    if (Test-Path "$root\target\winc-java-*.args") { throw 'Temporary argfile not removed' }
} finally {
    if ((Resolve-Path -LiteralPath $root).Path -eq $root) { Remove-Item -LiteralPath $root -Recurse -Force }
}
