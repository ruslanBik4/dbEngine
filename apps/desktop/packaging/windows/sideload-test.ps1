# Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

# Install a release MSIX (or .msixbundle) on this PC to try it before a Store submission.
# The Store signs packages itself, so release packages are unsigned; this script signs a copy
# with a throw-away certificate whose subject is the package's Publisher, trusts it on this PC
# and installs the package. Run in an elevated PowerShell (trusting the certificate needs admin):
#
#   .\sideload-test.ps1 .\dbengine-codegen_windows_x64.msix
#   .\sideload-test.ps1 .\dbengine-codegen_windows_x64.msix -Uninstall
#
# Needs the Windows SDK (signtool.exe). The Windows App Certification Kit, which the Store also
# runs, is in the SDK too: "Windows App Cert Kit" in the Start menu → Validate Store App.

param(
    [Parameter(Mandatory)][string]$Package,
    [switch]$Uninstall
)
$ErrorActionPreference = 'Stop'

if ($Uninstall) {
    Get-AppxPackage -Name '*dbEnginecodegen*' | Remove-AppxPackage
    Get-ChildItem Cert:\LocalMachine\TrustedPeople | Where-Object FriendlyName -eq 'dbEngine codegen sideload test' | Remove-Item
    return
}

$src = Resolve-Path $Package
$work = Join-Path $env:TEMP "dbengine-msix-$([guid]::NewGuid())"
New-Item -ItemType Directory $work | Out-Null
$copy = Join-Path $work (Split-Path $src -Leaf)
Copy-Item $src $copy

# Publisher of the package: from AppxManifest.xml, or from the bundle's AppxBundleManifest.xml.
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [IO.Compression.ZipFile]::OpenRead($copy)
try {
    $entry = $zip.Entries | Where-Object { $_.FullName -in 'AppxManifest.xml', 'AppxMetadata/AppxBundleManifest.xml' } | Select-Object -First 1
    $reader = New-Object IO.StreamReader($entry.Open())
    [xml]$xml = $reader.ReadToEnd()
    $reader.Close()
} finally { $zip.Dispose() }
$publisher = $xml.DocumentElement.Identity.Publisher
Write-Host "Publisher: $publisher"

$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject $publisher -FriendlyName 'dbEngine codegen sideload test' `
    -CertStoreLocation Cert:\CurrentUser\My -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
$cer = Join-Path $work 'test.cer'
Export-Certificate -Cert $cert -FilePath $cer | Out-Null
Import-Certificate -FilePath $cer -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null

$signtool = Get-Item "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" | Sort-Object FullName | Select-Object -Last 1
& $signtool.FullName sign /fd SHA256 /sha1 $cert.Thumbprint $copy
if ($LASTEXITCODE) { throw 'signtool failed' }
Remove-Item "Cert:\CurrentUser\My\$($cert.Thumbprint)"

Add-AppxPackage -Path $copy
Write-Host 'Installed: start "dbEngine codegen" from the Start menu. Remove with -Uninstall.'
