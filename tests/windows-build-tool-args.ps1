# Inspect argv after both Windows PowerShell and the batch wrapper, not the DryRun preview.
$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot ('tool-args-' + [guid]::NewGuid().ToString('N'))
try {
    $null = New-Item -ItemType Directory -Path $root
    Set-Content "$root\Main.java" 'class Main {public static void main(String[] args) {for(String a : args) System.out.println("arg=" + a);}}' -Encoding Ascii
    javac "$root\Main.java"
    if ($LASTEXITCODE) { throw 'javac failed' }
    Set-Content "$root\mvnw.cmd", "$root\gradlew.bat" '@java -cp "%~dp0." Main %*' -Encoding Ascii
    foreach ($tool in 'maven', 'gradle') {
        $out = powershell -NoProfile -Command {
            param($root, $tool, $script)
            $env:LOCALAPPDATA = "$root\state"
            $env:SB_APP = "$tool|.|Main"
            $env:SB_LAUNCH_MODE = 'buildTool'
            $env:SB_USE_WRAPPER = 'true'
            $env:SB_JVM_ARGS = if ($tool -eq 'maven') { '-Ddir="C:\My Files" -Xmx128m' }
            $env:SB_APP_ARGS = '--label="A B" --mode ''two words'' --owner="O''Neil"'
            & $script -Action run -ProjectRoot $root
        } -Args $root, $tool, "$PSScriptRoot\..\scripts\spring-boot.ps1"
        $prefix = if ($tool -eq 'maven') { '-Dspring-boot.run.arguments=' } else { '--args=' }
        $expected = "'--label=A B' --mode 'two words' '--owner=O'`"'`"'Neil'"
        if ($LASTEXITCODE -or $out -notcontains "arg=$prefix$expected") { throw "Unexpected $tool arguments: $out" }
        if ($tool -eq 'maven' -and $out -notcontains "arg=-Dspring-boot.run.jvmArguments='-Ddir=C:\My Files' -Xmx128m") {
            throw "Unexpected JVM arguments: $out"
        }
    }
} finally {
    if ((Resolve-Path -LiteralPath $root).Path -eq $root) { Remove-Item -LiteralPath $root -Recurse -Force }
}
