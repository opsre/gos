import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const loginViewURL = new URL('../src/views/login/LoginView.vue', import.meta.url)
const source = readFileSync(loginViewURL, 'utf8')

test('legacy credential links are scrubbed, not used for login', () => {
  const router = readFileSync(new URL('../src/router/index.ts', import.meta.url), 'utf8')
  assert.match(router, /to\.name === 'login'[\s\S]*delete query\.username[\s\S]*delete query\.password[\s\S]*replace: true/)
  assert.doesNotMatch(source, /route\.query\.(?:username|password)|onMounted|URLSearchParams/)
  assert.equal(source.match(/handleSubmit\(/g)?.length, 1, 'only the function declaration, no automatic invocation')
})

test('manual login retains form validation and internal redirects', () => {
  assert.match(source, /validate\(\)[\s\S]*authStore\.login\(formState\.username, formState\.password\)/)
  assert.match(source, /@click="handleSubmit"/)
  assert.match(source, /@keyup\.enter="handleSubmit"/)
  assert.match(source, /!redirect\.startsWith\('\/'\).*redirect\.startsWith\('\/\/'\).*redirect\.includes\('\\\\'\)/)
  assert.match(source, /router\.replace\('\/applications'\)\s+return[\s\S]*router\.replace\(redirect \|\| '\/applications'\)/)
})
