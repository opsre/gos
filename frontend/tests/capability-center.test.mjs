import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const source = path => readFileSync(new URL(path, import.meta.url), 'utf8')
const route = source('../src/router/index.ts')
const layout = source('../src/layouts/AppLayout.vue')
const api = source('../src/api/capability.ts')
const view = source('../src/views/capability/CapabilityCenterView.vue')

test('capability center has a permission-gated route and navigation', () => {
  assert.match(route, /path: '\/components\/capabilities',[\s\S]*?permission: 'capability\.view'/)
  assert.match(layout, /hasPermission\('capability\.view'\)/)
  assert.match(layout, /v-if="canViewCapabilities" key="capability-center"/)
})

test('catalog only reads contracts and authorized bindings', () => {
  assert.match(api, /http\.get<Capability\[\]>/)
  assert.doesNotMatch(api, /http\.(put|post|delete)|CredentialRef/)
  assert.match(view, /selected\.Adapters/)
  assert.match(view, /selected\.Bindings/)
  assert.doesNotMatch(view, /v-html/)
})
