$ErrorActionPreference = 'Stop'
$node = 'C:\Users\ghlls\.dsh\dsh-runtimes\dsh-next-primary-runtime\dependencies\node\bin\node.exe'
$dir  = 'E:\AGENT\warframe\wiki'

# 若已有监听则先停掉旧进程
$old = Get-NetTCPConnection -State Listen -LocalPort 8080 -ErrorAction SilentlyContinue
foreach ($c in $old) { Stop-Process -Id $c.OwningProcess -Force -ErrorAction SilentlyContinue }
Start-Sleep -Milliseconds 800

$out = Join-Path $dir 'serve.log'
$p = Start-Process -FilePath $node `
     -ArgumentList @('serve.mjs', '8080') `
     -WorkingDirectory $dir `
     -WindowStyle Hidden `
     -RedirectStandardOutput $out `
     -RedirectStandardError  (Join-Path $dir 'serve.err.log') `
     -PassThru
"launched pid=$($p.Id) node=$node"

$ok = $false
for ($i = 0; $i -lt 30; $i++) {
    Start-Sleep -Milliseconds 500
    if (-not (Get-Process -Id $p.Id -ErrorAction SilentlyContinue)) { break }
    $r = curl.exe -s -o NUL -w '%{http_code}' --max-time 3 http://127.0.0.1:8080/ 2>$null
    if ($r -eq '200') { $ok = $true; break }
}
"first-probe-200=$ok after $($i * 0.5)s"
if (-not $ok) {
    "--- serve.err.log ---"
    Get-Content (Join-Path $dir 'serve.err.log') -Tail 20 -ErrorAction SilentlyContinue
    "--- serve.log ---"
    Get-Content $out -Tail 20 -ErrorAction SilentlyContinue
    exit 1
}
"alive: $([bool](Get-Process -Id $p.Id -ErrorAction SilentlyContinue))"
