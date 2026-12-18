# Adapted from builder/Build-RdxUsbHelper.ps1 (Windows T400b and Linux T400).
# Go picks the Java sources, creates the isolated working directory and runs
# packaging and signing separately. Only fixed progress tokens go to stdout.
if ($PSVersionTable.PSVersion.Major -ne 7) { exit 7 }
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [Text.UTF8Encoding]::new($false)
$build = ConvertFrom-Json -InputObject ([Console]::In.ReadToEnd()) -AsHashtable

# e.g. javac regularly writes warnings to stderr on a successful build.
# Preserve the tester kit's exit-code check and suppress raw tool output.
function Invoke-Native([string]$operation, [int]$failure, [scriptblock]$command) {
    [Console]::Out.WriteLine($operation)
    $global:LASTEXITCODE = -1
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try { & $command *> $null } catch { exit $failure } finally { $ErrorActionPreference = $prev }
    if ($LASTEXITCODE -ne 0) { exit $failure }
}

# Values are passed to native tools as arguments, never parsed as script.
$exe = if ($IsWindows) { '.exe' } else { '' }
foreach ($name in 'javac', 'jar', 'java') {
    $path = $build[$name]
    if (![IO.Path]::IsPathFullyQualified($path) -or [IO.Path]::GetFileName($path) -ne "$name$exe") { exit 1 }
}
if (![IO.Path]::IsPathFullyQualified($build.d8) -or ![IO.Path]::IsPathFullyQualified($build.platform) -or
    $build.sourceOnly -isnot [bool] -or $build.sources -isnot [array] -or !$build.sources.Count) { exit 1 }
$allSources = [string[]]$build.sources
foreach ($path in $allSources) {
    if (![IO.Path]::IsPathFullyQualified($path) -or [IO.Path]::GetExtension($path) -cne '.java') { exit 1 }
}

# Keep source/target 7 and the original D8 settings for the Android 5.1 unit.
$android = $build.platform
$options = @(if ($build.sourceOnly) { '-proc:none' })
Invoke-Native 'javac' 10 {
    & $build.javac -encoding UTF-8 -source 7 -target 7 -nowarn -Xlint:-options `
        -bootclasspath $android -d classes @options @allSources
}
Invoke-Native 'jar' 11 {
    & $build.jar cf classes.jar -C classes .
}
Invoke-Native 'd8' 12 {
    & $build.java -cp $build.d8 com.android.tools.r8.D8 `
        --min-api 21 --lib $android --output dex classes.jar
}
[Console]::Out.WriteLine('done')
