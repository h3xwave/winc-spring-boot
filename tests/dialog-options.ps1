$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('sb-options-' + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $root
function Invoke-Launcher {
    $output = powershell -NoProfile -ExecutionPolicy Bypass -File "$PSScriptRoot/../scripts/spring-boot.ps1" -ProjectRoot $root @args
    if ($LASTEXITCODE) { throw "Launcher failed: $args" }
    $output -join "`n"
}
try {
    $env:LOCALAPPDATA = $root
    $env:SB_LAUNCH_MODE = 'buildTool'
    $env:SB_USE_WRAPPER = 'true'
    Set-Content "$root/pom.xml" '<project/>'
    Set-Content "$root/mvnw.cmd" '@exit /b 0' -Encoding Ascii
    foreach ($app in 'Alpha','Beta') {
        Set-Content "$root/$app.java" "@SpringBootApplication class $app { public static void main(String[] a) {} }"
        $env:SB_APP = "maven|.|$app"
        $env:SB_PROFILES = "spring$app"
        $env:SB_BUILD_PROFILES = "build$app"
        $env:SB_JVM_ARGS = "-Dtest=$app"
        $env:SB_APP_ARGS = "--config=$app"
        $env:SB_WORK_DIR = "cwd$app"
        $null = New-Item -ItemType Directory -Path "$root/cwd$app"
        Invoke-Launcher -Action save-config
    }
    $env:SB_APP = 'maven|.|Alpha'
    foreach ($action in 'run','debug') {
        $result = Invoke-Launcher -Action $action -FromDialog -DryRun
        foreach ($expected in 'springAlpha','buildAlpha','-Dtest=Alpha','--config=Alpha','cwdAlpha') {
            if (!$result.Contains($expected) -or $result.Contains('Beta')) { throw $result }
        }
    }
    $result = Invoke-Launcher -Action run -DryRun
    if (!$result.Contains('--config=Beta')) { throw 'Non-dialog overrides were lost' }
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force
}
