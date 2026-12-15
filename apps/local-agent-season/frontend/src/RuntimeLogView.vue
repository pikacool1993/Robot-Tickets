<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { backend, type TaskLog } from './bridge'
const props = defineProps<{taskId?: number; entries?: TaskLog[]}>()
const debug = ref(false), remote = ref<TaskLog[]>([]), list = ref<HTMLElement>()
const count = ref(0), updated = ref(false), copying = ref(false), note = ref(''), loadError = ref('')
const labels: Record<string,string> = {debug:'调试',info:'普通',success:'成功',warning:'提醒',warn:'提醒',error:'错误'}
const entries = computed(() => props.taskId && !debug.value ? props.entries ?? [] : remote.value)
const category=ref('全部')
function logCategory(text:string){if(text.startsWith('[代理]'))return '代理';if(/账号|扫码|授权/.test(text))return '账号';if(/协议|YYB/.test(text))return '协议';if(/任务/.test(text))return '任务';return '系统'}
const newest = computed(() => entries.value.filter(e=>category.value==='全部'||logCategory(e.text)===category.value).reverse())
watch(category,()=>void nextTick(toTop))
let timer: ReturnType<typeof setInterval>, revision = 0, loading = false, alive = true
async function load() {
 if ((!debug.value && props.taskId) || loading) return
 const version = revision
 loading = true
 try {
  const data = await (props.taskId ? backend().GetTaskDebugLogs(props.taskId) : backend().GetClientLogs())
  if (alive && version === revision) { remote.value = data ?? []; loadError.value = '' }
 } catch { if (alive && version === revision) loadError.value = '日志读取失败' }
 finally { loading = false }
}
function toTop() {
 if (list.value) list.value.scrollTop = 0
 count.value = 0; updated.value = false
}
function onScroll() { if ((list.value?.scrollTop ?? 0) < 8) { count.value = 0; updated.value = false } }
watch(entries, async (next, previous) => {
 const el = list.value
 if (!el) return
 const old = new Map(previous.map(entry => [entry.id, entry.count]))
 const added = next.filter(entry => !old.has(entry.id)).length
 const changed = next.some(entry => old.has(entry.id) && old.get(entry.id) !== entry.count)
 if (!added && !changed) return
 if (el.scrollTop < 8) { await nextTick(); toTop(); return }
 const top = el.getBoundingClientRect().top
 const retained = new Set(next.map(entry => String(entry.id)))
 const anchor = Array.from(el.querySelectorAll<HTMLElement>('[data-log-id]')).find(row =>
  row.getBoundingClientRect().bottom > top && retained.has(row.dataset.logId ?? ''))
 const offset = anchor ? anchor.getBoundingClientRect().top - top : 0
 count.value += added
 updated.value ||= changed
 await nextTick()
 if (anchor?.isConnected && list.value === el) el.scrollTop += anchor.getBoundingClientRect().top - el.getBoundingClientRect().top - offset
})
watch(debug, () => { revision++; remote.value = []; note.value = ''; loadError.value = ''; void nextTick(toTop); void load() })
onMounted(() => { void load(); timer = setInterval(load, 1000) })
onUnmounted(() => { alive = false; clearInterval(timer) })
async function copy() {
 copying.value = true
 try {
  if (props.taskId && !debug.value) await backend().CopyTaskLogs(props.taskId)
  else await backend().CopyRuntimeLogs(props.taskId ?? 0)
  note.value = '已复制日志'
 } catch { note.value = '复制失败，请重试' }
 finally { copying.value = false }
}
const format = new Intl.DateTimeFormat('zh-CN', {timeZone:'Asia/Shanghai', hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'})
</script>

<template>
 <div class="runtime-logs">
  <div class="log-bar">
   <label v-if="taskId">日志类型 <select v-model="debug"><option :value="false">普通</option><option :value="true">调试</option></select></label>
   <label>分类 <select v-model="category"><option v-for="name in ['全部','系统','任务','协议','账号','代理']" :key="name">{{name}}</option></select></label><span>{{ newest.length }} / 200 条</span>
  </div>
  <button v-show="count || updated" type="button" class="new-logs" @click="toTop">{{ count ? '有 ' + count + ' 条新日志' : '有日志更新' }} · 点击查看</button>
  <p v-if="loadError" role="alert">{{ loadError }}</p>
  <div ref="list" class="log-list" @scroll="onScroll">
   <p v-if="!newest.length && !loadError">{{ debug ? '暂无调试日志；启动时设置 ROBOT_DEBUG=1 后记录。' : '本次运行暂无日志。' }}</p>
   <article v-for="entry in newest" :key="entry.id" :data-log-id="entry.id">
    <div class="meta"><time :datetime="entry.at">{{ format.format(new Date(entry.at)) }}</time><span :data-level="entry.level">{{ labels[entry.level || 'info'] || entry.level }}</span><span v-if="entry.count > 1">连续 {{ entry.count }} 次 · 上方为最近时间</span></div>
    <p>{{ entry.text }}</p>
   </article>
  </div>
  <div class="log-bar"><span role="status">{{ note }}</span><button type="button" :disabled="copying || !entries.length" @click="copy">{{ copying ? '正在复制…' : '复制全部日志' }}</button></div>
 </div>
</template>

<style scoped>
.log-bar{display:flex;align-items:center;justify-content:space-between;gap:12px;margin:8px 0}
.log-list{max-height:46vh;overflow:auto;overflow-anchor:none}
.log-list article{padding:10px 0;border-bottom:1px solid var(--app-line)}
.log-list p{margin:4px 0;white-space:pre-wrap;overflow-wrap:anywhere}
.meta{display:flex;gap:10px;flex-wrap:wrap;font-size:12px;color:var(--app-muted)}
[data-level=success]{color:var(--app-success)}[data-level=warning],[data-level=warn]{color:var(--app-warning)}[data-level=error]{color:var(--app-error)}
.new-logs{margin:4px 0}
</style>
