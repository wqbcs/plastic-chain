# =============================================================================
# 塑链 — Windows 下 `make e2e` 的等价入口（本机通常没有 make）
#
# 用法（任意目录均可，脚本自行定位仓库根）:
#   powershell -ExecutionPolicy Bypass -File scripts/e2e.ps1
#
# 等价于 Makefile 的 e2e target:
#   cd backend && go test -count=1 -v ./internal/e2e/...
#
# -count=1 关闭测试缓存：否则重复执行会直接命中缓存 PASS，等于没跑。
# 日志由测试自身写到仓库根 tmp/e2e_l{1,2,3}.log（路径由源码位置推导，与 cwd 无关）。
# 退出码原样透传：go test 失败则脚本非 0，CI/本地据此判红。
# =============================================================================
$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$backendDir = Join-Path $repoRoot 'backend'
$logDir = Join-Path $repoRoot 'tmp'

if (-not (Test-Path $backendDir)) {
    Write-Error "未找到后端目录: $backendDir"
    exit 2
}

New-Item -ItemType Directory -Force -Path $logDir | Out-Null

Push-Location $backendDir
try {
    & go test -count=1 -v ./internal/e2e/...
    $code = $LASTEXITCODE
}
finally {
    Pop-Location
}

Write-Host "e2e exit code: $code  (logs: $logDir\e2e_l*.log)"
exit $code
