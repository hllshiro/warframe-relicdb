# 加载本仓库的 Go 工具链环境。
#
# 工具链装在 .tools/（不进 git），所有 Go 命令都要先加载这个脚本：
#   . .\scripts\go-env.ps1                  # 当前 PowerShell 会话生效
#   powershell -NoProfile -Command ". .\scripts\go-env.ps1; go build ./..."
#
# 关键变量：GOROOT 指向 .tools/go，GOPATH/模块缓存/构建缓存都在 .tools/ 下，
# 避免写到 %USERPROFILE% 被沙箱拒绝。
param([switch]$Quiet)

$root = Split-Path -Parent $PSScriptRoot
$tools = Join-Path $root '.tools'
$goroot = Join-Path $tools 'go'
$goExe = Join-Path $goroot 'bin\go.exe'

if (-not (Test-Path $goExe)) {
  throw "找不到 Go 工具链：$goExe。先运行：node scripts/setup-go.mjs"
}

$env:GOROOT = $goroot
$env:GOPATH = Join-Path $tools 'gopath'
$env:GOMODCACHE = Join-Path $env:GOPATH 'pkg\mod'
$env:GOCACHE = Join-Path $tools 'gocache'
# %TEMP% 在受限环境里可能对子进程不可写（go build 会在里面建 work dir），一起挪进仓库。
$env:GOTMPDIR = Join-Path $tools 'gotmp'
# MyGo 不依赖 cgo，关掉它让构建更可移植。
$env:CGO_ENABLED = '0'
if (-not $env:GOPROXY) {
  $env:GOPROXY = 'https://goproxy.cn,https://proxy.golang.org,direct'
}
# -modcacherw：让模块缓存可删（否则 GOMODCACHE 里的文件是只读的）。
$env:GOFLAGS = '-modcacherw'

$bin = Join-Path $goroot 'bin'
if (($env:PATH -split ';') -notcontains $bin) {
  $env:PATH = "$bin;$env:PATH"
}

if (-not $Quiet) {
  Write-Host ("Go 环境就绪：" + (& $goExe version))
  Write-Host ("  GOROOT = " + $env:GOROOT)
  Write-Host ("  GOPATH = " + $env:GOPATH)
}
