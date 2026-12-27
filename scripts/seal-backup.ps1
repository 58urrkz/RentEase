#requires -Version 7.0
param(
    [Parameter(Mandatory)][string]$Backup,
    [Parameter(Mandatory)][string]$PublicKey,
    [Parameter(Mandatory)][ValidatePattern('^[A-Fa-f0-9]{40}$')][string]$Fingerprint,
    [Parameter(Mandatory)][string]$Destination,
    [switch]$Platform
)
$ErrorActionPreference='Stop'
$sql=(Resolve-Path -LiteralPath $Backup).Path
$name=[IO.Path]::GetFileName($sql)
if($name -cnotmatch '^(rent|platform)-[0-9]{8}-[0-9]{6}-[0-9]{9}\.sql$'){throw 'Expected a current RentEase backup pair'}
& (Join-Path $PSScriptRoot 'restore.ps1') -Backup $sql -Platform:$Platform -VerifyOnly
$key=(Resolve-Path -LiteralPath $PublicKey).Path
$dest=(Resolve-Path -LiteralPath $Destination).Path
$final=Join-Path $dest "$name.sealed"
if(Test-Path -LiteralPath $final){throw 'Sealed copy exists; choose an empty destination'}
$gpg=(Get-Command gpg -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
if(!$gpg -and $IsWindows){
    $gpg=Join-Path (Split-Path -Parent (Split-Path -Parent (Get-Command git).Source)) 'usr/bin/gpg.exe'
}
if(!$gpg -or !(Test-Path -LiteralPath $gpg -PathType Leaf)){throw 'Install GnuPG first'}
$id=[guid]::NewGuid().ToString('N')
$temporary=Join-Path $dest ('.partial-'+$id)
$work=Join-Path ([IO.Path]::GetTempPath()) ('re-gpg-'+$id)
New-Item -ItemType Directory -Path $work | Out-Null
try {
    if(!$IsWindows){chmod 700 $work; if($LASTEXITCODE){throw 'Cannot restrict GnuPG workspace'}}
    $recipient=Join-Path $work 'recipient.asc'
    Copy-Item -LiteralPath $key -Destination $recipient
    $opts=@('--homedir',$work,'--no-options','--no-autostart','--batch','--no-tty')
    $info=& $gpg @opts --with-colons --show-keys $recipient
    if($LASTEXITCODE -or @($info -match '^pub:').Count -ne 1 -or ($info -match '^sec:') -or
        (($info -match '^fpr:' | Select-Object -First 1) -split ':')[9] -ne $Fingerprint){
        throw 'Expected exactly one trusted public key matching the full fingerprint'
    }
    New-Item -ItemType Directory -Path $temporary | Out-Null
    foreach($part in @($sql,"$sql.sha256")){
        $out=Join-Path $temporary ([IO.Path]::GetFileName($part)+'.gpg')
        & $gpg @opts --recipient-file $recipient --output $out --encrypt -- $part
        if($LASTEXITCODE -or !(Test-Path -LiteralPath $out) -or (Get-Item -LiteralPath $out).Length -eq 0){throw 'Encryption failed'}
    }
    & (Join-Path $PSScriptRoot 'restore.ps1') -Backup $sql -Platform:$Platform -VerifyOnly
    [IO.Directory]::Move($temporary,$final)
    Write-Output "Encrypted backup pair ready in $final"
} finally {
    foreach($dir in @($temporary,$work)){
        if((Test-Path -LiteralPath $dir) -and (Resolve-Path -LiteralPath $dir).Path -eq $dir -and
           [IO.Path]::GetFileName($dir) -in @(".partial-$id","re-gpg-$id")){
            Remove-Item -LiteralPath $dir -Recurse -Force
        }
    }
}
