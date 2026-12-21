$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('sb-corrupt-' + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $root
function Save-Options {
    powershell -NoProfile -ExecutionPolicy Bypass -File "$PSScriptRoot/../scripts/spring-boot.ps1" -ProjectRoot $root -Action save-config
}
try {
    $env:LOCALAPPDATA = $root
    $env:SB_APP = 'maven|.|Main'
    $store = "$root/winc-plugins/spring-boot-projects.json"
    Save-Options
    if ($LASTEXITCODE -or !(Test-Path $store)) { throw 'Cannot initialize a missing store' }
    foreach ($bad in '', '{"secret":', '[{}]', '{"p":null}', '{"p":{"apps":[]}}', '{"p":{"apps":{"a":{"appArgs":{}}}}}') {
        [IO.File]::WriteAllText($store, $bad)
        $before = (Get-FileHash $store).Hash
        $ErrorActionPreference = 'Continue'
        $result = Save-Options 2>&1 | Out-String
        $ErrorActionPreference = 'Stop'
        if ($LASTEXITCODE -ne 2 -or (Get-FileHash $store).Hash -ne $before -or $result.Contains('secret')) {
            throw "Did not protect damaged store: $result"
        }
    }
    [IO.File]::WriteAllText($store, '{"other":{"app":"old","appArgs":"--keep"}}')
    Save-Options
    if ($LASTEXITCODE) { throw 'Legacy migration failed' }
    Save-Options
    if ($LASTEXITCODE -or ([IO.File]::ReadAllText($store) | ConvertFrom-Json).other.apps.old.appArgs -ne '--keep') {
        throw 'Another project was lost'
    }
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force
}
