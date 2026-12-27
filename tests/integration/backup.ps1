param([string]$Project,[string]$Name,[switch]$Encrypt)
$ErrorActionPreference='Stop'
$root=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path
$restore=Join-Path $root 'scripts/restore.ps1'
$local=Join-Path $root '.local'
$work=Join-Path $local ('backup-test-'+[guid]::NewGuid().ToString('N'))
$platform=[bool]$Project
$started=$false
$expected=$null
$sql=$meta=$legacy=$null
function Get-FixtureService([string]$Service) {
    $id=docker ps --filter "label=com.docker.compose.project=$Project" --filter "label=com.docker.compose.service=$Service" --filter 'label=com.docker.compose.oneoff=False' --format '{{.ID}}'
    if ($LASTEXITCODE -or @($id).Count -ne 1 -or $id -notmatch '^[0-9a-f]{12}$'){throw 'Expected one running test container'}
    return $id
}
function Assert-CheckFails([string]$Reason) {
    try { & $restore -Backup $sql -Platform:$platform -VerifyOnly }
    catch {
        if ($_.Exception.Message -notlike "*$Reason*") {throw}
        return
    }
    throw "Verification should fail for $Reason"
}
try {
    if ($platform) {
        if ($Project -cnotmatch '^rentease-tls-[a-f0-9]{24}$' -or $Name -cnotmatch '^platform-[0-9]{8}-[0-9]{6}-[0-9]{9}\.sql$') {throw 'Expected isolated TLS project and platform dump'}
        $source=Get-FixtureService backup
        $db=Get-FixtureService db
        $before=Get-Content -Raw (Join-Path $root 'scripts/platform-check.sh') | docker exec -i $db bash -o pipefail -c 'tr -d "\015" | bash'
        if ($LASTEXITCODE -or $before -notmatch '^[0-9a-f]{64} '){throw 'Missing source digest'}
        $expected=$before.Substring(0,64)
    } else {
        $scriptPath=Join-Path $root 'scripts/backup.sh'
        $healthPath=Join-Path $PSScriptRoot 'backup-health.sh'
        docker run --rm --network none --tmpfs /backup --mount "type=bind,src=$scriptPath,dst=/backup.sh,readonly" --mount "type=bind,src=$healthPath,dst=/health.sh,readonly" mysql:8.4 bash /health.sh
        if ($LASTEXITCODE){throw 'Freshness and integrity checks failed'}
        $source='rentease-family-backup-test-'+[guid]::NewGuid().ToString('N')
        $secret=[guid]::NewGuid().ToString('N')
        docker run --rm --name $source --network none --add-host db:127.0.0.1 -d -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE=rent -e MYSQL_USER=rent -e "MYSQL_PASSWORD=$secret" mysql:8.4 | Out-Null
        if ($LASTEXITCODE){throw 'Could not start isolated family database'}
        $started=$true
        docker cp (Join-Path $root 'scripts/backup.sh') "${source}:/backup.sh"
        if ($LASTEXITCODE){throw 'Could not copy backup script'}
        docker exec $source mkdir /backup
        if ($LASTEXITCODE){throw 'Could not prepare temporary backup directory'}
        $mysql=@('exec','-i','-e',"MYSQL_PWD=$secret",$source,'mysql','-hdb','-urent','rent')
        for ($i=0;$i -lt 60;$i++){
            docker @mysql -e 'SELECT 1' *> $null
            if (!$LASTEXITCODE){break}
            Start-Sleep -Seconds 1
        }
        if ($LASTEXITCODE){throw 'Isolated family database did not start'}
        Get-Content -Raw (Join-Path $root 'backend/migrations/schema.sql') | docker @mysql
        if ($LASTEXITCODE){throw 'Could not create family schema'}
        docker @mysql -e "INSERT INTO members(name,role) VALUES('fixture','owner'); INSERT INTO sessions VALUES('temporary','fixture',NOW()); INSERT INTO files VALUES('file','room','sample','image/png',UNHEX('00ff0100'))"
        if ($LASTEXITCODE){throw 'Could not insert fixtures'}
        $attachment=docker @mysql -N -e "SELECT SHA2(data,256) FROM files WHERE id='file'"
        if ($LASTEXITCODE -or $attachment -notmatch '^[a-f0-9]{64}$'){throw 'Missing attachment digest'}
        $message=docker exec -e "MYSQL_PWD=$secret" $source bash /backup.sh once
        if ($LASTEXITCODE -or $message -cnotmatch '^created /backup/(rent-[0-9]{8}-[0-9]{6}-[0-9]{9}\.sql)$'){throw 'Family backup failed'}
        $Name=$Matches[1]
    }
    docker exec $source bash /backup.sh check
    if ($LASTEXITCODE){throw 'Fresh pair rejected'}
    New-Item -ItemType Directory -Force -Path $local | Out-Null
    New-Item -ItemType Directory -Path $work | Out-Null
    $sql=Join-Path $work $Name
    $meta="$sql.sha256"
    docker cp "${source}:/backup/$Name" $sql
    if ($LASTEXITCODE){throw 'SQL copy failed'}
    Assert-CheckFails 'Missing checksum'
    docker cp "${source}:/backup/$Name.sha256" $meta
    if ($LASTEXITCODE){throw 'Checksum copy failed'}
    & $restore -Backup $sql -Platform:$platform -VerifyOnly
    try {
        & $restore -Backup $sql -Platform:(!$platform) -VerifyOnly
        throw 'Wrong edition should fail'
    } catch {
        if ($_.Exception.Message -notmatch 'edition does not match'){throw}
    }
    $original=[IO.File]::ReadAllText($meta)
    [IO.File]::WriteAllText($meta,$original.Replace($Name,'other.sql'))
    Assert-CheckFails 'Invalid checksum record'
    [IO.File]::WriteAllText($meta,$original)
    if($Encrypt){
        $result=& (Join-Path $PSScriptRoot 'sealed.ps1') -Backup $sql -Platform:$platform -ExpectedDigest $expected
    } else {
        $result=& $restore -Backup $sql -Platform:$platform -ExpectedDigest $expected -Disposable
    }
    if ($platform -and !($result -match 'All persistent data matched')){throw 'Missing digest comparison'}
    if (!$platform){
        if (!($result -match "^file\s+$attachment$")){throw 'Family attachment differs from source'}
        $legacy=Join-Path $work 'rent-20261201-123456.sql'
        Copy-Item -LiteralPath $sql -Destination $legacy
        try {
            & $restore -Backup $legacy -Disposable
            throw 'Legacy backup accepted without opt-in'
        } catch {
            if ($_.Exception.Message -notmatch 'Missing checksum'){throw}
        }
        $older=& $restore -Backup $legacy -AllowLegacy -Disposable
        if (!($older -match "^file\s+$attachment$")){throw 'Legacy import did not preserve attachment'}
        Write-Output 'Verified edition boundary, source attachment digest and explicit legacy restore.'
    }
    [IO.File]::AppendAllText($sql,"-- damaged")
    Assert-CheckFails 'SQL checksum mismatch'
    Write-Output 'Checksum rejection, isolated import, persistent data and session checks passed.'
} finally {
    if ($started){
        docker stop $source | Out-Null
        if ($LASTEXITCODE){Write-Warning "Check temporary container $source"}
    }
    if ($sql -and (Test-Path -LiteralPath $work)) {
        foreach ($file in @($sql,$meta,$legacy)){
            if ($file -and (Test-Path -LiteralPath $file -PathType Leaf)){Remove-Item -LiteralPath $file}
        }
        [IO.Directory]::Delete($work,$false)
    }
}
