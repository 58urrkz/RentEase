$ErrorActionPreference='Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    New-Item -ItemType Directory -Force -Path bin | Out-Null
    npm.cmd --prefix frontend run build
    if ($LASTEXITCODE) { throw 'Vue build failed' }
    $oldOS=$env:GOOS
    $oldArch=$env:GOARCH
    try {
        $env:GOOS='linux'
        $env:GOARCH='amd64'
        go -C backend build -trimpath -o ../bin/rent-linux ./cmd/server
        if ($LASTEXITCODE) { throw 'Go build failed' }
    } finally {
        $env:GOOS=$oldOS
        $env:GOARCH=$oldArch
    }
    docker compose --env-file .env -f deploy/compose.yaml -f deploy/compose.local.yaml up -d --build
    if ($LASTEXITCODE) { throw 'Compose startup failed' }
} finally {
    Pop-Location
}
