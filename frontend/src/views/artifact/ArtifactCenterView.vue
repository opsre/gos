<script setup lang="ts">
import { AppstoreOutlined, FileOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import dayjs from 'dayjs'
import { artifactApps, getArtifactOrigins, listArtifacts, type ArtifactOrigin } from '../../api/artifactV2'
import { extractHTTPErrorMessage, isHTTPStatus } from '../../utils/http-error'

const apps = ref<{ label: string; value: string }[]>([])
const app = ref<string>()
const filters = reactive({ type: '', source: '', version: '' })
let applied = { ...filters }
const rows = ref<ArtifactOrigin[]>([])
const busy = ref(false)
const error = ref('')
const next = ref('')
const cursors = ref([''])
const selected = ref<ArtifactOrigin>()
const related = ref<ArtifactOrigin[]>([])
const more = ref('')
const detailBusy = ref(false)
const detailError = ref('')
let request = 0
let detailRequest = 0
const status: Record<string, [string, string]> = {
  verified: ['已核验', 'green'], pending: ['待核验', 'blue'], missing_digest: ['缺少摘要', 'orange'],
  mismatch: ['内容不符', 'red'], unavailable: ['不可访问', 'red'], untrusted: ['证据不足', 'orange'],
  content_matched: ['内容一致 · 待验来源', 'blue'], disabled: ['已停用', 'default'], expired: ['证据已过期', 'orange'],
}
function digest(row: ArtifactOrigin) {
  return row.output.type === 'image' ? row.output.digest : row.output.sha256 && 'sha256:' + row.output.sha256
}
function source(row: ArtifactOrigin) {
  return row.source.kind === 'ci' ? 'CI · ' + row.source.attemptId : '外部 · ' + row.source.batchId
}
function message(e: unknown) {
  return isHTTPStatus(e, 403) ? '没有查看该应用制品的权限' : extractHTTPErrorMessage(e, '读取失败，请重试')
}
function close() {
  detailRequest++
  selected.value = undefined
  related.value = []
  more.value = ''
  detailError.value = ''
  detailBusy.value = false
}
async function load(history = ['']) {
  close()
  const seq = ++request
  error.value = ''
  busy.value = true
  rows.value = []
  next.value = ''
  try {
    if (!apps.value.length) {
      const options = await artifactApps()
      if (seq !== request) return
      apps.value = options
      app.value = options[0]?.value
    }
    if (!app.value) return
    const result = await listArtifacts(app.value, { ...applied, after: history[history.length - 1], limit: 20 })
    if (seq !== request) return
    rows.value = result.items
    next.value = result.next || ''
    cursors.value = history
  } catch (e) {
    if (seq === request) error.value = message(e)
  } finally {
    if (seq === request) busy.value = false
  }
}
function search() {
  applied = { ...filters, version: filters.version.trim() }
  void load()
}
async function origins() {
  const row = selected.value
  if (!app.value || !row?.artifactId || detailBusy.value) return
  const seq = ++detailRequest
  detailBusy.value = true
  detailError.value = ''
  try {
    const page = await getArtifactOrigins(app.value, row.artifactId, more.value)
    if (seq !== detailRequest) return
    related.value.push(...page.items)
    more.value = page.next || ''
  } catch (e) {
    if (seq === detailRequest) detailError.value = message(e)
  } finally {
    if (seq === detailRequest) detailBusy.value = false
  }
}
function inspect(row: ArtifactOrigin) {
  close()
  selected.value = row
  void origins()
}
onMounted(search)
onBeforeUnmount(() => { request++; close() })
</script>

<template>
  <section class="catalog">
    <div class="page-header">
      <div class="page-title">制品目录</div>
      <a-button :loading="busy" @click="load(cursors)"><template #icon><ReloadOutlined /></template>刷新</a-button>
    </div>
    <form class="filters" @submit.prevent="search">
      <a-select v-model:value="app" aria-label="应用" placeholder="选择应用" show-search
        option-filter-prop="label" :options="apps" @change="search" />
      <a-select v-model:value="filters.type" aria-label="类型" :options="[
        { value: '', label: '全部类型' }, { value: 'image', label: '镜像' }, { value: 'file', label: '文件' },
      ]" />
      <a-select v-model:value="filters.source" aria-label="来源" :options="[
        { value: '', label: '全部来源' }, { value: 'ci', label: 'CI 构建' }, { value: 'external', label: '外部导入' },
      ]" />
      <a-input v-model:value="filters.version" aria-label="版本" placeholder="版本标签（精确匹配）" allow-clear />
      <a-button type="primary" html-type="submit" :disabled="!app || busy"><template #icon><SearchOutlined /></template>查询</a-button>
    </form>

    <a-alert v-if="error" type="error" show-icon :message="error">
      <template #action><a-button size="small" @click="search">重试</a-button></template>
    </a-alert>
    <a-spin v-else :spinning="busy">
      <div v-if="rows.length" class="records">
        <button v-for="row in rows" :key="row.id" class="record" type="button" @click="inspect(row)">
          <span class="mark" :class="row.output.type">
            <AppstoreOutlined v-if="row.output.type === 'image'" /><FileOutlined v-else />
          </span>
          <span class="name">
            <strong>{{ row.output.name }}</strong>
            <small>{{ row.output.type === 'image' ? '镜像' : row.output.format.toUpperCase() }} · {{ row.output.version || '无版本标签' }}</small>
          </span>
          <span class="origin">{{ source(row) }}<small>{{ row.output.repositoryId }}</small></span>
          <code :title="digest(row)">{{ digest(row)?.slice(0, 19) || '未提供摘要' }}</code>
          <span><a-tag :color="status[row.state]?.[1]">{{ status[row.state]?.[0] || '未知状态' }}</a-tag></span>
          <span class="time">{{ dayjs(row.createdAt).format('YYYY-MM-DD HH:mm') }}</span>
        </button>
      </div>
      <a-empty v-else-if="!busy" :description="app ? '没有符合条件的制品' : '暂无已授权且已绑定仓库的应用'" />
      <div v-else class="placeholder" />
      <div v-if="rows.length || cursors.length > 1" class="pager">
        <span>第 {{ cursors.length }} 页 · 本页 {{ rows.length }} 条产出</span>
        <a-button :disabled="busy || cursors.length < 2" @click="load(cursors.slice(0, -1))">上一页</a-button>
        <a-button :disabled="busy || !next" @click="load([...cursors, next])">下一页</a-button>
      </div>
    </a-spin>

    <a-drawer title="制品详情" :open="!!selected" width="min(520px, 100vw)" @close="close">
      <template v-if="selected">
        <h3 class="wrap">{{ selected.output.name }}</h3>
        <dl>
          <dt>状态</dt><dd>{{ status[selected.state]?.[0] || '未知状态' }}</dd>
          <dt>版本</dt><dd>{{ selected.output.version || '未提供' }}</dd>
          <dt>制品 ID</dt><dd>{{ selected.artifactId || '待补证' }}</dd>
          <dt>摘要</dt><dd><code>{{ digest(selected) || '未提供' }}</code></dd>
          <dt>仓库</dt><dd>{{ selected.output.repositoryId }}</dd>
          <dt>位置</dt><dd>{{ selected.output.type === 'image' ? selected.output.path : selected.output.objectKey }}</dd>
          <template v-if="selected.output.type === 'file'">
            <dt>对象版本</dt><dd>{{ selected.output.objectVersion || '未提供' }}</dd>
            <dt>大小</dt><dd>{{ selected.output.sizeBytes == null ? '未知' : selected.output.sizeBytes + ' B' }}</dd>
          </template>
          <template v-else><dt>平台</dt><dd>{{ selected.output.platform || '未提供' }}</dd></template>
          <dt>来源</dt><dd>{{ source(selected) }}</dd>
          <dt>代码修订</dt><dd>{{ selected.source.revision || '未提供' }}</dd>
          <dt>登记人</dt><dd>{{ selected.actorId }}</dd>
          <dt>登记时间</dt><dd>{{ dayjs(selected.createdAt).format('YYYY-MM-DD HH:mm:ss') }}</dd>
        </dl>
        <template v-if="selected.artifactId">
          <h3>同一内容的来源</h3>
          <div v-for="row in related" :key="row.id" class="related">
            <strong>{{ source(row) }}</strong> · {{ row.output.version || '无版本标签' }}
            <small>{{ row.output.name }} · {{ row.output.repositoryId }} · {{ status[row.state]?.[0] }}</small>
          </div>
          <a-alert v-if="detailError" type="error" :message="detailError" />
          <a-button v-if="more || detailBusy || detailError" :loading="detailBusy" @click="origins">{{ detailError ? '重试' : '加载更多来源' }}</a-button>
        </template>
      </template>
    </a-drawer>
  </section>
</template>

<style scoped>
.catalog { min-width: 0; display: grid; gap: 18px; align-content: start; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin: 0; }
.filters { display: grid; gap: 10px; grid-template-columns: 2fr 1fr 1fr 1.6fr auto; }
.filters > *, .records, .record > * { min-width: 0; }
.records { border: 1px solid #e3e9f1; border-radius: 10px; overflow: hidden; }
.record { display: grid; width: 100%; grid-template-columns: 36px 1.4fr 1.1fr 1fr 128px 130px; gap: 16px; align-items: center; background: #fff; border: 0; text-align: left; padding: 16px; color: #263955; cursor: pointer; }
.record + .record { border-top: 1px solid #edf0f5; }
.record:hover { background: #f7faff; }
.record:focus-visible { outline: 2px solid #1677ff; outline-offset: -2px; }
.mark { display: grid; place-items: center; height: 36px; border-radius: 8px; background: #e8f6ef; color: #087958; font-size: 18px; }
.image { background: #eaf2ff; color: #2162c8; }
.name, .origin, .record code, .wrap, dd, .related { overflow-wrap: anywhere; }
small { display: block; margin-top: 4px; }
small, .time, .pager, dt { color: #61738c; font-size: 12px; }
code { font-size: 12px; color: #375573; }
.pager { display: flex; align-items: center; justify-content: flex-end; gap: 10px; margin-top: 16px; flex-wrap: wrap; }
.placeholder { height: 160px; }
dl { display: grid; grid-template-columns: 76px 1fr; gap: 12px; margin: 20px 0 24px; }
dd { margin: 0; }
.related { padding: 12px 0; border-top: 1px solid #edf0f5; }
@media (max-width: 1100px) {
  .record { grid-template-columns: 36px 1fr 1fr; gap: 10px; }
  .mark { grid-row: span 3; align-self: start; }
  .time { grid-column: 2 / -1; }
  .filters { grid-template-columns: 1fr 1fr; }
  .filters > :first-child { grid-column: 1 / -1; }
}
@media (max-width: 650px) {
  .record { grid-template-columns: 32px minmax(0, 1fr); padding: 12px; }
  .mark { grid-row: span 5; }
  .record > :not(.mark) { grid-column: 2; }
  .filters { grid-template-columns: minmax(0, 1fr); }
}
</style>
