param([switch]$Race)
$ErrorActionPreference='Stop'
$old=$env:BILLING_TEST_DSN
$secret=[guid]::NewGuid().ToString('N')
$name='rentease-billing-test-'+[guid]::NewGuid().ToString('N')
$started=$false
Push-Location (Join-Path $PSScriptRoot '../..')
try {
    docker run --rm --name $name -d -p 127.0.0.1::3306 -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE=rent_billing_test -e MYSQL_USER=rent -e "MYSQL_PASSWORD=$secret" mysql:8.4 | Out-Null
    if($LASTEXITCODE){throw 'Could not create isolated billing database'}
    $started=$true
    $binding=docker port $name 3306/tcp
    if($LASTEXITCODE -or $binding -notmatch '^127\.0\.0\.1:[0-9]+$'){throw 'Invalid loopback binding'}
    for($i=0;$i -lt 60;$i++){
        docker exec -e "MYSQL_PWD=$secret" $name mysql '--host=127.0.0.1' -urent rent_billing_test -e 'SELECT 1' *> $null
        if(!$LASTEXITCODE){break}
        Start-Sleep -Seconds 1
    }
    if($LASTEXITCODE){throw 'Billing database startup timed out'}
    $env:BILLING_TEST_DSN="rent:${secret}@tcp($binding)/rent_billing_test"
    $flags=@()
    if($Race){$flags+='-race'}
    go -C backend test @flags -v -count=1 -timeout 90s ./internal/job -run '^(TestPlatformBillingDB|TestBillingSnapshot)$'
    if($LASTEXITCODE){throw 'Billing regression failed'}
} finally {
    $env:BILLING_TEST_DSN=$old
    Pop-Location
    if($started){
        docker stop $name | Out-Null
        if($LASTEXITCODE){throw "Check temporary billing container $name"}
    }
}
