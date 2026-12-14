import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (file) => readFileSync(new URL('../src/' + file, import.meta.url), 'utf8')
const view = read('views/artifact/ArtifactCenterView.vue')
const api = read('api/artifactV2.ts')

test('independent catalog filters by app, type, source and version on the server', () => {
  assert.match(api, /\/api\/v2\/artifact-apps/)
  assert.match(api, /\/api\/v2\/apps\/.*\/artifacts`/)
  for (const field of ['type', 'source', 'version']) assert.ok(view.includes('filters.' + field))
  assert.match(view, /listArtifacts\(app.value, \{ \.\.\.applied, after:/)
  assert.doesNotMatch(view + api, /release-order-metadata|release_order_id|window\.open|<iframe/)
})

test('catalog and detail use independent request guards and stable cursors', () => {
  assert.match(view, /seq !== request/)
  assert.match(view, /seq !== detailRequest/)
  assert.match(view, /onBeforeUnmount/)
  assert.match(view, /getArtifactOrigins\(app.value, row.artifactId/)
  assert.match(view, /cursors.slice\(0, -1\)/)
  assert.match(view, /<button v-for="row in rows" :key="row.id"/)
  assert.match(view, /focus-visible/)
  assert.match(view, /max-width: 650px/)
})

test('untrusted states and missing data stay visible without pretending to be deployable', () => {
  for (const state of ['untrusted', 'missing_digest', 'mismatch', 'expired', 'unavailable', 'disabled', 'content_matched']) {
    assert.ok(view.includes(state + ':'))
  }
  assert.match(view, /sizeBytes == null/)
  assert.match(view, /没有符合条件的制品/)
  assert.match(view, /没有查看该应用制品的权限/)
  assert.match(read('router/index.ts'), /path: '\/artifacts',[\s\S]*?permission: 'artifact.view'/)
  assert.match(read('layouts/AppLayout.vue'), /hasPermission\('artifact.view'\)/)
  assert.doesNotMatch(view, /v-html/)
})
