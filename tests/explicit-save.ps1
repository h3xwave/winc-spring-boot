$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('sb-save-' + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $root
function Invoke-Launcher {
    powershell -NoProfile -ExecutionPolicy Bypass -File "$PSScriptRoot/../scripts/spring-boot.ps1" -ProjectRoot $root @args
    if ($LASTEXITCODE) { throw "Launcher failed: $args" }
}
try {
    $env:LOCALAPPDATA = $root
    $env:SB_APP = 'maven|.|Main'
    $env:SB_LAUNCH_MODE = 'buildTool'
    $env:SB_USE_WRAPPER = 'true'
    Set-Content "$root/pom.xml" '<project><properties><start-class>Main</start-class></properties></project>'
    Set-Content "$root/mvnw.cmd" '@exit /b 0' -Encoding Ascii
    $store = "$root/winc-plugins/spring-boot-projects.json"
    Invoke-Launcher -Action save-config -DryRun
    if (Test-Path $store) { throw 'DryRun created a store' }
    $env:SB_APP_ARGS = '--saved'
    Invoke-Launcher -Action save-config
    $before = (Get-FileHash $store).Hash
    $env:SB_APP_ARGS = '--unsaved'
    foreach ($action in 'run', 'debug') {
        Invoke-Launcher -Action $action -FromDialog -DryRun
        Invoke-Launcher -Action $action -FromDialog
        if ((Get-FileHash $store).Hash -ne $before) { throw "$action changed the store" }
    }
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force
}
