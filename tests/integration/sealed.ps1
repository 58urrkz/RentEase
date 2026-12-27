#requires -Version 7.0
param([Parameter(Mandatory)][string]$Backup,[switch]$Platform,[string]$ExpectedDigest)
$ErrorActionPreference='Stop'
$scripts=Join-Path $PSScriptRoot '../../scripts'
$seal=Join-Path $scripts 'seal-backup.ps1'
$gpg=(Get-Command gpg -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
if(!$gpg -and $IsWindows){
    $gpg=Join-Path (Split-Path -Parent (Split-Path -Parent (Get-Command git).Source)) 'usr/bin/gpg.exe'
}
$gpgconf=Join-Path (Split-Path -Parent $gpg) $(if($IsWindows){'gpgconf.exe'}else{'gpgconf'})
$parent=[IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$leaf='re-test-'+[guid]::NewGuid().ToString('N').Substring(0,12)
$dir=Join-Path $parent $leaf
New-Item -ItemType Directory -Path $dir | Out-Null
Push-Location -LiteralPath $dir
try {
    New-Item -ItemType Directory -Path private | Out-Null
    if(!$IsWindows){chmod 700 $dir private; if($LASTEXITCODE){throw 'Cannot restrict fixture directory'}}
    # Git for Windows' GnuPG agent needs a short, MSYS-compatible home path.
    $keyHome=if($IsWindows){'private'}else{Join-Path $dir 'private'}
    $opts=@('--homedir',$keyHome,'--no-options','--batch')
    $key=Join-Path $dir 'test.asc'
    @('%no-protection','Key-Type: RSA','Key-Length: 3072','Key-Usage: sign','Subkey-Type: RSA',
      'Subkey-Length: 3072','Subkey-Usage: encrypt','Name-Real: RentEase Test','Expire-Date: 1d','%commit') |
      & $gpg @opts --generate-key
    if($LASTEXITCODE){throw 'Fixture key generation failed'}
    & $gpg @opts --output $key --armor --export
    if($LASTEXITCODE){throw 'Fixture public key missing'}
    $id=((& $gpg @opts --with-colons --list-keys | Select-String '^fpr:' | Select-Object -First 1).Line -split ':')[9]
    $argsForSeal=@{Backup=$Backup;Platform=$Platform;PublicKey=$key;Destination=$dir}
    try {
        & $seal @argsForSeal -Fingerprint ('0'*40)
        throw 'Wrong recipient accepted'
    } catch {
        if($_.Exception.Message -notmatch 'full fingerprint'){throw}
    }
    & $seal @argsForSeal -Fingerprint $id
    try {
        & $seal @argsForSeal -Fingerprint $id
        throw 'Overwrite accepted'
    } catch {
        if($_.Exception.Message -notmatch 'Sealed copy exists'){throw}
    }
    $name=[IO.Path]::GetFileName($Backup)
    foreach($suffix in @('','.sha256')){
        $out=Join-Path $dir ($name+$suffix)
        $cipher=Join-Path $dir "$name.sealed/$name$suffix.gpg"
        & $gpg @opts --output $out --decrypt -- $cipher
        if($LASTEXITCODE -or (Get-FileHash -LiteralPath $out).Hash -ne (Get-FileHash -LiteralPath ($Backup+$suffix)).Hash){throw 'Decryption mismatch'}
    }
    & (Join-Path $scripts 'restore.ps1') -Backup (Join-Path $dir $name) -Platform:$Platform -ExpectedDigest $ExpectedDigest -Disposable
    Write-Host 'GnuPG fingerprint, overwrite rejection, decryption and isolated restore passed.'
} finally {
    & $gpgconf --homedir $keyHome --kill gpg-agent
    Pop-Location
    if((Resolve-Path -LiteralPath $dir).Path -eq (Join-Path $parent $leaf) -and $leaf -cmatch '^re-test-[a-f0-9]{12}$'){
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}
