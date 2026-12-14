<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ReloadOutlined, RightOutlined } from '@ant-design/icons-vue'
import { listCapabilities, type Capability, type Features } from '../../api/capability'
import { extractHTTPErrorMessage, isHTTPStatus } from '../../utils/http-error'

const rows = ref<Capability[]>([])
const selected = ref<Capability>()
const busy = ref(false)
const error = ref('')
const search = ref('')
const category = ref('')
const types: Record<string, string> = {
  build: '构建', deploy: '部署', check: '检查', approval: '审批', notification: '通知',
}
const adapters: Record<string, string> = { jenkins: 'Jenkins', gitops: 'GitOps + ArgoCD', agent: 'GOS Agent' }
const options = computed(() => [
  { label: '全部类别', value: '' },
  ...Object.entries(types).filter(([key]) => rows.value.some(r => r.Contract.Category === key))
    .map(([value, label]) => ({ value, label })),
])
const visible = computed(() => rows.value.filter(({ Contract: c, Adapters }) => {
  const text = [c.Title, c.Ref.Key, ...Adapters.map(a => adapters[a.Name] || a.Name)].join(' ').toLowerCase()
  return (!category.value || category.value === c.Category) && text.includes(search.value.trim().toLowerCase())
}))
const groups = computed(() => {
  const item = selected.value?.Contract
  if (!item) return []
  return [item.Inputs, item.Outputs].map((schema, i) => ({
    title: i ? '输出' : '输入',
    fields: [
      ...(schema.Fields ?? []).map(f => ({
        key: f.Key, type: f.Choices?.join(' / ') || f.Type, optional: f.Optional,
      })),
      ...(schema.Artifacts ?? []).map(a => ({
        key: a.Name, type: a.Kind === 'image' ? ['镜像', a.Platform].filter(Boolean).join(' · ') : '文件 · ' + a.Format.toUpperCase(), optional: a.Optional,
      })),
    ],
  }))
})
function operations(f: Features) {
  return [f.Observe && '查询', f.Logs && '日志', f.Cancel && '取消', f.Reconcile && '核对'].filter(Boolean).join('、') || '无附加操作'
}
async function refresh() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  selected.value = undefined
  rows.value = []
  try {
    rows.value = await listCapabilities()
  } catch (e) {
    error.value = isHTTPStatus(e, 403) ? '没有查看能力中心的权限' : extractHTTPErrorMessage(e, '能力列表加载失败')
  } finally {
    busy.value = false
  }
}
onMounted(refresh)
</script>

<template>
  <section class="capabilities">
    <header class="page-header">
      <div class="page-title">能力中心</div>
      <a-button :loading="busy" @click="refresh"><template #icon><ReloadOutlined /></template>刷新</a-button>
    </header>
    <div class="toolbar">
      <a-input-search v-model:value="search" aria-label="搜索能力" placeholder="搜索能力名称、标识或适配器" allow-clear />
      <a-select v-model:value="category" aria-label="能力类别" :options="options" />
    </div>
    <a-alert v-if="error" show-icon type="error" :message="error">
      <template #action><a-button size="small" @click="refresh">重试</a-button></template>
    </a-alert>
    <a-spin v-else :spinning="busy">
      <div v-if="visible.length" class="list">
        <button v-for="row in visible" :key="row.Contract.Ref.Key + ':' + row.Contract.Ref.Version"
          type="button" class="entry" @click="selected = row">
          <span><a-tag color="blue">{{ types[row.Contract.Category] }}</a-tag></span>
          <span><strong>{{ row.Contract.Title }}</strong><small>{{ row.Contract.Ref.Key }} · {{ row.Contract.Ref.Version }}</small></span>
          <span>{{ row.Adapters.map(a => adapters[a.Name] || a.Name).join(' / ') || '平台内置' }}</span>
          <span class="muted">{{ row.Bindings.length ? row.Bindings.length + ' 个可见绑定' : '暂无可见绑定' }}</span>
          <RightOutlined />
        </button>
      </div>
      <a-empty v-else-if="!busy" :description="rows.length ? '未找到符合条件的能力' : '暂无可见能力'" />
      <div v-else class="loading" />
    </a-spin>

    <a-drawer :open="!!selected" :width="'min(520px, 100vw)'" :title="selected?.Contract.Title" @close="selected = undefined">
      <article v-if="selected" class="details">
        <code>{{ selected.Contract.Ref.Key }} · {{ selected.Contract.Ref.Version }}</code>
        <section v-for="group in groups" :key="group.title">
          <h3>{{ group.title }}</h3>
          <p v-if="!group.fields.length" class="muted">无</p>
          <div v-for="field in group.fields" :key="field.key" class="field">
            <code>{{ field.key }}</code><span>{{ field.type }}</span><span>{{ field.optional ? '可选' : '必需' }}</span>
          </div>
        </section>
        <h3>适配器支持范围</h3>
        <p class="muted">仅表示支持的操作，不代表实例在线或已授权执行。</p>
        <p v-if="!selected.Adapters.length">平台内置</p>
        <p v-for="a in selected.Adapters" :key="a.Name">{{ adapters[a.Name] || a.Name }} · {{ operations(a.Features) }}</p>
        <h3>应用与环境绑定</h3>
        <p v-if="!selected.Bindings.length" class="muted">暂无可见绑定</p>
        <div v-for="b in selected.Bindings" :key="JSON.stringify(b.Target)" class="binding">
          <strong>{{ b.Target.App }} / {{ b.Target.Environment }} / {{ b.Target.Resource }}</strong>
          <small>{{ adapters[b.Adapter] || b.Adapter }} · 实例 {{ b.Instance }} · 实现 {{ b.Implementation }}</small>
        </div>
      </article>
    </a-drawer>
  </section>
</template>

<style scoped>
.capabilities { display: grid; gap: 18px; min-width: 0; align-content: start; grid-template-columns: minmax(0, 1fr); }
.page-header { display: flex; justify-content: space-between; align-items: center; margin: 0; }
.toolbar { display: grid; gap: 12px; grid-template-columns: minmax(0, 390px) 150px; }
.list { border: 1px solid #e3e9f1; border-radius: 10px; overflow: hidden; }
.entry { display: grid; grid-template-columns: 72px minmax(150px, 1fr) 1.35fr 130px 16px; align-items: center; gap: 16px; padding: 17px; border: 0; background: white; color: #263955; text-align: left; cursor: pointer; width: 100%; }
.entry + .entry, .binding + .binding { border-top: 1px solid #edf0f5; }
.entry:hover { background: #f7faff; }
.entry:focus-visible { outline: 2px solid #1677ff; outline-offset: -2px; }
.loading { height: 180px; }
small { display: block; margin-top: 5px; }
small, .muted { color: #61738c; font-size: 13px; }
h3 { margin: 24px 0 10px; font-weight: 600; font-size: 15px; }
.details, .entry { overflow-wrap: anywhere; }
.binding { padding: 12px 0; }
.field { display: grid; grid-template-columns: 1fr 1fr auto; gap: 12px; padding: 10px; background: #f6f8fc; }
@media (max-width: 860px) {
  .toolbar { grid-template-columns: minmax(0, 1fr); }
  .entry { grid-template-columns: 55px minmax(0, 1fr) 14px; gap: 8px; padding: 13px; }
  .entry > :nth-child(3), .entry > :nth-child(4) { grid-column: 2; }
  .entry > :last-child { grid-row: 1; grid-column: 3; }
}
</style>
