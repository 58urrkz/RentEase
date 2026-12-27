$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$prior=$env:DB_PASSWORD
try {
  $env:DB_PASSWORD=$null
  $compose=@('compose','--env-file','.local/platform.env','-p','rentease-platform','-f','deploy/compose.yaml','-f','deploy/compose.platform.yaml')
  $before=Get-Content -Raw scripts/platform-check.sh | docker @compose exec -T db bash -o pipefail -c 'tr -d "\015" | bash'
  if($LASTEXITCODE -or $before -notmatch '^[0-9a-f]{64} '){throw 'Source verification failed'}
  $message=docker @compose run --rm --no-deps backup once
  if($LASTEXITCODE -or "$message" -notmatch '^created /backup/(platform-[0-9-]+\.sql)$'){throw 'Backup failed'}
  $file=Join-Path '.local/platform-backups' $Matches[1]
  Write-Output $file
  & ./scripts/restore.ps1 -Backup $file -Platform -ExpectedDigest $before.Substring(0,64)
} finally {
  $env:DB_PASSWORD=$prior
  Pop-Location
}
