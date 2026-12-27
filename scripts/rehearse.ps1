$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$origOS=$env:GOOS
$origArch=$env:GOARCH
$origCGO=$env:CGO_ENABLED
try {
  $env:GOOS='linux'
  $env:GOARCH='amd64'
  $env:CGO_ENABLED='0'
  go -C backend build -trimpath -o ../bin/rehearse ./cmd/migrate
  if($LASTEXITCODE){throw 'Build failed'}
  $target='rentease-demo-app-1'
  $project=docker inspect --format '{{ index .Config.Labels "com.docker.compose.project" }}' $target
  if ($LASTEXITCODE -or $project -ne 'rentease-demo'){throw 'Start the isolated demo first'}
  docker cp bin/rehearse "${target}:/rehearse"
  if($LASTEXITCODE){throw 'Copy failed'}
  docker exec $target /rehearse
  if($LASTEXITCODE){throw 'Migration rehearsal failed'}
} finally {
  $env:GOOS=$origOS
  $env:GOARCH=$origArch
  $env:CGO_ENABLED=$origCGO
  Pop-Location
}
