param([ValidateRange(1,32)][int]$Concurrency=12,[ValidateRange(1,100)][int]$Rounds=16,[ValidateRange(0,300)][int]$MixedSeconds=0,[switch]$Drill)
$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$project='rentease-load-'+[guid]::NewGuid().ToString('N')
$compose=@('compose','-p',$project,'-f','deploy/compose.yaml','-f','deploy/compose.load.yaml')
$prior=@{}
foreach($key in 'DB_PASSWORD','SETUP_CODE','GOOS','GOARCH','CGO_ENABLED'){$prior[$key]=[Environment]::GetEnvironmentVariable($key)}
$started=$false
try{
  $env:DB_PASSWORD=[guid]::NewGuid().ToString('N')
  $env:SETUP_CODE=[guid]::NewGuid().ToString('N')
  $env:GOOS='linux'
  $env:GOARCH='amd64'
  $env:CGO_ENABLED='0'
  New-Item -ItemType Directory -Force bin | Out-Null
  go -C backend build -trimpath -o ../bin/rent-load ./cmd/server
  if($LASTEXITCODE){throw 'Server build failed'}
  $started=$true
  docker @compose up -d --wait --wait-timeout 120 --build db app
  if($LASTEXITCODE){throw 'Temporary stack failed'}
  $address=docker @compose port app 8090
  if($LASTEXITCODE -or $address -notmatch '^127\.0\.0\.1:[0-9]+$'){throw 'Expected a local port'}
  node tests/performance/platform.mjs $address $Concurrency $Rounds $MixedSeconds
  if($LASTEXITCODE){throw 'Load verification failed'}
  if($Drill){
    node tests/performance/outage.mjs $project $address
    if($LASTEXITCODE){throw 'Database recovery drill failed'}
  }
}finally{
  if($started){
    docker @compose down --volumes --rmi local
    if($LASTEXITCODE){Write-Warning "Check temporary project $project"}
  }
  foreach($key in $prior.Keys){[Environment]::SetEnvironmentVariable($key,$prior[$key])}
  Pop-Location
}
