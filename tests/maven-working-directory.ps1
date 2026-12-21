$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot ('maven-cwd-' + [guid]::NewGuid().ToString('N'))
try {
    $null = New-Item -ItemType Directory -Path "$root\app", "$root\run here"
    Set-Content "$root\app\pom.xml" '<project/>'
    Set-Content "$root\mvnw.cmd" '@echo CWD=%CD%','@echo ARGS=%*' -Encoding Ascii
    foreach ($dir in 'run here', '') {
        $out = powershell -NoProfile -Command {
            param($root, $dir, $script)
            $env:LOCALAPPDATA = "$root\state"
            $env:SB_APP = 'maven|app|Main'
            $env:SB_LAUNCH_MODE = 'buildTool'
            $env:SB_USE_WRAPPER = 'true'
            $env:SB_WORK_DIR = $dir
            $action = if ($dir) { 'run' } else { 'reuse' }
            & $script -Action $action -ProjectRoot $root
        } -Args $root, $dir, "$PSScriptRoot\..\scripts\spring-boot.ps1"
        if ($LASTEXITCODE -or $out -notcontains "CWD=$root\app") { throw "Wrong Maven directory: $out" }
        if (!($out -match '^ARGS=spring-boot:run ')) { throw "Not using Maven: $out" }
        $arg = '-Dspring-boot.run.workingDirectory='
        if ($dir -and !($out -join ' ').Contains("`"$arg$root\$dir`"")) { throw "Wrong application directory: $out" }
        if (!$dir -and ($out -join ' ').Contains($arg)) { throw "Unexpected override: $out" }
    }
} finally {
    if ((Resolve-Path -LiteralPath $root).Path -eq $root) { Remove-Item -LiteralPath $root -Recurse -Force }
}
