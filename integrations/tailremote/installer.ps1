# Run in a clean x64 Windows build environment with WiX 4 on PATH.
param(
    [Parameter(Mandatory)][string]$Client,
    [Parameter(Mandatory)][ValidateRange(1,65535)][int]$Build,
    [Parameter(Mandatory)][string]$OutputDirectory,
    [ValidatePattern('^[0-9A-Fa-f]{40}$')][string]$SignThumbprint,
    [switch]$TestInstallation
)
$ErrorActionPreference = 'Stop'
$Client = (Resolve-Path $Client).Path
$dir = (Resolve-Path $OutputDirectory).Path
$msi = Join-Path $dir 'WeRemote-x64.msi'
function Set-ReleaseSignature([string]$File) {
    if (!$SignThumbprint) { return }
    & signtool.exe sign /sha1 $SignThumbprint /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 $File
    if ($LASTEXITCODE) { throw "Signing failed for $File" }
    $signature = Get-AuthenticodeSignature -LiteralPath $File
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Thumbprint -ne $SignThumbprint) {
        throw "Unexpected signature for $File"
    }
    & signtool.exe verify /pa /all /tw $File
    if ($LASTEXITCODE) { throw "Signature verification failed for $File" }
}
$clientInfo = (Get-Item -LiteralPath $Client).VersionInfo
$packageVersion = "$($clientInfo.FileMajorPart).$($clientInfo.FileMinorPart).$Build"
if ($clientInfo.FileVersion -ne $packageVersion -or $clientInfo.ProductVersion -ne $packageVersion) {
    throw "Rebuild WeRemote.exe with --build-number $Build before packaging MSI $packageVersion"
}
Set-ReleaseSignature $Client
& wix.exe build -arch x64 -d "Client=$Client" -d "Version=$packageVersion" -o $msi "$PSScriptRoot\WeRemote.wxs"
if ($LASTEXITCODE) { throw 'WiX failed' }
Set-ReleaseSignature $msi
Get-FileHash $Client,$msi
if (!$TestInstallation) { return }
if (Get-Service WeRemoteLock -ErrorAction SilentlyContinue) { throw 'Use an isolated test machine' }
function Invoke-MsiTest($action, $package = $msi) {
    $package = (Resolve-Path -LiteralPath $package).Path
    Write-Host "MSI $action $package"
    $log = "$dir\msi-$action-$([IO.Path]::GetFileNameWithoutExtension($package)).log"
    $process = Start-Process msiexec.exe -ArgumentList "/$action `"$package`" /qn /norestart /L*v `"$log`"" -Wait -PassThru
    if ($process.ExitCode) {
        Select-String -Path $log -Pattern 'Return value 3' -Context 6,1 | Out-Host
        Get-Content -Path $log -Tail 10 | Out-Host
        throw "MSI $action failed ($($process.ExitCode))"
    }
}
$shortcuts = @(
    (Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'WeRemote.lnk')
    (Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'WeRemote.lnk')
)
# On the disposable CI runner, exercise the actual upgrade from the previous
# console package as well as validating the executable used by the service.
$web = (Resolve-Path (Join-Path $PSScriptRoot '../../cmd/directory/web')).Path
$previous = Get-Content -Raw (Join-Path $web 'windows.json') | ConvertFrom-Json
$oldMsi = Join-Path $web 'WeRemote-x64.msi'
if ($env:GITHUB_ACTIONS -eq 'true' -and [version]$previous.packageVersion -lt [version]$packageVersion) {
    if ((Get-FileHash $oldMsi).Hash -ne $previous.installerSha256) { throw 'Incorrect previous installer' }
    $baseline = Join-Path $dir 'previous.msi'
    Copy-Item -LiteralPath $oldMsi -Destination $baseline
    Invoke-MsiTest i $baseline
    if ((Get-Service WeRemoteLock).Status -ne 'Running') { throw 'Previous installer failed' }
}
Invoke-MsiTest i
try {
    $installed = "$env:ProgramFiles\WeRemote\WeRemote.exe"
    $versionInfo = (Get-Item -LiteralPath $installed).VersionInfo
    $service = Get-CimInstance Win32_Service -Filter "Name='WeRemoteLock'"
    if ((Get-FileHash $installed).Hash -ne (Get-FileHash $Client).Hash -or
        $versionInfo.FileDescription -ne 'WeRemote' -or $versionInfo.OriginalFilename -ne 'WeRemote.exe' -or
        $versionInfo.ProductName -ne 'WeRemote' -or
        (Test-Path -LiteralPath "$env:ProgramFiles\WeRemote\TailRemote.exe") -or
        (Get-ItemPropertyValue 'HKLM:\Software\WeRemote\Install' Client) -ne $installed -or
        (Get-Process -Id $service.ProcessId).Path -ne $installed -or
        (Get-Service WeRemoteLock).Status -ne 'Running' -or
        (Get-ItemPropertyValue 'HKLM:\Software\WeRemote\Lock' Enabled) -ne 0) {
        throw 'Unexpected client, service or activation state'
    }
    $shell = New-Object -ComObject WScript.Shell
    foreach ($path in $shortcuts) {
        if (!(Test-Path -LiteralPath $path)) { throw "Shortcut missing: $path" }
        $link = $shell.CreateShortcut($path)
        if ($link.TargetPath -ne $installed -or $link.Arguments -ne '--weremote') {
            throw "Incorrect WeRemote shortcut: $path"
        }
    }
} finally {
    Invoke-MsiTest x
}
foreach ($path in $shortcuts) {
    if (Test-Path -LiteralPath $path) { throw "Shortcut not removed: $path" }
}
if ((Get-Service WeRemoteLock -ErrorAction SilentlyContinue) -or (Test-Path $installed)) {
    throw 'Incomplete removal'
}
