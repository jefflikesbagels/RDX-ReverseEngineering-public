# Read-only adaptation of Get-CarCompat and installer/compat-profiles.json
# from the Windows T400b and Linux T400 tester kits. Both ship this profile.
# Go supplies a filtered snapshot on stdin and retains the final install gate.
# Keep its stricter case checks and reject any display override.
if ($PSVersionTable.PSVersion.Major -ne 7) { exit 7 }

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)

function New-Comparison([string]$item, $car, [string]$tested) {
    if ($car -isnot [string] -or $car.Length -gt 160 -or $car -match '[\p{Cc}\p{Cf}]') {
        throw 'Invalid field'
    }
    [pscustomobject]@{
        item = $item
        car = $car
        tested = $tested
        ok = [string]::Equals($car, $tested, [StringComparison]::Ordinal)
    }
}

function Get-CarCompat($snapshot, $prof) {
    if ($snapshot -isnot [Collections.IDictionary] -or $snapshot.Count -ne 3) {
        throw 'Invalid snapshot'
    }
    $props = $snapshot['properties']
    $packages = $snapshot['packages']
    $screen = $snapshot['screen']
    if ($props -isnot [Collections.IDictionary] -or $props.Count -ne @($prof.require.PSObject.Properties).Count -or
        $packages -isnot [Collections.IDictionary] -or $packages.Count -ne $prof.packages.Count -or
        $screen -isnot [string]) {
        throw 'Invalid snapshot'
    }

    $items = @(
        foreach ($k in $prof.require.PSObject.Properties) {
            New-Comparison $k.Name $props[$k.Name] $k.Value
        }
        # Retain a visible separator between physical and override sizes.
        New-Comparison 'screen' ($screen -replace '[\r\n]+', ' / ') "Physical size: $($prof.screen)"
        foreach ($pk in $prof.packages) {
            $has = $packages[$pk]
            if ($has -isnot [bool]) { throw 'Invalid package flag' }
            New-Comparison "app $pk" $(if ($has) { 'present' } else { 'missing' }) 'present'
        }
    )
    $bad = @($items | Where-Object { -not $_.ok }).Count
    [pscustomobject]@{
        profile = $prof.name
        match = ($bad -eq 0)
        mismatches = $bad
        items = $items
    }
}

try {
    $profileData = @'
{
  "name": "Acura gen1CBD_HS head unit (tested on the 2019+ RDX)",
  "require": {
    "ro.product.brand": "Acura",
    "ro.product.manufacturer": "DENSO",
    "ro.product.device": "gen1CBD_HS",
    "ro.build.version.release": "5.1.1",
    "ro.build.version.sdk": "22",
    "ro.build.id": "LMY48P",
    "ro.build.version.incremental": "14",
    "ro.sf.lcd_density": "160"
  },
  "screen": "1920x720",
  "packages": [ "com.honda.settings", "com.honda.androidauto.projection.sink" ]
}
'@
    $snapshot = ConvertFrom-Json -InputObject ([Console]::In.ReadToEnd()) -AsHashtable -NoEnumerate -Depth 4
    $result = Get-CarCompat $snapshot (ConvertFrom-Json -InputObject $profileData)
    [Console]::Out.WriteLine((ConvertTo-Json -InputObject $result -Depth 4 -Compress))
} catch {
    # Parsing exceptions can include device data. Never echo the snapshot.
    [Console]::Error.WriteLine('Cannot evaluate the head unit compatibility snapshot.')
    exit 1
}
