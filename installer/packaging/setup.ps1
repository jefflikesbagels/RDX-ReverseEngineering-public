# Build-time helper for NSIS 3. No scripts ship in Hackura-Setup.exe.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Binary,
    [Parameter(Mandatory)][string]$Output,
    [Parameter(Mandatory)][ValidatePattern('^v?[0-9]+\.[0-9]+\.[0-9]+$')][string]$Version
)
$ErrorActionPreference = 'Stop'
$Version = $Version.TrimStart('v')
$exe = (Get-Item -LiteralPath $Binary).FullName
$outFile = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if ($exe -eq $outFile -or [IO.Path]::GetExtension($outFile) -ne '.exe') {
    throw 'Specify a separate setup executable as the output.'
}

# A Windows GUI build must be a 64-bit PE with the GUI subsystem.
$pe = [IO.BinaryReader]::new([IO.File]::OpenRead($exe))
try {
    if ($pe.ReadUInt16() -ne 0x5a4d) { throw 'Expected a Windows executable.' }
    $pe.BaseStream.Position = 0x3c
    $header = $pe.ReadUInt32()
    $pe.BaseStream.Position = $header
    if ($pe.ReadUInt32() -ne 0x4550 -or $pe.ReadUInt16() -ne 0x8664) {
        throw 'Expected an x64 Windows executable.'
    }
    $pe.BaseStream.Position = $header + 24 + 68
    if ($pe.ReadUInt16() -ne 2) { throw 'Build Hackura Desktop with -ldflags "-H windowsgui".' }
} finally {
    $pe.Dispose()
}

$compiler = (Get-Command makensis -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
if (!$compiler) {
    foreach ($dir in @(${env:ProgramFiles(x86)}, $env:ProgramFiles)) {
        if ($dir -and (Test-Path -LiteralPath "$dir\NSIS\makensis.exe")) {
            $compiler = "$dir\NSIS\makensis.exe"
            break
        }
    }
}
if (!$compiler) { throw 'Install NSIS 3 and make makensis available.' }
[void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($outFile))
$opt = if ([IO.Path]::DirectorySeparatorChar -eq '\') { '/' } else { '-' }
& $compiler "${opt}WX" "${opt}V3" "${opt}DBINARY=$exe" "${opt}DOUTPUT=$outFile" "${opt}DVERSION=$Version" (Join-Path $PSScriptRoot 'setup.nsi')
if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $outFile -PathType Leaf)) {
    throw 'NSIS did not produce a setup executable.'
}
Write-Host "Packaged $outFile ($Version)"
