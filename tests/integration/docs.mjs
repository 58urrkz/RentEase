import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

// Only report the file and line. Never copy a possible secret into CI logs.
const credential = /(?:激活码|初始化码|邀请码|恢复码|数据库密码|运营密码|SETUP_CODE|DB_PASSWORD|Admin|Support)/i
const generatedValue = /(?<![a-z0-9])(?:[a-f0-9]{32}|[a-f0-9]{64}|[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12})(?![a-z0-9])/i
const hasCredential = line => credential.test(line) && generatedValue.test(line)
const privatePath = path => /(^|\/)(?:\.local|backups|uploads)\//.test(path) ||
  /(?:\.(?:env|pem|key|pfx|p12|age|gpg|bundle|sql\.sha256)|(?:^|\/)operators[^/]*\.json)$/i.test(path) ||
  (/(^|\/)\.env(?:\.[^/]+)?$/.test(path) && !/(^|\/)\.env\.example$/.test(path))

assert(hasCredential('激活码在第二行 ' + 'a'.repeat(32) + '。'))
assert(hasCredential('SETUP_CODE=' + 'f'.repeat(64)))
assert(!hasCredential('请私下查看 SETUP_CODE。'))
assert(privatePath('.local/operators.json'))
assert(privatePath('.local/.env.example'))
assert(privatePath('deploy/.env.staging'))
assert(privatePath('deploy/staging.env'))
assert(privatePath('backup.sql.sha256'))
assert(privatePath('operators.json'))
assert(!privatePath('backend/migrations/platform_001.sql'))
assert(!privatePath('.env.example'))

const root = fileURLToPath(new URL('../../', import.meta.url))
const tracked = execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8' }).split('\0').filter(Boolean)
let checked = 0
for (const path of tracked) {
  if (privatePath(path)) throw new Error('Private configuration, uploads or backups tracked by Git')
  const source = readFileSync(root + path, 'utf8')
  if (/-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:github_pat_|gh[pousr]_)[A-Za-z0-9_]{30,}|(?:AKIA|ASIA)[A-Z0-9]{16}|https?:\/\/[^\s/:@]+:[^\s/@]+@/i.test(source)) {
    throw new Error(path + ' possible private key, token or embedded password')
  }
  if (!/\.(md|csv)$/i.test(path) && path !== '.env.example') continue
  const lines = source.split(/\r?\n/)
  lines.forEach((line, index) => {
    if (hasCredential(line)) throw new Error(path + ':' + (index + 1) + ' possible embedded credential')
  })
  checked++
}
assert(checked > 0, 'No tracked documentation checked')
console.log('Checked ' + checked + ' documents and examples, plus private file paths.')
