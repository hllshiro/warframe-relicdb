# =============================================================================
#  构建 Warframe 资料站 桌面版（WebView2 壳）
#   输出：desktop/dist/WarframeRelicDesktop-v<版本号>.exe  +  Warframe 资料站.lnk
# =============================================================================
#
#  为什么是这个形状：
#    · 本机没有 .NET SDK / MSBuild，但有 C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe
#      （.NET Framework 4.x，Windows 自带）。所以直接用 csc 编译，零 SDK 依赖。
#    · WebView2 托管库来自 Microsoft.Web.WebView2 的 NuGet 包（nupkg 就是 zip，
#      用 Expand-Archive 解开即可），WebView2Loader.dll 走 runtimes\win-x64。
#    · 重新构建不需要联网：vendors/ 有缓存就直接用，--refresh 才会重新下载。
#
#  发版号：
#    · 版本号默认从 desktop\version.json 读（发版时改这一个文件即可），
#      也可以用 -Version x.y.z 临时覆盖。
#    · 版本号会进三处：exe 文件名（WarframeRelicDesktop-v1.0.0.exe）、
#      exe 文件属性（文件版本 / 产品版本）、窗口标题后缀与 /api/health 的 app 字段。
#
#  用法（在 wiki 目录下）：
#    powershell -ExecutionPolicy Bypass -File desktop\build-desktop.ps1
#    powershell -ExecutionPolicy Bypass -File desktop\build-desktop.ps1 -Refresh        # 强制重下 SDK
#    powershell -ExecutionPolicy Bypass -File desktop\build-desktop.ps1 -Version 1.2.0  # 临时指定版本号
#
#  前置：目标机器要装 WebView2 Runtime（Win10/11 基本都预装了；本机是 158.0.4370.45）。
# =============================================================================
[CmdletBinding()]
param(
  [string]$WebView2Version = '1.0.4370.26',
  [string]$Version = '',
  [switch]$Refresh,
  [switch]$NoShortcut
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$DesktopDir = $PSScriptRoot
$WikiDir = Split-Path $DesktopDir -Parent
$DistDir = Join-Path $WikiDir 'dist'
$VendorsDir = Join-Path $DesktopDir 'vendors'
$SrcDir = Join-Path $DesktopDir 'src'
$ToolsDir = Join-Path $DesktopDir 'tools'
$OutDir = Join-Path $DesktopDir 'dist'
$AssetsDir = Join-Path $DesktopDir 'assets'
$SdkDir = Join-Path $VendorsDir "webview2-$WebView2Version"
$RceditDir = Join-Path $VendorsDir 'rcedit'

# ── 发版号 ────────────────────────────────────────────────────────────────────
# 单一来源：desktop\version.json。用「点分四段」写成 .NET 的 FileVersion 格式，
# 同时保留原始字符串给文件名与界面显示（允许 1.2.3 这种三段写法）。
$VersionFile = Join-Path $DesktopDir 'version.json'
if (-not $Version) {
  if (Test-Path $VersionFile) {
    $Version = (Get-Content $VersionFile -Raw -Encoding UTF8 | ConvertFrom-Json).version
  }
  if (-not $Version) { $Version = '1.0.0' }
}
$Version = ([string]$Version).Trim().TrimStart('v', 'V')
if ($Version -notmatch '^\d+(\.\d+){1,3}$') {
  throw "版本号格式不对：'$Version'（应形如 1.0.0 或 1.0.0.0，见 desktop\version.json）"
}
$VersionQuad = $Version
while (($VersionQuad -split '\.').Count -lt 4) { $VersionQuad += '.0' }
$VersionTag = "v$Version"

function Step([string]$Text) { Write-Host ''; Write-Host "▸ $Text" -ForegroundColor Cyan }
function Ok([string]$Text) { Write-Host "  ✓ $Text" -ForegroundColor Green }
function Warn([string]$Text) { Write-Host "  ! $Text" -ForegroundColor Yellow }

function Get-CscPath {
  $candidates = @(
    (Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'),
    (Join-Path $env:WINDIR 'Microsoft.NET\Framework\v4.0.30319\csc.exe')
  )
  foreach ($candidate in $candidates) {
    if (Test-Path $candidate) { return $candidate }
  }
  throw "找不到 csc.exe（.NET Framework 4.x 编译器）。请确认系统自带 .NET Framework 4.x。"
}

# 优先用 node 下载（走 HTTP_PROXY，TLS 也顺）；没有 node 时退回 Invoke-WebRequest
function Save-RemoteFile {
  param([string]$Url, [string]$Path)
  $node = Get-Command node -ErrorAction SilentlyContinue
  if ($node) {
    $helper = Join-Path $DesktopDir 'download.cjs'
    & $node $helper $Url $Path
    if ($LASTEXITCODE -ne 0) { throw "下载失败：$Url" }
    return
  }

  Warn '未找到 node，改用 Invoke-WebRequest（可能需要代理设置）'
  Invoke-WebRequest -Uri $Url -OutFile $Path -UseBasicParsing
}

# ── 0. 前置检查 ───────────────────────────────────────────────────────────────
Step '检查前置条件'
$Csc = Get-CscPath
Ok "csc: $Csc"

$IndexHtml = Join-Path $DistDir 'index.html'

# 两种打包形态：
#   full   —— 有 dist/ 构建产物：把构建好的前端烘进 exe（最省事，双击即用）
#   server —— 没有 dist/ 但仓库源码齐全：烘入仓库根目录，exe 运行时按 node 版规则
#             （/assets/* → dist/assets，其余 → server/ 里的文件或 index.html）回退。
#             适合「不想先跑构建」的开发机。
$WebRootMode = 'full'
if (-not (Test-Path $IndexHtml)) {
  if (Test-Path (Join-Path $WikiDir 'index.html')) {
    $WebRootMode = 'server'
  }
  else {
    throw "缺少网站产物：$IndexHtml（也找不到 $WikiDir\index.html）。先在 wiki 目录跑 'node scripts/build-local.ts' 或 'pnpm build'。"
  }
}
$WebRoot = if ($WebRootMode -eq 'full') { $DistDir } else { $WikiDir }
if ($WebRootMode -eq 'full') { Ok "网站产物: $DistDir" } else { Warn "没有 dist/，改为烘入仓库根目录: $WikiDir（运行时回退到 dist/assets）" }

# 绿色版要随身带的数据文件（只读接口用），从 wiki/data 打包
$DataDir = Join-Path $WikiDir 'data'
$DataFiles = @('relics.json', 'versions.json')
$MissingData = @($DataFiles | Where-Object { -not (Test-Path (Join-Path $DataDir $_)) })
if ($MissingData.Count -gt 0) { Warn "缺少数据文件：$($MissingData -join ', ')（exe 里 /api/relics 会返回 503）" }
else { Ok "数据文件: $($DataFiles -join ', ')" }

$RuntimeKeys = @(
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
  'HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
  'HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
)
$RuntimeVersion = $null
foreach ($key in $RuntimeKeys) {
  if (Test-Path $key) {
    $RuntimeVersion = (Get-ItemProperty $key).pv
    if ($RuntimeVersion) { break }
  }
}
if ($RuntimeVersion) { Ok "WebView2 Runtime: $RuntimeVersion" }
else { Warn '本机没检测到 WebView2 Runtime —— exe 在这台机器上会提示安装（Windows 10/11 通常已预装）' }

# ── 1. 依赖（NuGet SDK + rcedit），有缓存就跳过 ───────────────────────────────
Step '准备构建依赖（缓存于 desktop/vendors）'
New-Item -ItemType Directory -Force -Path $VendorsDir | Out-Null

$NeedSdk = $Refresh -or -not (Test-Path (Join-Path $SdkDir 'lib\net462\Microsoft.Web.WebView2.WinForms.dll')) -or -not (Test-Path (Join-Path $SdkDir 'runtimes\win-x64\native\WebView2Loader.dll'))
if ($NeedSdk) {
  if (Test-Path $SdkDir) { Remove-Item $SdkDir -Recurse -Force }
  $nupkg = Join-Path $VendorsDir "microsoft.web.webview2.$WebView2Version.nupkg"
  if ($Refresh -or -not (Test-Path $nupkg)) {
    Save-RemoteFile "https://api.nuget.org/v3-flatcontainer/microsoft.web.webview2/$WebView2Version/microsoft.web.webview2.$WebView2Version.nupkg" $nupkg
  }
  Expand-Archive -Path $nupkg -DestinationPath $SdkDir -Force
  Ok "WebView2 SDK $WebView2Version"
}
else { Ok "WebView2 SDK $WebView2Version（缓存）" }

$RceditExe = Join-Path $RceditDir 'bin\rcedit-x64.exe'
if ($Refresh -or -not (Test-Path $RceditExe)) {
  $tgz = Join-Path $VendorsDir 'rcedit.tgz'
  Save-RemoteFile 'https://registry.npmjs.org/rcedit/-/rcedit-5.0.2.tgz' $tgz
  if (Test-Path $RceditDir) { Remove-Item $RceditDir -Recurse -Force }
  New-Item -ItemType Directory -Force -Path $RceditDir | Out-Null
  # tar 解出来是 package/ 一层，摊平到 rcedit/ 下
  tar -xzf $tgz -C $RceditDir
  $Inner = Join-Path $RceditDir 'package'
  if (Test-Path $Inner) {
    Get-ChildItem $Inner -Force | Move-Item -Destination $RceditDir -Force
    Remove-Item $Inner -Force
  }
  if (-not (Test-Path $RceditExe)) { throw "rcedit 解包后仍找不到 $RceditExe" }
  Ok 'rcedit 5.0.2'
}
else { Ok 'rcedit 5.0.2（缓存）' }

# ── 2. 图标 ──────────────────────────────────────────────────────────────────
Step '生成图标'
New-Item -ItemType Directory -Force -Path $AssetsDir | Out-Null
$ToolsExe = Join-Path $AssetsDir 'desktop-tools.exe'
$IconPath = Join-Path $AssetsDir 'warframe.ico'

& $Csc /nologo /target:exe /platform:anycpu /optimize+ /codepage:65001 `
  /out:$ToolsExe /reference:System.dll /reference:System.Core.dll `
  /reference:System.Drawing.dll /reference:Microsoft.CSharp.dll `
  (Join-Path $ToolsDir 'DesktopTools.cs') | Out-Null
if ($LASTEXITCODE -ne 0) { throw '编译构建辅助工具失败' }

& $ToolsExe gen-icon $IconPath
if ($LASTEXITCODE -ne 0) { throw '生成图标失败' }
Ok "图标: $IconPath"

# ── 3. 编译 exe ──────────────────────────────────────────────────────────────
Step '编译桌面版 exe'
if (Test-Path $OutDir) { Remove-Item $OutDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$Exe = Join-Path $OutDir "WarframeRelicDesktop-$VersionTag.exe"

# 站点目录与发版号烘进源码：csc 的 /define 只支持标识符替换（传路径会 CS2029），
# 所以改成生成一个 const 文件。这里用 @"..." 逐字字符串，路径里的 \ 不用转义，
# 只需处理 " 与 $ 两个字符（逐字字符串里 "" 表示一个引号）。
$BuildInfoPath = Join-Path $SrcDir 'BuildInfo.cs'
$Verbatim = $WebRoot -replace '"', '""' -replace '\$', '$$'
$BuildInfo = @"
// <auto-generated>
// 由 desktop/build-desktop.ps1 生成，不要手改（每次构建都会被覆盖）。
// 这里是桌面版 exe 内置的站点目录（$WebRootMode 模式），双击 exe 时会用进程内的 TcpListener 把它服务出去。
// </auto-generated>
internal static partial class BuildInfo
{
    internal const string AppWebRoot = @`"$Verbatim`";
    internal const string AppWebRootMode = `"$WebRootMode`";
    /// <summary>发版号（来自 desktop\version.json），显示在窗口标题与 /api/health</summary>
    internal const string AppVersion = `"$Version`";
}
"@
Set-Content -Path $BuildInfoPath -Value $BuildInfo -Encoding UTF8
Ok "站点目录已烘入: $WebRoot（$WebRootMode）"
Ok "发版号: $Version（四段 $VersionQuad）"

$Sources = @(Get-ChildItem (Join-Path $SrcDir '*.cs') | Sort-Object Name | ForEach-Object { $_.FullName })
if ($Sources.Count -eq 0) { throw "没有找到源码：$SrcDir\*.cs" }

# ── 3.1 打资源包：站点 + 数据 → 一个 zip，运行时解到 %LOCALAPPDATA% ──────────
# 单文件分发的要求：exe 旁边什么都不用带。站点和数据一起压成 warframe.bundle.zip，
# 用 csc 的 /resource: 嵌进 exe；运行时 EmbeddedAssets.Extract 解到
# %LOCALAPPDATA%\WarframeRelicDesktop\bundle-<指纹>\ 再当普通目录服务。
Step '打包站点与数据（单文件资源）'
$BundleStage = Join-Path $env:TEMP ('wfbundle-stage-' + $PID)
$BundlePath = Join-Path $AssetsDir 'warframe.bundle.zip'
if (Test-Path $BundleStage) { Remove-Item $BundleStage -Recurse -Force }
New-Item -ItemType Directory -Force -Path (Join-Path $BundleStage 'site') | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $BundleStage 'data') | Out-Null
Copy-Item (Join-Path $WebRoot '*') (Join-Path $BundleStage 'site') -Recurse -Force
foreach ($name in $DataFiles) {
  $from = Join-Path $DataDir $name
  if (Test-Path $from) { Copy-Item $from (Join-Path $BundleStage 'data') -Force }
}
if (Test-Path $BundlePath) { Remove-Item $BundlePath -Force }
# .NET 4.5+ 的 ZipFile 会写成 UTF-8 文件名（EmbeddedAssets 用 ZipArchive 读，默认按 UTF-8 解）
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($BundleStage, $BundlePath,
  [System.IO.Compression.CompressionLevel]::Optimal, $false)
Remove-Item $BundleStage -Recurse -Force
$BundleSize = (Get-Item $BundlePath).Length
Ok ("资源包: {0}（{1:N0} bytes）" -f (Split-Path $BundlePath -Leaf), $BundleSize)

# ── 3.2 编译 exe（全部资源内嵌，产物只有一个 exe） ───────────────────────────
# .NET Framework 4.x 的 HttpListener 在 System.dll 里（System.Net.HttpListener.dll 是 .NET Core 的），别引用它；
# System.IO.Compression 用于 /api 的 gzip 与解压资源包（框架里就是 System.dll，不用额外引用）。
$CscArgs = @(
  '/nologo', '/target:winexe', '/platform:anycpu', '/optimize+', '/codepage:65001',
  "/win32icon:$IconPath",
  "/out:$Exe",
  '/reference:System.dll',
  '/reference:System.Core.dll',
  '/reference:System.Drawing.dll',
  '/reference:System.Windows.Forms.dll',
  # ZipArchive（EmbeddedAssets 解包用）在 System.IO.Compression.dll 里，不在 System.dll
  '/reference:System.IO.Compression.dll',
  '/reference:System.IO.Compression.FileSystem.dll',
  ('/reference:' + (Join-Path $SdkDir 'lib\net462\Microsoft.Web.WebView2.Core.dll')),
  ('/reference:' + (Join-Path $SdkDir 'lib\net462\Microsoft.Web.WebView2.WinForms.dll')),
  # 托管程序集：运行时 AppDomain.AssemblyResolve 纯内存加载（WebView2Bootstrap）
  ('/resource:' + (Join-Path $SdkDir 'lib\net462\Microsoft.Web.WebView2.Core.dll') + ',Microsoft.Web.WebView2.Core.dll'),
  ('/resource:' + (Join-Path $SdkDir 'lib\net462\Microsoft.Web.WebView2.WinForms.dll') + ',Microsoft.Web.WebView2.WinForms.dll'),
  # 原生 loader：解到 %TEMP% 后 LoadLibrary，让托管 P/Invoke 命中（不能纯内存加载原生 dll）
  ('/resource:' + (Join-Path $SdkDir 'runtimes\win-x64\native\WebView2Loader.dll') + ',webview2loader.dll'),
  # 站点 + 数据
  ('/resource:' + $BundlePath + ',warframe.bundle.zip'),
  # 图标（NativeMethods.LoadAppIcon 从资源读）
  ('/resource:' + $IconPath + ',warframe.ico')
) + $Sources

$CscOutput = & $Csc @CscArgs 2>&1
if ($LASTEXITCODE -ne 0) {
  $CscOutput | ForEach-Object { Write-Host "  $_" -ForegroundColor DarkGray }
  throw '编译桌面版失败'
}
$CscOutput | Where-Object { $_ -match 'warning' } | ForEach-Object { Warn $_ }
Ok "编译通过（$($Sources.Count) 个源文件，5 个内嵌资源）"
Ok "exe: $Exe（$('{0:N0}' -f (Get-Item $Exe).Length) bytes）"

# ── 4. 版本信息（文件属性里显示的名字/版本） ──────────────────────────────────
Step '写入版本信息 + 应用图标'
& $RceditExe $Exe `
  --set-icon $IconPath `
  --set-file-version $VersionQuad `
  --set-product-version $VersionQuad `
  --set-version-string 'FileDescription' "Warframe 资料站（桌面版）$VersionTag" `
  --set-version-string 'ProductName' 'Warframe 资料站' `
  --set-version-string 'CompanyName' 'Warframe Wiki' `
  --set-version-string 'LegalCopyright' '数据来源 warframe.wiki / 灰机 wiki，非官方站点' `
  --set-version-string 'OriginalFilename' (Split-Path $Exe -Leaf)
if ($LASTEXITCODE -ne 0) { Warn 'rcedit 写版本信息失败（不影响运行）' } else { Ok '版本信息已写入' }

# ── 5. 单文件版：不再往 exe 边上放任何 dll / data / dist ─────────────────────
# （站点、数据、WebView2 两个托管 dll、原生 loader、图标全部已内嵌到 exe 资源里）
Step '核对单文件产物'
$Extra = @(Get-ChildItem $OutDir -Force | Where-Object { $_.Name -ne (Split-Path $Exe -Leaf) })
foreach ($item in $Extra) {
  Warn ("产物里还有多余文件：{0}" -f $item.Name)
}
if ($Extra.Count -eq 0) { Ok 'exe 单独成文件，旁边没有依赖' }

# ── 6. 快捷方式 ──────────────────────────────────────────────────────────────
# 默认不生成：单文件分发的诉求就是「拷一个 exe 走」，多一个 .lnk 反而累赘。
if ($NoShortcut) { Write-Host '' } else {
  Step '生成快捷方式（--NoShortcut 可跳过）'
  $Lnk = Join-Path $OutDir 'Warframe 资料站.lnk'
  & $ToolsExe make-shortcut $Lnk $Exe $IconPath 'Warframe 资料站（桌面版）'
  if ($LASTEXITCODE -ne 0) { Warn '快捷方式创建失败（不影响运行）' } else { Ok $Lnk }
}

# ── 7. 汇总 ──────────────────────────────────────────────────────────────────
Step '完成'
Get-ChildItem $OutDir -Recurse -Force | Sort-Object FullName | ForEach-Object {
  $rel = $_.FullName.Substring($OutDir.Length).TrimStart('\')
  if ($_.PSIsContainer) { '  {0,-40} {1,10}' -f ($rel + '\'), '<dir>' }
  else { '  {0,-40} {1,10:N0} bytes' -f $rel, $_.Length }
}
Write-Host ''
Write-Host "  单文件产物        : $Exe" -ForegroundColor DarkGray
Write-Host "  发版号            : $VersionTag（文件版本 $VersionQuad）" -ForegroundColor DarkGray
Write-Host "  内嵌资源          : 站点（$WebRootMode）+ 数据 + Core.dll + WinForms.dll + WebView2Loader.dll + 图标" -ForegroundColor DarkGray
Write-Host "  运行时解压位置    : %LOCALAPPDATA%\WarframeRelicDesktop\bundle-<指纹>\" -ForegroundColor DarkGray
Write-Host "  启动日志          : %LOCALAPPDATA%\WarframeRelicDesktop\startup.log（不可写时退到 %TEMP%）" -ForegroundColor DarkGray
Write-Host "  分发方式          : 只拷 $(Split-Path $Exe -Leaf) 即可（需系统装有 WebView2 Runtime）" -ForegroundColor DarkGray
Write-Host "  下一版            : 改 desktop\version.json 的 version 再构建即可" -ForegroundColor DarkGray
