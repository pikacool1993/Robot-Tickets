param(
    [string]$ServerEnv = "",
    [switch]$Preview,
    [string]$OutputDir = "build/bin"
)
$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
    if (![System.IO.Path]::IsPathRooted($OutputDir)) { $OutputDir = Join-Path $PSScriptRoot $OutputDir }
    $OutputDir = [System.IO.Path]::GetFullPath($OutputDir)
    $trustFile = "internal/trust/assets/local.json"
    if (!$ServerEnv -and !$Preview -and !(Test-Path -LiteralPath $trustFile -PathType Leaf)) {
        $defaultServerEnv = Join-Path $PSScriptRoot "../cloud-server/.env"
        if (!(Test-Path -LiteralPath $defaultServerEnv -PathType Leaf)) {
            throw "No local trust file or sibling cloud-server/.env found. Specify -ServerEnv <path> for a configured build, or use -Preview for a UI build."
        }
        $ServerEnv = $defaultServerEnv
    }
    if ($ServerEnv) {
        if (!(Test-Path -LiteralPath $ServerEnv -PathType Leaf)) {
            throw "The environment file specified by -ServerEnv does not exist or is not a file."
        }
        go run ./cmd/prepare-trust -env $ServerEnv
        if ($LASTEXITCODE -ne 0) { throw "Trust preparation failed" }
    }
    Push-Location frontend
    try {
        pnpm install --frozen-lockfile
        if ($LASTEXITCODE -ne 0) { throw "Frontend install failed" }
        pnpm build
        if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
    } finally { Pop-Location }
    New-Item -ItemType Directory -Force "$OutputDir/config" | Out-Null
    $ticketCatalog = Join-Path $PSScriptRoot "config/season-ticket-catalog.json"
    if (!(Test-Path -LiteralPath $ticketCatalog)) { throw "Missing config/season-ticket-catalog.json" }
    Get-Content -LiteralPath $ticketCatalog -Raw -Encoding UTF8 | ConvertFrom-Json | Out-Null
    # Preserve an operator's existing runtime catalog. The source copy is for fresh packages.
    if (!(Test-Path -LiteralPath "$OutputDir/config/season-ticket-catalog.json")) {
        Copy-Item -LiteralPath $ticketCatalog -Destination "$OutputDir/config/season-ticket-catalog.json"
    }
    $previousOS = $env:GOOS
    $previousArch = $env:GOARCH
    $previousCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = "windows"
        $env:GOARCH = "amd64"
        $env:CGO_ENABLED = "0"
        # Build protocol programs from source on every delivery; never ship stale prebuilt EXEs.
        foreach ($kind in @("yyb", "wechat")) {
            $sourceKind = if ($kind -eq "yyb") { "yyb-enhanced" } else { $kind }
            $sourceRoot = Join-Path $PSScriptRoot "../../protocol-services/$sourceKind"
            $targetRoot = Join-Path $OutputDir "protocols/$kind"
            New-Item -ItemType Directory -Force -Path $targetRoot | Out-Null
            $protocolExe = if ($kind -eq "yyb") { "yyb-go.exe" } else { "wechat_win.exe" }
            $entry = if ($kind -eq "yyb") { "./cmd/yyb-go" } else { "." }
            Push-Location $sourceRoot
            try {
                $protocolFlags = if ($kind -eq "yyb") { "-s -w -X yyb_go/internal/version.Commit=90d5c979b7a2c8353b057064c79d6cb2c3f804fa" } else { "-s -w" }
                go build -trimpath -ldflags $protocolFlags -o (Join-Path $targetRoot $protocolExe) $entry
                if ($LASTEXITCODE -ne 0) { throw "$kind build failed; close the running protocol before replacing its EXE." }
            } finally { Pop-Location }
            if ($kind -eq "yyb") {
                New-Item -ItemType Directory -Force -Path "$targetRoot/resource/templates" | Out-Null
                Copy-Item -Path "$sourceRoot/resource/templates/*.html" -Destination "$targetRoot/resource/templates" -Force
            } else {
                New-Item -ItemType Directory -Force -Path "$targetRoot/lib", "$targetRoot/conf" | Out-Null
                foreach ($resource in @("08sae.dat", "rqtx.dat")) { Copy-Item -LiteralPath "$sourceRoot/$resource" -Destination $targetRoot -Force }
                foreach ($resource in @("v08.dll", "zlib.dll", "key")) { Copy-Item -LiteralPath "$sourceRoot/lib/$resource" -Destination "$targetRoot/lib" -Force }
                if (!(Test-Path -LiteralPath "$targetRoot/conf/app.conf")) { Copy-Item -LiteralPath "$sourceRoot/conf/app.conf" -Destination "$targetRoot/conf/app.conf" }
                Copy-Item -LiteralPath "$sourceRoot/swagger" -Destination $targetRoot -Recurse -Force
            }
        }
        @'
看个球套票客户端的 Windows x64 协议服务。
登录看个球套票客户端时，可为所选协议设置代理。
代理留空时使用直连。客户端负责启动和控制协议服务。
关闭客户端后，协议服务会继续运行；下次登录后恢复心跳和刷新。
WeChat requires external Redis; configure protocols/wechat/conf/app.conf and enable Redis persistence.
Runtime account data is not part of the delivery package. Do not copy a used data folder.
'@ | Set-Content -LiteralPath "$OutputDir/protocols/README.txt" -Encoding UTF8
        go build -tags production -trimpath -ldflags "-s -w -H windowsgui" -o "$OutputDir/看个球套票.exe" .
        if ($LASTEXITCODE -ne 0) { throw "Desktop build failed" }
    } finally { $env:GOOS = $previousOS; $env:GOARCH = $previousArch; $env:CGO_ENABLED = $previousCGO }
    Write-Output "Built $OutputDir/看个球套票.exe. Place the exported bootstrap.cfg in $OutputDir/config/."
} finally { Pop-Location }
