param([ValidateSet('start','stop','status','test')][string]$Action='start',[switch]$Platform)
$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$config='.local/demo.env'
if($Platform){$config='.local/platform.env'}
$names=@('DB_PASSWORD','SETUP_CODE','URL','FIRST','GOARCH','GOOS','CGO_ENABLED')
$prior=@{}
foreach ($key in $names) { $prior[$key]=[Environment]::GetEnvironmentVariable($key) }
try {
    New-Item -ItemType Directory -Force .local,bin | Out-Null
    if (!(Test-Path $config)) {
        "DB_PASSWORD=$([guid]::NewGuid().ToString('N'))`nSETUP_CODE=$([guid]::NewGuid().ToString('N'))" | Set-Content $config -Encoding ascii
    }
    $compose=@('compose','--env-file',$config,'-p','rentease-demo','-f','deploy/compose.yaml','-f','deploy/compose.demo.yaml')
    if($Platform){$compose=@('compose','--env-file',$config,'-p','rentease-platform','-f','deploy/compose.yaml','-f','deploy/compose.platform.yaml')}
    $env:SETUP_CODE=$null
    $env:DB_PASSWORD=$null
    if ($Action -eq 'stop') {docker @compose stop; if($LASTEXITCODE){throw 'Stop failed'}; return}
    if ($Action -eq 'status') {docker @compose ps; if($LASTEXITCODE){throw 'Status failed'}; return}
    if ($Action -eq 'start') {
        if (!(Test-Path frontend/node_modules/.bin/vite.cmd) -or !(Test-Path frontend/node_modules/ajv/dist/2020.js)){
            npm.cmd --prefix frontend ci
            if ($LASTEXITCODE) {throw 'Dependency installation failed'}
        }
        npm.cmd --prefix frontend run build
        if ($LASTEXITCODE) {throw 'Frontend build failed'}
        $env:GOOS='linux'
        $env:GOARCH='amd64'
        $env:CGO_ENABLED='0'
        go -C backend build -trimpath -o ../bin/rent-demo ./cmd/server
        if ($LASTEXITCODE) {throw 'Backend build failed'}
        docker @compose up -d --build db app
        if ($LASTEXITCODE) {throw 'Demo deployment failed'}
    }
    $env:URL='http://127.0.0.1:8094'
    if($Platform){$env:URL='http://127.0.0.1:8095'}
    $ready=$false
    for ($i=0;$i -lt 30;$i++){
        try { if ((Invoke-WebRequest "$env:URL/readyz" -TimeoutSec 3 -UseBasicParsing).StatusCode -eq 204){$ready=$true;break} } catch {}
        Start-Sleep -Seconds 1
    }
    if (!$ready){throw 'Demo unavailable'}
    if($Platform){
      if($Action -eq 'start'){
        $operators='.local/operators.json'
        if(!(Test-Path $operators)){
          @{Admin=[guid]::NewGuid().ToString('N');Support=[guid]::NewGuid().ToString('N')} | ConvertTo-Json -Compress | Set-Content -Encoding ascii -LiteralPath $operators
        }
        Get-Content -Raw -LiteralPath $operators | docker @compose exec -T app /rent init-operators
        if($LASTEXITCODE){throw 'Operator initialization failed'}
      }
      if($Action -eq 'test'){
        node tests/integration/platform.mjs
        if($LASTEXITCODE){throw 'Platform API check failed'}
        Write-Output 'Allowing the per-IP authentication window to reset before browser tests.'
        Start-Sleep -Seconds 61
        node tests/e2e/platform.mjs
        if($LASTEXITCODE){throw 'Platform browser check failed'}
        node tests/integration/operations.mjs
        if($LASTEXITCODE){throw 'Operations check failed'}
        node tests/e2e/assets.mjs
        if($LASTEXITCODE){throw 'Asset check failed'}
        node tests/integration/commerce.mjs
        if($LASTEXITCODE){throw 'Commerce check failed'}
        node tests/e2e/listings.mjs
        if($LASTEXITCODE){throw 'Listings check failed'}
        node tests/e2e/smart.mjs
        if($LASTEXITCODE){throw 'Meter and analytics check failed'}
        node tests/e2e/recovery.mjs
        if($LASTEXITCODE){throw 'Account recovery check failed'}
      }
      Write-Output "Platform ready at $env:URL/landlord"
      return
    }
    $count=docker @compose exec -T db bash -c 'MYSQL_PWD=$MYSQL_PASSWORD mysql -N -urent rent -e "SELECT COUNT(*) FROM members"'
    if ($LASTEXITCODE){throw 'Cannot read demo status'}
    $env:FIRST=$null
    if ([int]$count -eq 0) { $env:FIRST=(Get-Content $config -Raw|ConvertFrom-StringData).SETUP_CODE }
    if ($env:FIRST -or $Action -eq 'test'){
        node tests/e2e/smoke.mjs
        if ($LASTEXITCODE) {throw 'Demo UI check failed'}
        node tests/integration/integration.mjs
        if ($LASTEXITCODE) {throw 'Demo API check failed'}
    }
    Write-Output "Demo ready at $env:URL"
} finally {
    foreach ($key in $names) { [Environment]::SetEnvironmentVariable($key,$prior[$key]) }
    Pop-Location
}
