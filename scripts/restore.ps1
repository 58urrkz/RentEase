param(
  [Parameter(Mandatory=$true)][string]$Backup,
  [switch]$Platform,
  [string]$ExpectedDigest,
  [switch]$AllowLegacy,
  [switch]$VerifyOnly,
  [switch]$Disposable
)
$ErrorActionPreference='Stop'
$file=(Resolve-Path -LiteralPath $Backup).Path
if ([IO.Path]::GetExtension($file) -ne '.sql'){throw 'Expected SQL dump'}
$name=[IO.Path]::GetFileName($file)
$prefix=if($Platform){'platform'}else{'rent'}
$meta="$file.sha256"
if (!(Test-Path -LiteralPath $file -PathType Leaf) -or (Get-Item -LiteralPath $file).Length -eq 0) {throw 'Empty SQL dump'}
if ($name -match '^(platform|rent)-[0-9]{8}-[0-9]{6}(-[0-9]{9})?\.sql$' -and $Matches[1] -ne $prefix) {
  throw 'Backup edition does not match restore mode'
}
if (Test-Path -LiteralPath $meta -PathType Leaf) {
  if ((Get-Item -LiteralPath $meta).Length -gt 1024){throw 'Invalid checksum record'}
  $record=[IO.File]::ReadAllText($meta)
  if ($record -cnotmatch ('\A([a-f0-9]{64})  '+[regex]::Escape($name)+'\n\z')) {throw 'Invalid checksum record or file name'}
  $expected=$Matches[1]
} elseif ($AllowLegacy -and $name -cmatch ('^'+$prefix+'-[0-9]{8}-[0-9]{6}\.sql$') -and !$VerifyOnly) {
  Write-Warning 'Legacy backup has no stored checksum. Verify its provenance independently.'
  $expected=$null
} else {
  throw 'Missing checksum. Copy the matching .sql.sha256 file. Use -AllowLegacy only for a trusted legacy dump.'
}
$digest=(Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()
if ($expected -and $digest -cne $expected){throw 'SQL checksum mismatch'}
if ($VerifyOnly){Write-Output 'SQL checksum verified. No restore performed.';return}
$target="rentease-restore-"+[guid]::NewGuid().ToString('N').Substring(0,10)
$secret=[guid]::NewGuid().ToString('N')
$runFlags=@()
if ($Disposable){$runFlags+= '--rm'}
docker run @runFlags --name $target --network none -d -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE=rent -e MYSQL_USER=rent -e "MYSQL_PASSWORD=$secret" mysql:8.4
if($LASTEXITCODE){throw 'Failed to create restore instance'}
Write-Output "Isolated restore container: $target"
try {
docker cp $file "${target}:/tmp/restore.sql"
if($LASTEXITCODE){throw 'Cannot copy backup'}
$copy=docker exec $target sha256sum /tmp/restore.sql
if($LASTEXITCODE -or $copy -cne "$digest  /tmp/restore.sql"){throw 'Copied SQL checksum mismatch'}
for ($i=0;$i -lt 45;$i++){
  docker exec -e "MYSQL_PWD=$secret" $target mysql "--host=127.0.0.1" -urent rent -e 'SELECT 1' *>$null
  if(!$LASTEXITCODE){break}
  Start-Sleep -Seconds 2
}
if ($LASTEXITCODE){throw 'Database startup timed out'}
docker exec -e "MYSQL_PWD=$secret" $target bash -c 'mysql -urent rent < /tmp/restore.sql'
if($LASTEXITCODE){throw 'Restore failed'}
if($Platform){
  $query="SELECT (SELECT COUNT(*) FROM organizations) AS organizations,(SELECT COUNT(*) FROM rooms) AS rooms,(SELECT COUNT(*) FROM leases) AS leases,(SELECT COUNT(*) FROM bills) AS bills,(SELECT COUNT(*) FROM entries) AS entries_count,(SELECT COUNT(*) FROM attachments) AS attachments,(SELECT COUNT(*) FROM meter_devices) AS devices; SELECT COALESCE(SUM(JSON_EXTRACT(payload,'$.Amount')),0) AS total_fen FROM entries;"
  docker exec -e "MYSQL_PWD=$secret" $target mysql -urent rent -e $query
  if($LASTEXITCODE){throw 'Platform verification failed'}
  $sessions=docker exec -e "MYSQL_PWD=$secret" $target mysql -N -urent rent -e "SELECT (SELECT COUNT(*) FROM platform_sessions)+(SELECT COUNT(*) FROM operator_sessions)+(SELECT COUNT(*) FROM resident_sessions)"
  if($LASTEXITCODE -or $sessions -ne '0'){throw 'Unexpected restored sessions'}
  $schema=docker exec -e "MYSQL_PWD=$secret" $target mysql -N -urent rent -e "SELECT MAX(version) FROM platform_versions"
  if($LASTEXITCODE){throw 'Missing platform schema'}
  if([int]$schema -ge 11){
    $codes=docker exec -e "MYSQL_PWD=$secret" $target mysql -N -urent rent -e "SELECT COUNT(*) FROM account_recovery"
    if($LASTEXITCODE -or $codes -ne '0'){throw 'Unexpected restored recovery codes'}
  }
  $after=Get-Content -Raw (Join-Path $PSScriptRoot 'platform-check.sh') | docker exec -i $target bash -o pipefail -c 'tr -d "\015" | bash'
  if($LASTEXITCODE -or $after -notmatch '^[0-9a-f]{64} '){throw 'Restore digest unavailable'}
  if($ExpectedDigest){
    if($after.Substring(0,64) -ne $ExpectedDigest){throw 'Restored data differs. Check concurrent writes and repeat in a quiet window.'}
    Write-Output 'All persistent data matched. Sessions and recovery codes excluded.'
  }
}else{
  $counts=docker exec -e "MYSQL_PWD=$secret" $target mysql -N -urent rent -e "SELECT (SELECT COUNT(*) FROM sessions)=0 AND (SELECT COUNT(*) FROM household WHERE id=1)=1"
  if($LASTEXITCODE -or $counts -ne '1'){throw 'Missing household or unexpected restored sessions'}
  docker exec -e "MYSQL_PWD=$secret" $target mysql -urent rent -e "SELECT SHA2(CAST(doc AS CHAR),256) AS ledger,(SELECT COUNT(*) FROM audit) AS events,(SELECT COUNT(*) FROM files) AS attachments FROM household; SELECT id,SHA2(data,256) FROM files;"
}
if($LASTEXITCODE){throw 'Verification failed'}
} finally {
  docker stop $target
  if ($LASTEXITCODE){throw "Could not stop restore container $target"}
}
if ($Disposable){Write-Output 'Temporary restore completed and removed. Source database untouched.'}
else {Write-Output "Restored instance retained offline. Source database untouched."}
