// 下载并解压 Go 工具链到 .tools/go，供本仓库构建使用。
//
// 工具链不进 git（.gitignore 已排除 .tools/），换机器时跑一次即可：
//   node scripts/setup-go.mjs            # 缺什么装什么
//   node scripts/setup-go.mjs --force    # 重新解压
//   GO_VERSION=1.27.4 node scripts/setup-go.mjs
//
// 装好后用 scripts/go-env.ps1 加载环境变量。
import { spawnSync } from 'node:child_process'
import { createWriteStream, existsSync, mkdirSync, rmSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const tools = join(root, '.tools')
const goroot = join(tools, 'go')
const goExe = join(goroot, 'bin', process.platform === 'win32' ? 'go.exe' : 'go')
const version = process.env.GO_VERSION ?? '1.27.4'
const force = process.argv.includes('--force')

if (existsSync(goExe) && !force) {
  console.log('.tools/go 已存在，跳过下载：' + goExe)
  process.exit(0)
}

const osName = process.platform === 'win32' ? 'windows' : process.platform
const arch = process.arch === 'arm64' ? 'arm64' : 'amd64'
const ext = process.platform === 'win32' ? 'zip' : 'tar.gz'
const archive = `go${version}.${osName}-${arch}.${ext}`
const url = `https://go.dev/dl/${archive}`
const zipPath = join(tools, archive)

if (!existsSync(tools)) mkdirSync(tools, { recursive: true })

if (!existsSync(zipPath)) {
  console.log('下载 ' + url)
  const started = Date.now()
  const res = await fetch(url, { redirect: 'follow' })
  if (!res.ok) {
    console.error(`HTTP ${res.status} ${res.statusText} — 检查版本号是否存在：${url}`)
    process.exit(1)
  }
  await pipeline(Readable.fromWeb(res.body), createWriteStream(zipPath))
  console.log(`完成 ${(statSync(zipPath).size / 1024 / 1024).toFixed(1)} MB，${((Date.now() - started) / 1000).toFixed(1)} 秒`)
}

console.log('解压到 ' + tools)
// Windows 自带 bsdtar，能解 zip；带管道会撞沙箱限制，所以直接继承 stdio。
const args = ext === 'zip' ? ['-xf', zipPath, '-C', tools] : ['-xzf', zipPath, '-C', tools]
const r = spawnSync('tar', args, { stdio: 'inherit' })
if (r.status !== 0) {
  console.error('解压失败，tar 退出码 ' + String(r.status) + '（' + String(r.error ?? '') + '）')
  process.exit(1)
}
rmSync(zipPath, { force: true })

if (!existsSync(goExe)) {
  console.error('解压后找不到 ' + goExe)
  process.exit(1)
}
const v = spawnSync(goExe, ['version'], { encoding: 'utf8' })
console.log((v.stdout ?? '').trim() || '已安装')
