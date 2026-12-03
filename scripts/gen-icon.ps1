# 生成应用图标 resources/icon.ico（多尺寸 PNG-ICO）。
#
# 为什么用 PowerShell + System.Drawing：Windows 自带，能直接画文字与渐变，
# 不引入图像库、不需要浏览器。图标设计沿用 v1 桌面版：深色圆角渐变块 + 金色 W。
#
# 用法：pwsh -NoProfile -File scripts\gen-icon.ps1 [-Out resources\icon.ico]

param(
    [string]$Out = ''
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

$root = Split-Path $PSScriptRoot -Parent
if ($Out -eq '') { $Out = Join-Path $root 'resources\icon.ico' }
$Out = [System.IO.Path]::GetFullPath($Out)

$sizes = @(16, 24, 32, 48, 64, 128, 256)
$gold = [System.Drawing.Color]::FromArgb(242, 226, 178, 88)
$edge = [System.Drawing.Color]::FromArgb(150, 226, 178, 88)
$bgTop = [System.Drawing.Color]::FromArgb(38, 42, 58)
$bgBottom = [System.Drawing.Color]::FromArgb(18, 20, 28)

function New-RoundedPath([System.Drawing.RectangleF]$rect, [single]$radius) {
    $path = New-Object System.Drawing.Drawing2D.GraphicsPath
    $d = $radius * 2
    $path.AddArc($rect.X, $rect.Y, $d, $d, 180, 90)
    $path.AddArc($rect.Right - $d, $rect.Y, $d, $d, 270, 90)
    $path.AddArc($rect.Right - $d, $rect.Bottom - $d, $d, $d, 0, 90)
    $path.AddArc($rect.X, $rect.Bottom - $d, $d, $d, 90, 90)
    $path.CloseFigure()
    return $path
}

function New-IconPng([int]$size) {
    $bmp = New-Object System.Drawing.Bitmap $size, $size, ([System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    try {
        $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
        $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
        $g.Clear([System.Drawing.Color]::Transparent)

        $pad = [single]([Math]::Max(1, $size * 0.03))
        $rect = New-Object System.Drawing.RectangleF $pad, $pad, ($size - $pad * 2), ($size - $pad * 2)
        $radius = [single]([Math]::Max(2, $size * 0.22))

        $path = New-RoundedPath $rect $radius
        try {
            $brush = New-Object System.Drawing.Drawing2D.LinearGradientBrush $rect, $bgTop, $bgBottom, ([single]60)
            try { $g.FillPath($brush, $path) } finally { $brush.Dispose() }

            if ($size -ge 32) {
                $pen = New-Object System.Drawing.Pen $edge, ([single]([Math]::Max(1, $size * 0.028)))
                try { $g.DrawPath($pen, $path) } finally { $pen.Dispose() }
            }
        } finally { $path.Dispose() }

        $drewText = $false
        try {
            $family = New-Object System.Drawing.FontFamily 'Segoe UI'
            try {
                $font = New-Object System.Drawing.Font $family, ([single]($size * 0.62)), ([System.Drawing.FontStyle]::Bold), ([System.Drawing.GraphicsUnit]::Pixel)
                try {
                    $layout = New-Object System.Drawing.StringFormat
                    try {
                        $layout.Alignment = [System.Drawing.StringAlignment]::Center
                        $layout.LineAlignment = [System.Drawing.StringAlignment]::Center
                        $textBrush = New-Object System.Drawing.SolidBrush $gold
                        try {
                            $box = New-Object System.Drawing.RectangleF 0, ([single]($size * 0.02)), $size, $size
                            $g.DrawString('W', $font, $textBrush, $box, $layout)
                            $drewText = $true
                        } finally { $textBrush.Dispose() }
                    } finally { $layout.Dispose() }
                } finally { $font.Dispose() }
            } finally { $family.Dispose() }
        } catch {
            $drewText = $false
        }

        if (-not $drewText) {
            # 字体缺失时退化成几何图形，至少不是空图标
            $b = New-Object System.Drawing.SolidBrush $gold
            try { $g.FillRectangle($b, [single]($size * 0.25), [single]($size * 0.25), [single]($size * 0.5), [single]($size * 0.5)) } finally { $b.Dispose() }
        }

        $ms = New-Object System.IO.MemoryStream
        try {
            $bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
            $bytes = $ms.ToArray()
        } finally { $ms.Dispose() }
        # -NoEnumerate：PowerShell 默认会把 byte[] 逐元素送进管道，那样调用方
        # 拿到的是 133 个独立的 Byte，而不是一个 byte[]。
        Write-Output -NoEnumerate $bytes
    } finally {
        $g.Dispose()
        $bmp.Dispose()
    }
}

$pngs = @()
foreach ($size in $sizes) { $pngs += , (New-IconPng $size) }

$dir = Split-Path $Out -Parent
if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }

$fs = [System.IO.File]::Open($Out, [System.IO.FileMode]::Create)
try {
    $w = New-Object System.IO.BinaryWriter $fs
    $w.Write([uint16]0)             # reserved
    $w.Write([uint16]1)             # type = icon
    $w.Write([uint16]$pngs.Count)   # 图像数量

    $offset = 6 + 16 * $pngs.Count
    for ($i = 0; $i -lt $pngs.Count; $i++) {
        $size = $sizes[$i]
        $data = $pngs[$i]
        $dim = if ($size -ge 256) { 0 } else { $size }
        $w.Write([byte]$dim)        # 宽（0 表示 256）
        $w.Write([byte]$dim)        # 高
        $w.Write([byte]0)           # 调色板
        $w.Write([byte]0)           # reserved
        $w.Write([uint16]1)         # color planes
        $w.Write([uint16]32)        # 位深
        $w.Write([uint32]$data.Length)
        $w.Write([uint32]$offset)
        $offset += $data.Length
    }
    foreach ($data in $pngs) { $w.Write($data) }
    $w.Flush()
} finally { $fs.Dispose() }

$info = Get-Item $Out
Write-Host "icon → $($info.FullName)  ($($sizes.Count) sizes, $($info.Length) bytes)"
