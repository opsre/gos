import test from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { posix } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const read = name => readFileSync(posix.join(root, name), 'utf8')
const git = (args, input) => execFileSync('git', args, { cwd: root, input, encoding: 'utf8' })
const files = new Set(git(['ls-files', '-z', '--cached'])
  .split('\0').filter(name => name && existsSync(posix.join(root, name))))

test('shared instructions and editor configuration are available in a fresh checkout', () => {
  for (const name of ['AGENTS.md', 'frontend/AGENTS.md', 'internal/AGENTS.md', 'CONTRIBUTING.md',
    'CLAUDE.md', 'GEMINI.md', 'QWEN.md', '.github/copilot-instructions.md', '.cursor/rules/gos.mdc']) {
    assert.ok(files.has(name), name)
    if (name !== 'AGENTS.md') assert.match(read(name), /AGENTS\.md/, name)
  }
  for (const name of ['.vscode/settings.json', '.vscode/extensions.json']) {
    assert.ok(files.has(name), name)
    JSON.parse(read(name))
  }
})

test('Markdown inline links point to repository files with exact casing', () => {
  const failures = []
  const directories = new Set()
  for (const file of files) {
    for (let dir = posix.dirname(file); dir !== '.'; dir = posix.dirname(dir)) directories.add(dir)
  }
  for (const file of files) {
    if (!file.endsWith('.md')) continue
    for (const [, angle, plain] of read(file).matchAll(/\]\((?:<([^>]+)>|([^\s)]+))(?:\s+"[^"]*")?\)/g)) {
      const path = (angle || plain).split(/[?#]/)[0]
      if (!path || /^(?:https?:|mailto:)/i.test(path)) continue
      const target = posix.join(posix.dirname(file), decodeURIComponent(path)).replace(/\/$/, '')
      if (/^(?:\/|[A-Za-z]:|\\)/.test(path) || (!files.has(target) && !directories.has(target))) {
        failures.push(file + ' → ' + path)
      }
    }
  }
  assert.deepEqual(failures, [])
})

test('private settings and local artifacts are excluded from Git and Docker', () => {
  const local = ['.env', '.env.local', 'frontend/.env.development.local', 'configs/config.local.private.json',
    'configs/config.production.private.json', 'configs/config.runtime.json', 'data/demo.db', 'data/demo.db-wal',
    'frontend/dist.zip', '.idea/workspace.xml', '.idea/modules.xml', '.vscode/launch.json', '.codex/config.toml', '.cursor/settings.json']
  const ignored = git(['check-ignore', '--no-index', '--stdin'], local.join('\n') + '\n').trim().split(/\r?\n/)
  assert.deepEqual(ignored, local)
  for (const path of local) assert.ok(!files.has(path), path)
  const dockerIgnore = read('.dockerignore').split(/\r?\n/)
  for (const pattern of ['**/.env', '**/.env.*', 'configs/*.private.json', 'configs/config.runtime.json',
    'data', 'frontend/dist.zip', '.idea', '.codex', '!frontend/.env.production']) {
    assert.ok(dockerIgnore.includes(pattern), pattern)
  }
})

test('configuration templates have no usable initial passwords or encryption keys', () => {
  const env = read('.env.example').split(/\r?\n/)
  for (const key of ['GOS_MYSQL_PASSWORD', 'GOS_MYSQL_ROOT_PASSWORD', 'GOS_AUTH_ADMIN_PASSWORD', 'GOS_SECURITY_ENCRYPTION_KEY']) {
    const matches = env.filter(line => line.startsWith(key + '='))
    assert.ok(matches.length === 1 && matches[0] === key + '=', key)
  }
  for (const file of ['configs/config.local.json', 'configs/config.production.json']) {
    const cfg = JSON.parse(read(file))
    assert.ok(cfg.auth.admin_password === '' && cfg.security.encryption_key === '', file)
  }
})
