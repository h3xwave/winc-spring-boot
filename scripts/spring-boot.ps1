param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('discover', 'save-config', 'run', 'debug', 'reuse', 'run-file', 'debug-file', 'compile-reload')]
    [string]$Action,
    [Parameter(Mandatory = $true)]
    [string]$ProjectRoot,
    [switch]$FromDialog,
    [switch]$DryRun
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
try {
    [Console]::OutputEncoding = $Utf8NoBom
    $OutputEncoding = $Utf8NoBom
} catch {
}

function Fail {
    param([string]$Message, [int]$Code = 1)
    [Console]::Error.WriteLine("[Spring Boot] $Message")
    exit $Code
}

function Normalize-Root {
    param([string]$PathValue)
    if ([string]::IsNullOrWhiteSpace($PathValue)) {
        return ''
    }
    try {
        $full = [IO.Path]::GetFullPath($PathValue)
    } catch {
        $full = $PathValue
    }
    return $full.TrimEnd('\', '/')
}

function Get-StorePath {
    $base = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { [IO.Path]::Combine([Environment]::GetFolderPath('LocalApplicationData')) }
    return (Join-Path (Join-Path $base 'winc-plugins') 'spring-boot-projects.json')
}

function ConvertTo-StringHashtable {
    param($Object)
    $table = @{}
    if ($Object -is [System.Collections.IDictionary]) {
        foreach ($key in $Object.Keys) {
            $table[[string]$key] = $Object[$key]
        }
    } elseif ($Object -is [PSCustomObject]) {
        foreach ($prop in $Object.PSObject.Properties) {
            $table[[string]$prop.Name] = $prop.Value
        }
    } else {
        throw 'Expected a configuration object.'
    }
    return $table
}

function Assert-AppOptions {
    param([hashtable]$Options, [switch]$Legacy)
    $fields = @('profiles', 'buildProfiles', 'jvmArgs', 'appArgs', 'workDir')
    if ($Legacy) { $fields += 'app' }
    foreach ($key in $Options.Keys) {
        if ($key -notin $fields -or ($null -ne $Options[$key] -and $Options[$key] -isnot [string])) {
            throw 'Invalid application options.'
        }
    }
}

function Read-ProjectStore {
    $storePath = Get-StorePath
    try {
        $raw = [IO.File]::ReadAllText($storePath, [Text.UTF8Encoding]::new($false, $true))
        # ConvertFrom-Json can unwrap a single-element array into an object.
        if (-not $raw.TrimStart().StartsWith('{')) { throw 'Expected a JSON object.' }
        $parsed = $raw | ConvertFrom-Json -ErrorAction Stop
        if ($parsed -isnot [PSCustomObject]) { throw 'Invalid configuration root.' }
        $outer = @{}
        foreach ($prop in $parsed.PSObject.Properties) {
            $entry = ConvertTo-StringHashtable $prop.Value
            # Backward compatibility with flat v1.0 schema.
            if ($entry.ContainsKey('apps')) {
                if ($null -ne $entry['defaultApp'] -and $entry['defaultApp'] -isnot [string]) { throw 'Invalid default app.' }
                foreach ($field in $entry.Keys) {
                    if ($field -notin 'apps', 'defaultApp') { throw 'Unknown project option.' }
                }
                $appsMap = @{}
                $rawApps = ConvertTo-StringHashtable $entry['apps']
                foreach ($ak in $rawApps.Keys) {
                    $appsMap[$ak] = ConvertTo-StringHashtable $rawApps[$ak]
                    Assert-AppOptions $appsMap[$ak]
                }
                $outer[[string]$prop.Name] = @{
                    defaultApp = if ($entry.ContainsKey('defaultApp') -and $null -ne $entry['defaultApp']) { [string]$entry['defaultApp'] } else { '' }
                    apps       = $appsMap
                }
            } else {
                Assert-AppOptions $entry -Legacy
                $oldApp = if ($entry.ContainsKey('app') -and $null -ne $entry['app']) { [string]$entry['app'] } else { '' }
                $appKey = if ($oldApp) { $oldApp } else { '_default' }
                $appsMap = @{}
                $appsMap[$appKey] = @{
                    profiles      = if ($entry.ContainsKey('profiles') -and $null -ne $entry['profiles']) { [string]$entry['profiles'] } else { '' }
                    buildProfiles = if ($entry.ContainsKey('buildProfiles') -and $null -ne $entry['buildProfiles']) { [string]$entry['buildProfiles'] } else { '' }
                    jvmArgs       = if ($entry.ContainsKey('jvmArgs') -and $null -ne $entry['jvmArgs']) { [string]$entry['jvmArgs'] } else { '' }
                    appArgs       = if ($entry.ContainsKey('appArgs') -and $null -ne $entry['appArgs']) { [string]$entry['appArgs'] } else { '' }
                    workDir       = if ($entry.ContainsKey('workDir') -and $null -ne $entry['workDir']) { [string]$entry['workDir'] } else { '' }
                }
                $outer[[string]$prop.Name] = @{
                    defaultApp = $oldApp
                    apps       = $appsMap
                }
            }
        }
        return $outer
    } catch [IO.FileNotFoundException], [IO.DirectoryNotFoundException] {
        return @{}
    } catch {
        Fail "无法读取 Spring Boot 配置，未覆盖原文件。请备份并检查 JSON 格式及读取权限：$storePath" 2
    }
}

function Write-ProjectStore {
    param([hashtable]$Store)
    $storePath = Get-StorePath
    $dir = Split-Path -Parent $storePath
    if (-not (Test-Path -LiteralPath $dir -PathType Container)) {
        $null = New-Item -ItemType Directory -Force -Path $dir
    }
    $ordered = [ordered]@{}
    foreach ($key in ($Store.Keys | Sort-Object)) {
        $entry = $Store[$key]
        $appsOrdered = [ordered]@{}
        $appsMap = if ($entry.ContainsKey('apps') -and $null -ne $entry['apps']) { $entry['apps'] } else { @{} }
        foreach ($ak in ($appsMap.Keys | Sort-Object)) {
            $ae = $appsMap[$ak]
            $appInner = [ordered]@{}
            foreach ($field in @('profiles', 'buildProfiles', 'jvmArgs', 'appArgs', 'workDir')) {
                if ($ae.ContainsKey($field) -and $null -ne $ae[$field]) {
                    $appInner[$field] = [string]$ae[$field]
                } else {
                    $appInner[$field] = ''
                }
            }
            $appsOrdered[$ak] = $appInner
        }
        $ordered[$key] = [ordered]@{
            defaultApp = if ($entry.ContainsKey('defaultApp') -and $null -ne $entry['defaultApp']) { [string]$entry['defaultApp'] } else { '' }
            apps       = $appsOrdered
        }
    }
    $json = $ordered | ConvertTo-Json -Depth 6
    $tmp = "$storePath.tmp.$PID"
    [IO.File]::WriteAllText($tmp, $json, $Utf8NoBom)
    Move-Item -LiteralPath $tmp -Destination $storePath -Force
}

function Get-ProjectEntry {
    param([string]$RootKey)
    $store = Read-ProjectStore
    foreach ($k in $store.Keys) {
        if ([string]::Equals($k, $RootKey, [StringComparison]::OrdinalIgnoreCase)) {
            return $store[$k]
        }
    }
    return @{ defaultApp = ''; apps = @{} }
}

function Get-AppSavedConfig {
    param([hashtable]$ProjectEntry, [string]$AppKey)
    if ($null -eq $ProjectEntry -or -not $ProjectEntry.ContainsKey('apps')) { return @{} }
    $appsMap = $ProjectEntry['apps']
    if ($AppKey) {
        foreach ($k in $appsMap.Keys) {
            if ([string]::Equals($k, $AppKey, [StringComparison]::OrdinalIgnoreCase)) {
                return (ConvertTo-StringHashtable $appsMap[$k])
            }
        }
    }
    if ($appsMap.ContainsKey('_default')) {
        return (ConvertTo-StringHashtable $appsMap['_default'])
    }
    return @{}
}

function Save-ProjectAppConfig {
    param(
        [string]$RootKey,
        [string]$App,
        [string]$Profiles,
        [string]$BuildProfiles,
        [string]$JvmArgs,
        [string]$AppArgs,
        [string]$WorkDir
    )
    $store = Read-ProjectStore
    $existingKey = $null
    foreach ($k in $store.Keys) {
        if ([string]::Equals($k, $RootKey, [StringComparison]::OrdinalIgnoreCase)) {
            $existingKey = $k
            break
        }
    }
    $proj = if ($existingKey) { $store[$existingKey] } else { @{ defaultApp = ''; apps = @{} } }
    if ($existingKey -and -not [string]::Equals($existingKey, $RootKey, [StringComparison]::Ordinal)) {
        $null = $store.Remove($existingKey)
    }
    $trimmedApp = if ($null -ne $App) { $App.Trim() } else { '' }
    if ($trimmedApp) {
        $proj['defaultApp'] = $trimmedApp
    }
    $appKey = if ($trimmedApp) { $trimmedApp } else { '_default' }
    if (-not $proj.ContainsKey('apps') -or $null -eq $proj['apps']) {
        $proj['apps'] = @{}
    }
    $removeAppKey = $null
    foreach ($ak in $proj['apps'].Keys) {
        if ([string]::Equals($ak, $appKey, [StringComparison]::OrdinalIgnoreCase) -and -not [string]::Equals($ak, $appKey, [StringComparison]::Ordinal)) {
            $removeAppKey = $ak
            break
        }
    }
    if ($removeAppKey) { $null = $proj['apps'].Remove($removeAppKey) }
    $proj['apps'][$appKey] = @{
        profiles      = if ($null -ne $Profiles) { $Profiles.Trim() } else { '' }
        buildProfiles = if ($null -ne $BuildProfiles) { $BuildProfiles.Trim() } else { '' }
        jvmArgs       = if ($null -ne $JvmArgs) { $JvmArgs.Trim() } else { '' }
        appArgs       = if ($null -ne $AppArgs) { $AppArgs.Trim() } else { '' }
        workDir       = if ($null -ne $WorkDir) { $WorkDir.Trim() } else { '' }
    }
    $store[$RootKey] = $proj
    Write-ProjectStore -Store $store
}

function Split-CommandArgs {
    param([string]$Text)
    if ([string]::IsNullOrWhiteSpace($Text)) {
        return
    }
    $result = New-Object System.Collections.Generic.List[string]
    $sb = New-Object System.Text.StringBuilder
    $inQuote = $false
    $quoteChar = [char]0
    $tokenStarted = $false
    $len = $Text.Length
    for ($i = 0; $i -lt $len; $i++) {
        $ch = $Text[$i]
        if ($inQuote) {
            if ($ch -eq [char]'\' -and ($i + 1) -lt $len -and ($Text[$i + 1] -eq $quoteChar -or $Text[$i + 1] -eq [char]'\')) {
                if ($quoteChar -eq [char]'"') {
                    $i++
                    $null = $sb.Append($Text[$i])
                    continue
                }
            }
            if ($ch -eq $quoteChar) {
                $inQuote = $false
            } else {
                $null = $sb.Append($ch)
            }
        } else {
            if ([char]::IsWhiteSpace($ch)) {
                if ($tokenStarted) {
                    $result.Add($sb.ToString())
                    $null = $sb.Clear()
                    $tokenStarted = $false
                }
            } elseif ($ch -eq [char]'"' -or $ch -eq [char]"'") {
                $inQuote = $true
                $quoteChar = $ch
                $tokenStarted = $true
            } else {
                $tokenStarted = $true
                $null = $sb.Append($ch)
            }
        }
    }
    if ($tokenStarted) {
        $result.Add($sb.ToString())
    }
    foreach ($item in $result) {
        $item
    }
}

function ConvertTo-RelativeSlashPath {
    param([string]$BaseDir, [string]$TargetDir)
    $baseNorm = (Normalize-Root $BaseDir)
    $targetNorm = (Normalize-Root $TargetDir)
    if ([string]::Equals($baseNorm, $targetNorm, [StringComparison]::OrdinalIgnoreCase)) {
        return '.'
    }
    $prefix = $baseNorm + '\'
    if ($targetNorm.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
        return ($targetNorm.Substring($prefix.Length) -replace '\\', '/')
    }
    return '.'
}

function Find-ModuleInfo {
    param([string]$RootNorm, [string]$SourceFile)
    $dir = Split-Path -Parent $SourceFile
    while (-not [string]::IsNullOrEmpty($dir)) {
        $dirNorm = Normalize-Root $dir
        $pom = Join-Path $dirNorm 'pom.xml'
        $gradle = Join-Path $dirNorm 'build.gradle'
        $gradleKts = Join-Path $dirNorm 'build.gradle.kts'
        if (Test-Path -LiteralPath $pom -PathType Leaf) {
            return @{
                buildTool = 'maven'
                moduleDir = $dirNorm
                moduleRel = ConvertTo-RelativeSlashPath -BaseDir $RootNorm -TargetDir $dirNorm
            }
        }
        if ((Test-Path -LiteralPath $gradle -PathType Leaf) -or (Test-Path -LiteralPath $gradleKts -PathType Leaf)) {
            return @{
                buildTool = 'gradle'
                moduleDir = $dirNorm
                moduleRel = ConvertTo-RelativeSlashPath -BaseDir $RootNorm -TargetDir $dirNorm
            }
        }
        if ([string]::Equals($dirNorm, $RootNorm, [StringComparison]::OrdinalIgnoreCase)) {
            break
        }
        $parent = Split-Path -Parent $dirNorm
        if ([string]::IsNullOrEmpty($parent) -or [string]::Equals($parent, $dirNorm, [StringComparison]::OrdinalIgnoreCase)) {
            break
        }
        $dir = $parent
    }
    if (Test-Path -LiteralPath (Join-Path $RootNorm 'pom.xml') -PathType Leaf) {
        return @{ buildTool = 'maven'; moduleDir = $RootNorm; moduleRel = '.' }
    }
    if ((Test-Path -LiteralPath (Join-Path $RootNorm 'build.gradle') -PathType Leaf) -or
        (Test-Path -LiteralPath (Join-Path $RootNorm 'build.gradle.kts') -PathType Leaf) -or
        (Test-Path -LiteralPath (Join-Path $RootNorm 'settings.gradle') -PathType Leaf) -or
        (Test-Path -LiteralPath (Join-Path $RootNorm 'settings.gradle.kts') -PathType Leaf)) {
        return @{ buildTool = 'gradle'; moduleDir = $RootNorm; moduleRel = '.' }
    }
    return $null
}

function Parse-SourceEntry {
    param([string]$FilePath, [string]$RootNorm, [bool]$RequireSpringAnnotation)
    if (-not (Test-Path -LiteralPath $FilePath -PathType Leaf)) {
        return $null
    }
    $ext = [IO.Path]::GetExtension($FilePath).ToLowerInvariant()
    if ($ext -ne '.java' -and $ext -ne '.kt') {
        return $null
    }
    try {
        $text = [IO.File]::ReadAllText($FilePath, [Text.Encoding]::UTF8)
    } catch {
        return $null
    }
    # Strip block and line comments cheaply to reduce false positives in comments.
    $clean = [regex]::Replace($text, '/\*[\s\S]*?\*/', '')
    $clean = [regex]::Replace($clean, '//[^\r\n]*', '')

    $hasAnnotation = $clean -match '@SpringBootApplication\b'
    $isKotlin = ($ext -eq '.kt')
    $hasMain = if ($isKotlin) {
        $clean -match '\bfun\s+main\s*\('
    } else {
        $clean -match '\bstatic\s+void\s+main\s*\('
    }
    if ($RequireSpringAnnotation -and -not ($hasAnnotation -and $hasMain)) {
        return $null
    }
    if (-not $RequireSpringAnnotation -and -not $hasMain) {
        return $null
    }

    $pkg = ''
    $pkgMatch = [regex]::Match($clean, '(?m)^\s*package\s+([A-Za-z_][A-Za-z0-9_.]*)\s*;?')
    if ($pkgMatch.Success) {
        $pkg = $pkgMatch.Groups[1].Value
    }

    $stem = [IO.Path]::GetFileNameWithoutExtension($FilePath)
    $className = $stem
    if ($isKotlin) {
        # For Kotlin, top-level fun main() compiles to <FileStem>Kt unless inside a companion object.
        $companionMain = $clean -match '\bcompanion\s+object[\s\S]*?\bfun\s+main\s*\('
        if ($companionMain) {
            $classMatch = [regex]::Match($clean, '@SpringBootApplication\b[\s\S]{0,400}?\b(?:class|object)\s+([A-Za-z_][A-Za-z0-9_]*)')
            if ($classMatch.Success) {
                $className = $classMatch.Groups[1].Value
            }
        } else {
            $className = $stem + 'Kt'
        }
    } else {
        $classMatch = [regex]::Match($clean, '@SpringBootApplication\b[\s\S]{0,400}?\bclass\s+([A-Za-z_][A-Za-z0-9_]*)')
        if ($classMatch.Success) {
            $className = $classMatch.Groups[1].Value
        } else {
            $pubMatch = [regex]::Match($clean, '\bpublic\s+(?:final\s+)?class\s+([A-Za-z_][A-Za-z0-9_]*)')
            if ($pubMatch.Success) {
                $className = $pubMatch.Groups[1].Value
            }
        }
    }

    $mod = Find-ModuleInfo -RootNorm $RootNorm -SourceFile $FilePath
    if ($null -eq $mod) {
        return $null
    }
    $fqcn = if ($pkg) { "$pkg.$className" } else { $className }
    $value = "$($mod.buildTool)|$($mod.moduleRel)|$fqcn"
    $label = if ($mod.moduleRel -eq '.') {
        if ($pkg) { "$className ($pkg)" } else { $className }
    } else {
        if ($pkg) { "$($mod.moduleRel) — $className ($pkg)" } else { "$($mod.moduleRel) — $className" }
    }
    return [pscustomobject]@{
        Value     = $value
        Label     = $label
        BuildTool = $mod.buildTool
        ModuleRel = $mod.moduleRel
        ModuleDir = $mod.moduleDir
        Fqcn      = $fqcn
        FilePath  = (Normalize-Root $FilePath)
    }
}

function New-AppObject {
    param(
        [string]$BuildTool,
        [string]$ModuleRel,
        [string]$ModuleDir,
        [string]$Fqcn,
        [string]$FilePath = ''
    )
    $lastDot = $Fqcn.LastIndexOf('.')
    if ($lastDot -gt 0) {
        $pkg = $Fqcn.Substring(0, $lastDot)
        $simple = $Fqcn.Substring($lastDot + 1)
    } else {
        $pkg = ''
        $simple = $Fqcn
    }
    $value = "$BuildTool|$ModuleRel|$Fqcn"
    $label = if ($ModuleRel -eq '.') {
        if ($pkg) { "$simple ($pkg)" } else { $simple }
    } else {
        if ($pkg) { "$ModuleRel — $simple ($pkg)" } else { "$ModuleRel — $simple" }
    }
    return [pscustomobject]@{
        Value     = $value
        Label     = $label
        BuildTool = $BuildTool
        ModuleRel = $ModuleRel
        ModuleDir = (Normalize-Root $ModuleDir)
        Fqcn      = $Fqcn
        FilePath  = if ($FilePath) { (Normalize-Root $FilePath) } else { '' }
    }
}

function Parse-PomMainClasses {
    param([string]$PomPath, [string]$RootNorm)
    try {
        $raw = [IO.File]::ReadAllText($PomPath, [Text.Encoding]::UTF8)
    } catch {
        return
    }
    $clean = [regex]::Replace($raw, '<!--[\s\S]*?-->', '')
    $dirNorm = Normalize-Root (Split-Path -Parent $PomPath)
    $moduleRel = ConvertTo-RelativeSlashPath -BaseDir $RootNorm -TargetDir $dirNorm

    $foundClasses = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::Ordinal)
    foreach ($pluginMatch in [regex]::Matches($clean, '(?s)<plugin\b[^>]*>([\s\S]*?)</plugin>')) {
        $block = $pluginMatch.Groups[1].Value
        if ($block -match '<artifactId>\s*spring-boot-maven-plugin\s*</artifactId>') {
            $mcMatch = [regex]::Match($block, '<mainClass>\s*([A-Za-z_][A-Za-z0-9_.]*)\s*</mainClass>')
            if ($mcMatch.Success) {
                $cls = $mcMatch.Groups[1].Value.Trim()
                if ($cls -and -not $cls.Contains('${') -and $foundClasses.Add($cls)) {
                    New-AppObject -BuildTool 'maven' -ModuleRel $moduleRel -ModuleDir $dirNorm -Fqcn $cls
                }
            }
        }
    }
    foreach ($scMatch in [regex]::Matches($clean, '<start-class>\s*([A-Za-z_][A-Za-z0-9_.]*)\s*</start-class>')) {
        $cls = $scMatch.Groups[1].Value.Trim()
        if ($cls -and -not $cls.Contains('${') -and $foundClasses.Add($cls)) {
            New-AppObject -BuildTool 'maven' -ModuleRel $moduleRel -ModuleDir $dirNorm -Fqcn $cls
        }
    }
}

function Parse-GradleMainClasses {
    param([string]$GradlePath, [string]$RootNorm)
    try {
        $raw = [IO.File]::ReadAllText($GradlePath, [Text.Encoding]::UTF8)
    } catch {
        return
    }
    $clean = [regex]::Replace($raw, '/\*[\s\S]*?\*/', '')
    $clean = [regex]::Replace($clean, '//[^\r\n]*', '')
    $dirNorm = Normalize-Root (Split-Path -Parent $GradlePath)
    $moduleRel = ConvertTo-RelativeSlashPath -BaseDir $RootNorm -TargetDir $dirNorm

    $foundClasses = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::Ordinal)
    foreach ($sbMatch in [regex]::Matches($clean, '(?s)\bspringBoot\s*\{[\s\S]*?\}')) {
        $block = $sbMatch.Value
        foreach ($mcMatch in [regex]::Matches($block, 'mainClass(?:\.set\s*\(\s*["'']([A-Za-z_][A-Za-z0-9_.]*)["'']\s*\)|\s*=\s*["'']([A-Za-z_][A-Za-z0-9_.]*)["''])')) {
            $cls = if ($mcMatch.Groups[1].Success) { $mcMatch.Groups[1].Value } else { $mcMatch.Groups[2].Value }
            $cls = $cls.Trim()
            if ($cls -and $foundClasses.Add($cls)) {
                New-AppObject -BuildTool 'gradle' -ModuleRel $moduleRel -ModuleDir $dirNorm -Fqcn $cls
            }
        }
    }
}

function Discover-SpringBootApps {
    param([string]$RootNorm)
    $skipDirs = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    foreach ($name in @('.git', '.idea', '.vscode', '.winc', '.gradle', '.mvn', 'target', 'build', 'out', 'dist', 'node_modules', 'bin', 'logs', 'docs', 'static', 'public')) {
        $null = $skipDirs.Add($name)
    }
    $stack = New-Object 'System.Collections.Generic.Stack[string]'
    $stack.Push($RootNorm)
    $byValue = @{}

    while ($stack.Count -gt 0) {
        $dir = $stack.Pop()
        $dirName = [IO.Path]::GetFileName($dir)

        $pomFile = Join-Path $dir 'pom.xml'
        if (Test-Path -LiteralPath $pomFile -PathType Leaf) {
            foreach ($entry in @(Parse-PomMainClasses -PomPath $pomFile -RootNorm $RootNorm)) {
                if ($null -ne $entry -and -not $byValue.ContainsKey($entry.Value)) {
                    $byValue[$entry.Value] = $entry
                }
            }
        }
        foreach ($gf in @('build.gradle', 'build.gradle.kts')) {
            $gradleFile = Join-Path $dir $gf
            if (Test-Path -LiteralPath $gradleFile -PathType Leaf) {
                foreach ($entry in @(Parse-GradleMainClasses -GradlePath $gradleFile -RootNorm $RootNorm)) {
                    if ($null -ne $entry -and -not $byValue.ContainsKey($entry.Value)) {
                        $byValue[$entry.Value] = $entry
                    }
                }
            }
        }

        $subDirs = @()
        try {
            $subDirs = [IO.Directory]::EnumerateDirectories($dir)
        } catch {
            continue
        }
        foreach ($sub in $subDirs) {
            $name = [IO.Path]::GetFileName($sub)
            if ($skipDirs.Contains($name)) { continue }
            if ($name.Equals('test', [StringComparison]::OrdinalIgnoreCase) -and $dirName.Equals('src', [StringComparison]::OrdinalIgnoreCase)) { continue }
            $stack.Push($sub)
        }
        foreach ($pattern in @('*.java', '*.kt')) {
            $files = @()
            try {
                $files = [IO.Directory]::EnumerateFiles($dir, $pattern)
            } catch {
                continue
            }
            foreach ($file in $files) {
                $entry = Parse-SourceEntry -FilePath $file -RootNorm $RootNorm -RequireSpringAnnotation $true
                if ($null -ne $entry) {
                    if (-not $byValue.ContainsKey($entry.Value) -or -not $byValue[$entry.Value].FilePath) {
                        $byValue[$entry.Value] = $entry
                    }
                }
            }
        }
    }
    foreach ($item in ($byValue.Values | Sort-Object -Property Value)) {
        $item
    }
}

function Find-AppForFile {
    param([object[]]$Apps, [string]$CurrentFileNorm)
    if (-not $CurrentFileNorm -or $null -eq $Apps -or $Apps.Count -eq 0) {
        return $null
    }
    # 1. Exact main source file match.
    foreach ($a in $Apps) {
        if ($a.FilePath -and [string]::Equals($a.FilePath, $CurrentFileNorm, [StringComparison]::OrdinalIgnoreCase)) {
            return $a
        }
    }
    # 2. Deepest specific module directory containing the active file (prefer non-root modules).
    $best = $null
    $bestLen = -1
    foreach ($a in $Apps) {
        if ($a.ModuleRel -eq '.') { continue }
        $prefix = $a.ModuleDir.TrimEnd('\', '/') + '\'
        if ($CurrentFileNorm.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase) -and $a.ModuleDir.Length -gt $bestLen) {
            $best = $a
            $bestLen = $a.ModuleDir.Length
        }
    }
    if ($null -ne $best) { return $best }
    return $null
}

function Resolve-WorkDir {
    param([string]$RootNorm, [string]$DefaultDir, [string]$ConfiguredWorkDir)
    if ([string]::IsNullOrWhiteSpace($ConfiguredWorkDir)) {
        return $DefaultDir
    }
    $wd = $ConfiguredWorkDir.Trim()
    if ([IO.Path]::IsPathRooted($wd)) {
        return (Normalize-Root $wd)
    }
    return (Normalize-Root (Join-Path $RootNorm ($wd -replace '/', '\')))
}

function Parse-AppDescriptor {
    param([string]$Spec, [string]$RootNorm)
    if ([string]::IsNullOrWhiteSpace($Spec)) { return $null }
    $parts = $Spec.Trim() -split '\|', 3
    if ($parts.Count -ne 3) { return $null }
    $buildTool = $parts[0].Trim().ToLowerInvariant()
    $moduleRel = ($parts[1].Trim() -replace '\\', '/').Trim('/')
    if ([string]::IsNullOrEmpty($moduleRel)) { $moduleRel = '.' }
    $fqcn = $parts[2].Trim()
    if (($buildTool -ne 'maven' -and $buildTool -ne 'gradle') -or [string]::IsNullOrEmpty($fqcn)) {
        return $null
    }
    $moduleDir = if ($moduleRel -eq '.') {
        $RootNorm
    } else {
        Join-Path $RootNorm ($moduleRel -replace '/', '\')
    }
    if (-not (Test-Path -LiteralPath $moduleDir -PathType Container)) {
        return $null
    }
    return [pscustomobject]@{
        Value     = "$buildTool|$moduleRel|$fqcn"
        Label     = if ($moduleRel -eq '.') { $fqcn } else { "$moduleRel — $fqcn" }
        BuildTool = $buildTool
        ModuleRel = $moduleRel
        ModuleDir = (Normalize-Root $moduleDir)
        Fqcn      = $fqcn
    }
}

function Resolve-JavaExe {
    param([string]$ConfiguredHome)
    $homeDir = if (-not [string]::IsNullOrWhiteSpace($ConfiguredHome)) {
        $ConfiguredHome.Trim()
    } elseif (-not [string]::IsNullOrWhiteSpace($env:JAVA_HOME)) {
        $env:JAVA_HOME.Trim()
    } else {
        ''
    }
    if ($homeDir) {
        $candidate = Join-Path (Join-Path $homeDir 'bin') 'java.exe'
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            return $candidate
        }
        Fail "JAVA_HOME 无效，未找到 java.exe：$candidate" 2
    }
    $cmd = Get-Command 'java.exe' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd) { return $cmd.Source }
    Fail '未找到 java.exe。请在插件设置中填写 JAVA_HOME 或将 JDK 的 bin 目录加入 PATH。' 2
}

function Resolve-MavenExe {
    param([string]$RootNorm, [bool]$UseWrapper, [string]$Preference)
    if ($UseWrapper) {
        $wrapper = Join-Path $RootNorm 'mvnw.cmd'
        if (Test-Path -LiteralPath $wrapper -PathType Leaf) {
            return $wrapper
        }
    }
    if ($Preference -eq 'mvnd' -or $Preference -eq 'auto') {
        $mvnd = Get-Command 'mvnd.cmd' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if (-not $mvnd) {
            $mvnd = Get-Command 'mvnd.exe' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        }
        if ($mvnd) { return $mvnd.Source }
        if ($Preference -eq 'mvnd') {
            Fail '插件设置指定使用 mvnd，但 PATH 中未找到 mvnd。' 2
        }
    }
    $mvn = Get-Command 'mvn.cmd' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $mvn) {
        $mvn = Get-Command 'mvn' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    }
    if ($mvn) { return $mvn.Source }
    Fail '未找到 mvn / mvn.cmd。请安装 Maven 并加入 PATH，或在项目根目录提供 mvnw.cmd。' 2
}

function Resolve-GradleExe {
    param([string]$RootNorm, [bool]$UseWrapper)
    if ($UseWrapper) {
        $wrapper = Join-Path $RootNorm 'gradlew.bat'
        if (Test-Path -LiteralPath $wrapper -PathType Leaf) {
            return $wrapper
        }
    }
    $gradle = Get-Command 'gradle.bat' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $gradle) {
        $gradle = Get-Command 'gradle' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    }
    if ($gradle) { return $gradle.Source }
    Fail '未找到 gradle / gradle.bat。请安装 Gradle 并加入 PATH，或在项目根目录提供 gradlew.bat。' 2
}

function Test-PomNewerThanClasspath {
    param([string]$RootNorm, [string]$ClasspathFile)
    if (-not (Test-Path -LiteralPath $ClasspathFile -PathType Leaf)) {
        return $true
    }
    $cpTime = (Get-Item -LiteralPath $ClasspathFile).LastWriteTimeUtc
    $skip = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    foreach ($n in @('.git', 'target', 'build', 'node_modules', '.idea', '.vscode', '.winc', 'out', 'dist')) {
        $null = $skip.Add($n)
    }
    $stack = New-Object 'System.Collections.Generic.Stack[string]'
    $stack.Push($RootNorm)
    while ($stack.Count -gt 0) {
        $dir = $stack.Pop()
        $pom = Join-Path $dir 'pom.xml'
        if (Test-Path -LiteralPath $pom -PathType Leaf) {
            if ((Get-Item -LiteralPath $pom).LastWriteTimeUtc -gt $cpTime) {
                return $true
            }
        }
        try {
            foreach ($sub in [IO.Directory]::EnumerateDirectories($dir)) {
                $name = [IO.Path]::GetFileName($sub)
                if (-not $skip.Contains($name)) {
                    $stack.Push($sub)
                }
            }
        } catch {
        }
    }
    return $false
}

function Test-HasSystemScopePom {
    param([string]$RootNorm)
    $skip = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    foreach ($n in @('.git', 'target', 'build', 'node_modules', '.idea', '.vscode', '.winc', 'out', 'dist')) {
        $null = $skip.Add($n)
    }
    $stack = New-Object 'System.Collections.Generic.Stack[string]'
    $stack.Push($RootNorm)
    while ($stack.Count -gt 0) {
        $dir = $stack.Pop()
        $pom = Join-Path $dir 'pom.xml'
        if (Test-Path -LiteralPath $pom -PathType Leaf) {
            try {
                $text = [IO.File]::ReadAllText($pom, [Text.Encoding]::UTF8)
                if ($text -match '(?s)<scope>\s*system\s*</scope>') {
                    return $true
                }
            } catch {
            }
        }
        try {
            foreach ($sub in [IO.Directory]::EnumerateDirectories($dir)) {
                $name = [IO.Path]::GetFileName($sub)
                if (-not $skip.Contains($name)) {
                    $stack.Push($sub)
                }
            }
        } catch {
        }
    }
    return $false
}

function Join-ClasspathEntries {
    param([string[]]$Parts)
    $seen = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    $items = New-Object System.Collections.Generic.List[string]
    foreach ($part in $Parts) {
        if ([string]::IsNullOrWhiteSpace($part)) { continue }
        foreach ($entry in ($part -split ';')) {
            $trimmed = $entry.Trim()
            if ($trimmed -and $seen.Add($trimmed)) {
                $items.Add($trimmed)
            }
        }
    }
    return ($items.ToArray() -join ';')
}

function ConvertTo-JavaArgString {
    param([string]$Value)
    $escaped = $Value.Replace('\', '\\').Replace('"', '\"').Replace("`r", '\r').Replace("`n", '\n').Replace("`t", '\t')
    return '"' + $escaped + '"'
}

function ConvertTo-GroovyString {
    param([string]$Value)
    $escaped = $Value.Replace('\', '\\').Replace("'", "\'")
    return "'" + $escaped + "'"
}

function Format-CommandPreview {
    param([string]$Exe, [string[]]$ArgsList)
    $parts = @($Exe)
    foreach ($a in $ArgsList) {
        if ($a -match '\s|"') {
            $parts += ('"' + $a.Replace('"', '\"') + '"')
        } else {
            $parts += $a
        }
    }
    return ($parts -join ' ')
}

function ConvertTo-Bool {
    param([string]$Value, [bool]$DefaultValue = $false)
    if ([string]::IsNullOrWhiteSpace($Value)) { return $DefaultValue }
    return ($Value.Trim().Equals('true', [StringComparison]::OrdinalIgnoreCase) -or $Value.Trim() -eq '1')
}

$RootNorm = Normalize-Root $ProjectRoot
if (-not (Test-Path -LiteralPath $RootNorm -PathType Container)) {
    Fail "项目目录不存在：$RootNorm" 2
}

if ($Action -eq 'discover') {
    $apps = @(Discover-SpringBootApps -RootNorm $RootNorm)
    foreach ($app in $apps) {
        [Console]::WriteLine("$($app.Value)`t$($app.Label)")
    }
    exit 0
}

$EnvApp = if ($null -ne $env:SB_APP) { $env:SB_APP.Trim() } else { '' }
$EnvProfiles = if ($null -ne $env:SB_PROFILES) { $env:SB_PROFILES.Trim() } else { '' }
$EnvBuildProfiles = if ($null -ne $env:SB_BUILD_PROFILES) { $env:SB_BUILD_PROFILES.Trim() } else { '' }
$EnvJvmArgs = if ($null -ne $env:SB_JVM_ARGS) { $env:SB_JVM_ARGS.Trim() } else { '' }
$EnvAppArgs = if ($null -ne $env:SB_APP_ARGS) { $env:SB_APP_ARGS.Trim() } else { '' }
$EnvWorkDir = if ($null -ne $env:SB_WORK_DIR) { $env:SB_WORK_DIR.Trim() } else { '' }
$LaunchMode = if (-not [string]::IsNullOrWhiteSpace($env:SB_LAUNCH_MODE)) { $env:SB_LAUNCH_MODE.Trim() } else { 'direct' }
$UseWrapper = ConvertTo-Bool -Value $env:SB_USE_WRAPPER -DefaultValue $true
$MavenPref = if (-not [string]::IsNullOrWhiteSpace($env:SB_MAVEN_CMD)) { $env:SB_MAVEN_CMD.Trim().ToLowerInvariant() } else { 'auto' }
$DebugPort = 5005
if (-not [string]::IsNullOrWhiteSpace($env:SB_DEBUG_PORT)) {
    $parsedPort = 0
    if ([int]::TryParse($env:SB_DEBUG_PORT.Trim(), [ref]$parsedPort) -and $parsedPort -ge 1024 -and $parsedPort -le 65535) {
        $DebugPort = $parsedPort
    } else {
        Fail "JDWP 调试端口无效：$($env:SB_DEBUG_PORT)（需在 1024-65535 之间）" 2
    }
}
$DebugSuspend = ConvertTo-Bool -Value $env:SB_DEBUG_SUSPEND -DefaultValue $false
$ConfiguredJavaHome = if ($null -ne $env:SB_JAVA_HOME) { $env:SB_JAVA_HOME.Trim() } else { '' }
$CurrentFile = if ($null -ne $env:SB_FILE) { $env:SB_FILE.Trim() } else { '' }

if ($Action -eq 'save-config') {
    Save-ProjectAppConfig -RootKey $RootNorm -App $EnvApp -Profiles $EnvProfiles -BuildProfiles $EnvBuildProfiles -JvmArgs $EnvJvmArgs -AppArgs $EnvAppArgs -WorkDir $EnvWorkDir
    $summary = if ($EnvApp) { $EnvApp } else { '自动匹配' }
    if ($EnvProfiles) { $summary += " | profile: $EnvProfiles" }
    if ($EnvWorkDir) { $summary += " | cwd: $EnvWorkDir" }
    Write-Output "已保存项目启动配置：$summary"
    exit 0
}

$ProjectEntry = Get-ProjectEntry -RootKey $RootNorm
$Target = $null
if ($Action -eq 'run-file' -or $Action -eq 'debug-file') {
    if (-not $CurrentFile) {
        Fail '未传入当前文件路径（SB_FILE 为空）。' 2
    }
    $Target = Parse-SourceEntry -FilePath $CurrentFile -RootNorm $RootNorm -RequireSpringAnnotation $false
    if ($null -eq $Target) {
        Fail "当前文件不是有效的 Java/Kotlin main 类，或所在目录向上未找到 pom.xml / build.gradle：$CurrentFile" 2
    }
} elseif ($FromDialog -or $EnvApp) {
    if ($EnvApp) {
        $Target = Parse-AppDescriptor -Spec $EnvApp -RootNorm $RootNorm
        if ($null -eq $Target) {
            Fail "所选启动入口无效或模块目录不存在：$EnvApp" 2
        }
    }
    if ($null -eq $Target) {
        $apps = @(Discover-SpringBootApps -RootNorm $RootNorm)
        if ($apps.Count -eq 0) {
            Fail "未在项目中扫描到 Spring Boot 入口（@SpringBootApplication 或 pom.xml/build.gradle mainClass）。可打开目标主类并右键运行：$RootNorm" 2
        } elseif ($apps.Count -eq 1) {
            $Target = $apps[0]
        } else {
            if ($CurrentFile) {
                $Target = Find-AppForFile -Apps $apps -CurrentFileNorm (Normalize-Root $CurrentFile)
            }
            if ($null -eq $Target) {
                $lines = @('扫描到多个 Spring Boot 入口，请在「Spring Boot 配置」下拉框中明确选择：')
                foreach ($a in $apps) { $lines += "  - $($a.Label) [$($a.Value)]" }
                Fail ($lines -join [Environment]::NewLine) 2
            }
        }
    }
} else {
    # Smart module-aware 1-click target selection for toolbar/folder/shortcut commands.
    $apps = @(Discover-SpringBootApps -RootNorm $RootNorm)
    if ($CurrentFile) {
        $Target = Find-AppForFile -Apps $apps -CurrentFileNorm (Normalize-Root $CurrentFile)
    }
    if ($null -eq $Target -and $ProjectEntry.ContainsKey('defaultApp') -and $ProjectEntry['defaultApp']) {
        $savedDefault = [string]$ProjectEntry['defaultApp']
        $Target = Parse-AppDescriptor -Spec $savedDefault -RootNorm $RootNorm
        if ($null -eq $Target) {
            Write-Warning "已保存的默认启动入口无效或模块已移动（$savedDefault），改为自动扫描。"
        }
    }
    if ($null -eq $Target) {
        if ($apps.Count -eq 0) {
            Fail "未在项目中扫描到 Spring Boot 入口（@SpringBootApplication 或 pom.xml/build.gradle mainClass）。可打开目标主类并右键运行：$RootNorm" 2
        } elseif ($apps.Count -eq 1) {
            $Target = $apps[0]
        } else {
            $lines = @('扫描到多个 Spring Boot 入口，请打开目标模块下的任意文件再点击启动，或点击「Spring Boot 配置」选择默认入口：')
            foreach ($a in $apps) {
                $lines += "  - $($a.Label) [$($a.Value)]"
            }
            Fail ($lines -join [Environment]::NewLine) 2
        }
    }
}

$SavedCfg = Get-AppSavedConfig -ProjectEntry $ProjectEntry -AppKey $Target.Value
if ($FromDialog) {
    $saveAppKey = if ($EnvApp) { $EnvApp } else { $Target.Value }
    Save-ProjectAppConfig -RootKey $RootNorm -App $saveAppKey -Profiles $EnvProfiles -BuildProfiles $EnvBuildProfiles -JvmArgs $EnvJvmArgs -AppArgs $EnvAppArgs -WorkDir $EnvWorkDir
    $Profiles = $EnvProfiles
    $BuildProfiles = $EnvBuildProfiles
    $JvmArgsText = $EnvJvmArgs
    $AppArgsText = $EnvAppArgs
    $WorkDirText = $EnvWorkDir
} else {
    $Profiles = if ($EnvProfiles) { $EnvProfiles } elseif ($SavedCfg.ContainsKey('profiles')) { [string]$SavedCfg['profiles'] } else { '' }
    $BuildProfiles = if ($EnvBuildProfiles) { $EnvBuildProfiles } elseif ($SavedCfg.ContainsKey('buildProfiles')) { [string]$SavedCfg['buildProfiles'] } else { '' }
    $JvmArgsText = if ($EnvJvmArgs) { $EnvJvmArgs } elseif ($SavedCfg.ContainsKey('jvmArgs')) { [string]$SavedCfg['jvmArgs'] } else { '' }
    $AppArgsText = if ($EnvAppArgs) { $EnvAppArgs } elseif ($SavedCfg.ContainsKey('appArgs')) { [string]$SavedCfg['appArgs'] } else { '' }
    $WorkDirText = if ($EnvWorkDir) { $EnvWorkDir } elseif ($SavedCfg.ContainsKey('workDir')) { [string]$SavedCfg['workDir'] } else { '' }
}

$RunWorkDir = Resolve-WorkDir -RootNorm $RootNorm -DefaultDir $Target.ModuleDir -ConfiguredWorkDir $WorkDirText
if (-not $DryRun -and -not (Test-Path -LiteralPath $RunWorkDir -PathType Container)) {
    Fail "启动工作目录不存在：$RunWorkDir" 2
}

$IsDebug = ($Action -eq 'debug' -or $Action -eq 'debug-file')
$SuspendFlag = if ($DebugSuspend) { 'y' } else { 'n' }
$JdwpArg = "-agentlib:jdwp=transport=dt_socket,server=y,suspend=$SuspendFlag,address=127.0.0.1:$DebugPort"
$JvmArgsList = [string[]]@(Split-CommandArgs -Text $JvmArgsText)
$AppArgsList = [string[]]@(Split-CommandArgs -Text $AppArgsText)

$Banner = "[Spring Boot] $($Target.BuildTool) | module: $($Target.ModuleRel) | main: $($Target.Fqcn)"
if ($Profiles) { $Banner += " | profile: $Profiles" }
if ($IsDebug) { $Banner += " | debug: 127.0.0.1:$DebugPort (suspend=$SuspendFlag)" }
Write-Output $Banner

if ($Action -eq 'compile-reload') {
    if ($Target.BuildTool -eq 'maven') {
        $mvn = Resolve-MavenExe -RootNorm $RootNorm -UseWrapper $UseWrapper -Preference $MavenPref
        $mvnArgs = @()
        if ($Target.ModuleRel -ne '.') {
            $mvnArgs += @('-pl', $Target.ModuleRel, '-am')
        }
        $mvnArgs += @('compile', '-DskipTests')
        if ($BuildProfiles) { $mvnArgs += "-P$BuildProfiles" }
        if ($DryRun) {
            Write-Output "[DryRun] CWD: $RootNorm"
            Write-Output ("[DryRun] CMD: " + (Format-CommandPreview -Exe $mvn -ArgsList $mvnArgs))
            exit 0
        }
        Push-Location -LiteralPath $RootNorm
        try {
            & $mvn @mvnArgs
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        } finally {
            Pop-Location
        }
        Write-Output "增量编译完成：$($Target.ModuleRel)"
        exit 0
    } else {
        $gradle = Resolve-GradleExe -RootNorm $RootNorm -UseWrapper $UseWrapper
        $task = if ($Target.ModuleRel -eq '.') {
            'classes'
        } else {
            ':' + ($Target.ModuleRel -replace '/', ':') + ':classes'
        }
        $gradleArgs = @($task)
        if ($DryRun) {
            Write-Output "[DryRun] CWD: $RootNorm"
            Write-Output ("[DryRun] CMD: " + (Format-CommandPreview -Exe $gradle -ArgsList $gradleArgs))
            exit 0
        }
        Push-Location -LiteralPath $RootNorm
        try {
            & $gradle @gradleArgs
            if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        } finally {
            Pop-Location
        }
        Write-Output "Gradle 增量编译完成：$task"
        exit 0
    }
}

if ($Target.BuildTool -eq 'maven') {
    if ($LaunchMode -eq 'buildTool' -and $Action -ne 'reuse') {
        $mvn = Resolve-MavenExe -RootNorm $RootNorm -UseWrapper $UseWrapper -Preference $MavenPref
        $mvnArgs = @(
            'spring-boot:run',
            '-DskipTests',
            "-Dspring-boot.run.main-class=$($Target.Fqcn)"
        )
        if ($Profiles) {
            $mvnArgs += "-Dspring-boot.run.profiles=$Profiles"
        }
        $allJvm = @()
        if ($IsDebug) { $allJvm += $JdwpArg }
        if ($JvmArgsList.Count -gt 0) { $allJvm += $JvmArgsList }
        if ($allJvm.Count -gt 0) {
            $mvnArgs += ('-Dspring-boot.run.jvmArguments=' + ($allJvm -join ' '))
        }
        if ($AppArgsList.Count -gt 0) {
            $mvnArgs += ('-Dspring-boot.run.arguments=' + ($AppArgsList -join ' '))
        }
        if ($BuildProfiles) {
            $mvnArgs += "-P$BuildProfiles"
        }
        if ($DryRun) {
            Write-Output "[DryRun] MODE: maven-buildTool"
            Write-Output "[DryRun] CWD: $RunWorkDir"
            Write-Output ("[DryRun] CMD: " + (Format-CommandPreview -Exe $mvn -ArgsList $mvnArgs))
            exit 0
        }
        Push-Location -LiteralPath $RunWorkDir
        try {
            & $mvn @mvnArgs
            exit $LASTEXITCODE
        } finally {
            Pop-Location
        }
    }

    # Direct mode (default) or reuse (no build).
    $java = Resolve-JavaExe -ConfiguredHome $ConfiguredJavaHome
    $classesDir = Join-Path $Target.ModuleDir 'target\classes'
    $cpFile = Join-Path $Target.ModuleDir 'target\winc-spring-boot-cp.txt'
    $sysCpFile = Join-Path $Target.ModuleDir 'target\winc-spring-boot-sys-cp.txt'
    $hasSystemScope = Test-HasSystemScopePom -RootNorm $RootNorm
    $mainClassRel = ($Target.Fqcn -replace '\.', '\') + '.class'
    $mainClassFile = Join-Path $classesDir $mainClassRel

    if ($Action -ne 'reuse') {
        $mvn = Resolve-MavenExe -RootNorm $RootNorm -UseWrapper $UseWrapper -Preference $MavenPref
        $needCp = Test-PomNewerThanClasspath -RootNorm $RootNorm -ClasspathFile $cpFile
        $needSysCp = $hasSystemScope -and (Test-PomNewerThanClasspath -RootNorm $RootNorm -ClasspathFile $sysCpFile)
        $mvnArgs = @()
        if ($Target.ModuleRel -ne '.') {
            $mvnArgs += @('-pl', $Target.ModuleRel, '-am')
        }
        $mvnArgs += 'compile'
        if ($needCp) {
            $mvnArgs += @(
                'org.apache.maven.plugins:maven-dependency-plugin:build-classpath',
                '-DincludeScope=runtime',
                '-Dmdep.outputFile=target/winc-spring-boot-cp.txt',
                '-Dmdep.regenerateFile=true',
                '-DoutputEncoding=UTF-8'
            )
        }
        if ($BuildProfiles) {
            $mvnArgs += "-P$BuildProfiles"
        }
        if ($DryRun) {
            Write-Output "[DryRun] MODE: maven-direct"
            Write-Output "[DryRun] REFRESH_CLASSPATH: $needCp"
            Write-Output "[DryRun] BUILD_CWD: $RootNorm"
            Write-Output ("[DryRun] BUILD_CMD: " + (Format-CommandPreview -Exe $mvn -ArgsList $mvnArgs))
        } else {
            Write-Output ("[Spring Boot] " + $(if ($needCp) { '编译并导出运行时 classpath...' } else { '增量编译（复用现有 classpath）...' }))
            Push-Location -LiteralPath $RootNorm
            try {
                & $mvn @mvnArgs
                if ($LASTEXITCODE -ne 0) {
                    Fail 'Maven 编译失败，已取消启动 Spring Boot。' $LASTEXITCODE
                }
            } finally {
                Pop-Location
            }
        }
        if ($needSysCp) {
            $sysMvnArgs = @()
            if ($Target.ModuleRel -ne '.') {
                $sysMvnArgs += @('-pl', $Target.ModuleRel, '-am')
            }
            $sysMvnArgs += @(
                'compile',
                'org.apache.maven.plugins:maven-dependency-plugin:build-classpath',
                '-DincludeScope=system',
                '-Dmdep.outputFile=target/winc-spring-boot-sys-cp.txt',
                '-Dmdep.regenerateFile=true',
                '-DoutputEncoding=UTF-8'
            )
            if ($BuildProfiles) {
                $sysMvnArgs += "-P$BuildProfiles"
            }
            if ($DryRun) {
                Write-Output "[DryRun] REFRESH_SYS_CLASSPATH: True"
                Write-Output ("[DryRun] SYS_BUILD_CMD: " + (Format-CommandPreview -Exe $mvn -ArgsList $sysMvnArgs))
            } else {
                Write-Output '[Spring Boot] 检测到 system 作用域依赖，导出 system classpath...'
                Push-Location -LiteralPath $RootNorm
                try {
                    & $mvn @sysMvnArgs
                    if ($LASTEXITCODE -ne 0) {
                        Fail 'Maven 导出 system 作用域依赖失败，已取消启动 Spring Boot。' $LASTEXITCODE
                    }
                } finally {
                    Pop-Location
                }
            }
        }
    } else {
        Write-Output '[Spring Boot] 快速重跑模式：跳过 Maven 编译，直接复用已有 class 和 classpath。'
    }

    $allJvm = @()
    if ($IsDebug) { $allJvm += $JdwpArg }
    if ($JvmArgsList.Count -gt 0) { $allJvm += $JvmArgsList }

    if ($DryRun) {
        Write-Output "[DryRun] RUN_CWD: $RunWorkDir"
        Write-Output "[DryRun] JAVA: $java"
        if ($Profiles) { Write-Output "[DryRun] ENV SPRING_PROFILES_ACTIVE=$Profiles" }
        Write-Output "[DryRun] CLASSPATH_FILE: $cpFile"
        if ($hasSystemScope) { Write-Output "[DryRun] SYS_CLASSPATH_FILE: $sysCpFile" }
        Write-Output ("[DryRun] RUN_CMD: " + (Format-CommandPreview -Exe $java -ArgsList ($allJvm + @($Target.Fqcn) + $AppArgsList)))
        exit 0
    }

    if (-not (Test-Path -LiteralPath $mainClassFile -PathType Leaf)) {
        Fail "未找到主类字节码：$mainClassFile。请先使用「Spring Boot：启动」完成一次编译。" 2
    }
    if (-not (Test-Path -LiteralPath $cpFile -PathType Leaf)) {
        Fail "未找到 runtime classpath 文件：$cpFile。请先使用「Spring Boot：启动」生成 classpath。" 2
    }
    if ($hasSystemScope -and $Action -eq 'reuse' -and -not (Test-Path -LiteralPath $sysCpFile -PathType Leaf)) {
        Fail "检测到项目含 system 作用域依赖，但未找到 $sysCpFile。请先点击一次「Spring Boot：启动」生成依赖列表。" 2
    }

    $deps = [IO.File]::ReadAllText($cpFile, [Text.Encoding]::UTF8).TrimEnd([char[]]@(13, 10))
    $sysDeps = if (Test-Path -LiteralPath $sysCpFile -PathType Leaf) {
        [IO.File]::ReadAllText($sysCpFile, [Text.Encoding]::UTF8).TrimEnd([char[]]@(13, 10))
    } else {
        ''
    }
    $classpath = Join-ClasspathEntries -Parts @($classesDir, $deps, $sysDeps)

    $prevProfile = $env:SPRING_PROFILES_ACTIVE
    $prevCp = $env:CLASSPATH
    $argFile = $null
    Push-Location -LiteralPath $RunWorkDir
    try {
        if ($Profiles) {
            $env:SPRING_PROFILES_ACTIVE = $Profiles
        }
        $javaArgs = @()
        if ($classpath.Length -ge 30000) {
            $targetDir = Join-Path $Target.ModuleDir 'target'
            if (-not (Test-Path -LiteralPath $targetDir -PathType Container)) {
                $null = New-Item -ItemType Directory -Force -Path $targetDir
            }
            $argFileRel = "target\winc-java-$PID.args"
            $argFile = Join-Path $Target.ModuleDir $argFileRel
            $content = "-classpath`n" + (ConvertTo-JavaArgString $classpath) + "`n"
            [IO.File]::WriteAllText($argFile, $content, [Text.Encoding]::Default)
            $javaArgs += "@$argFileRel"
        } else {
            $env:CLASSPATH = $classpath
        }
        $javaArgs += $allJvm
        $javaArgs += $Target.Fqcn
        if ($AppArgsList.Count -gt 0) {
            $javaArgs += $AppArgsList
        }
        if ($IsDebug) {
            Write-Output "[Spring Boot] JDWP 已就绪：请在调试器中连接 127.0.0.1:$DebugPort"
        }
        & $java @javaArgs
        exit $LASTEXITCODE
    } finally {
        Pop-Location
        if ($argFile -and (Test-Path -LiteralPath $argFile -PathType Leaf)) {
            Remove-Item -LiteralPath $argFile -Force -ErrorAction SilentlyContinue
        }
        if ($null -eq $prevCp) {
            Remove-Item Env:\CLASSPATH -ErrorAction SilentlyContinue
        } else {
            $env:CLASSPATH = $prevCp
        }
        if ($Profiles) {
            if ($null -eq $prevProfile) {
                Remove-Item Env:\SPRING_PROFILES_ACTIVE -ErrorAction SilentlyContinue
            } else {
                $env:SPRING_PROFILES_ACTIVE = $prevProfile
            }
        }
    }
} else {
    # Gradle project
    $gradle = Resolve-GradleExe -RootNorm $RootNorm -UseWrapper $UseWrapper
    $task = if ($Target.ModuleRel -eq '.') {
        'bootRun'
    } else {
        ':' + ($Target.ModuleRel -replace '/', ':') + ':bootRun'
    }
    $gradleArgs = @($task)
    $allJvm = @()
    if ($IsDebug) { $allJvm += $JdwpArg }
    if ($JvmArgsList.Count -gt 0) { $allJvm += $JvmArgsList }
    if ($AppArgsList.Count -gt 0) {
        $gradleArgs += ('--args=' + ($AppArgsList -join ' '))
    }

    $initScript = $null
    if ($allJvm.Count -gt 0 -or $WorkDirText) {
        $lines = @('allprojects {', "    tasks.matching { it.name == 'bootRun' }.configureEach {")
        if ($allJvm.Count -gt 0) {
            $groovyArgs = ($allJvm | ForEach-Object { ConvertTo-GroovyString $_ }) -join ', '
            $lines += "        jvmArgs($groovyArgs)"
        }
        if ($WorkDirText) {
            $groovyWd = ConvertTo-GroovyString $RunWorkDir
            $lines += "        workingDir = file($groovyWd)"
        }
        $lines += @('    }', '}')
        $initContent = ($lines -join "`n") + "`n"
        if (-not $DryRun) {
            $initScript = Join-Path ([IO.Path]::GetTempPath()) "winc-spring-boot-$PID.init.gradle"
            [IO.File]::WriteAllText($initScript, $initContent, $Utf8NoBom)
            $gradleArgs += @('--init-script', $initScript)
        }
    }

    if ($DryRun) {
        Write-Output "[DryRun] MODE: gradle-bootRun"
        Write-Output "[DryRun] CWD: $RootNorm"
        if ($WorkDirText) { Write-Output "[DryRun] BOOT_RUN_WORKDIR: $RunWorkDir" }
        if ($Profiles) { Write-Output "[DryRun] ENV SPRING_PROFILES_ACTIVE=$Profiles" }
        if ($allJvm.Count -gt 0) { Write-Output "[DryRun] INIT_SCRIPT_JVM_ARGS: $($allJvm -join ' ')" }
        Write-Output ("[DryRun] CMD: " + (Format-CommandPreview -Exe $gradle -ArgsList $gradleArgs))
        exit 0
    }

    $prevProfile = $env:SPRING_PROFILES_ACTIVE
    Push-Location -LiteralPath $RootNorm
    try {
        if ($Profiles) {
            $env:SPRING_PROFILES_ACTIVE = $Profiles
        }
        if ($IsDebug) {
            Write-Output "[Spring Boot] JDWP 已就绪：请在调试器中连接 127.0.0.1:$DebugPort"
        }
        & $gradle @gradleArgs
        exit $LASTEXITCODE
    } finally {
        Pop-Location
        if ($initScript -and (Test-Path -LiteralPath $initScript -PathType Leaf)) {
            Remove-Item -LiteralPath $initScript -Force -ErrorAction SilentlyContinue
        }
        if ($Profiles) {
            if ($null -eq $prevProfile) {
                Remove-Item Env:\SPRING_PROFILES_ACTIVE -ErrorAction SilentlyContinue
            } else {
                $env:SPRING_PROFILES_ACTIVE = $prevProfile
            }
        }
    }
}
