<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { backend, type ProtocolStatus, type State } from './bridge'
import { confirmDialog } from './dialogKeyboard'

const props = defineProps<{ kind: State['authProtocol']; collapsed: boolean; disabled?: boolean }>()
const status = ref<ProtocolStatus>()
const statusError = ref('')
const actionError = ref('')
const busy = ref(false)
const confirmation = ref<HTMLDialogElement>()
const pending = ref<'stop' | 'restart'>('stop')
const names: Record<string, string> = { stopped: '已停止', starting: '启动中', running: '运行中', failed: '启动失败' }
const label = computed(() => props.kind === 'yyb' ? 'YYB' : '微信')
const stateLabel = computed(() => statusError.value ? '状态异常' : names[status.value?.state ?? ''] ?? '检查中')
const actionLabel = computed(() => pending.value === 'stop' ? '关闭' : '重启')
const affected = computed(() => [...(status.value?.affected ?? [])].sort((a, b) => a - b))
let timer: ReturnType<typeof setInterval> | undefined
let refreshVersion = 0
let polling = false

async function refresh() {
  if (polling) return
  polling = true
  const version = refreshVersion
  try {
    const next = await backend().GetProtocolStatus()
    if (version === refreshVersion) {
      status.value = next
      statusError.value = ''
    }
  } catch (error) {
    if (version === refreshVersion) statusError.value = String(error)
  } finally {
    polling = false
  }
}

async function openYYBBackend(){if(!window.confirm('Enhanced 高级后台可以修改和删除账号，可能影响客户端业务绑定。请谨慎操作，相关后果由操作者承担。'))return;try{await backend().OpenYYBBackend()}catch(e){actionError.value=String(e)}}

function ask(action: 'stop' | 'restart') {
  pending.value = action
  actionError.value = ''
  confirmation.value?.showModal()
}

async function control(action: 'start' | 'stop' | 'restart') {
  if (busy.value || props.disabled) return
  actionError.value = ''
  busy.value = true
  refreshVersion++
  try {
    await backend().ControlProtocol(action, true)
    confirmation.value?.close()
  } catch (error) {
    actionError.value = String(error)
  } finally {
    busy.value = false
    await refresh()
  }
}

onMounted(() => {
  void refresh()
  timer = setInterval(() => { if (!busy.value) void refresh() }, 1000)
})
onUnmounted(() => {
  refreshVersion++
  if (timer) clearInterval(timer)
})
</script>

<template>
  <section class="sidebar-service" :class="{ 'sidebar-service-collapsed': collapsed }" aria-label="协议服务">
    <div v-show="!collapsed">
      <strong>{{ label }}协议</strong><span :data-state="statusError ? 'failed' : status?.state" role="status">{{ stateLabel }}</span>
      <small v-if="status">{{ status.address }} · {{ status.proxy || '直连' }}<template v-if="status.version"> · {{ status.version }}</template></small>
    </div>
    <div v-show="!collapsed">
      <button type="button" :disabled="disabled || busy || status?.state === 'running' || status?.state === 'starting'" @click="control('start')">启动协议</button>
      <button type="button" :disabled="disabled || busy" @click="ask('restart')">重启</button>
      <button type="button" :disabled="disabled || busy || status?.state === 'stopped'" @click="ask('stop')">关闭协议</button>
    </div>
    <button v-if="!collapsed && kind === 'yyb'" type="button" :disabled="disabled || busy || status?.state !== 'running'" @click="openYYBBackend">打开管理后台</button>
    <p v-if="!collapsed && (statusError || status?.message || (actionError && !confirmation?.open))" role="alert">
      {{ statusError || (confirmation?.open ? '' : actionError) || status?.message }}
    </p>
    <div v-if="collapsed" class="sidebar-service-mini" role="status" :title="statusError || status?.message || ''">
      <strong>{{ label }}</strong>
      <span><i class="sidebar-service-dot" :data-state="statusError ? 'failed' : status?.state" aria-hidden="true"></i>{{ stateLabel }}</span>
    </div>

    <Teleport to="body">
      <dialog ref="confirmation" class="tw-dialog" aria-labelledby="protocol-confirm-title" @keydown="confirmDialog($event, () => control(pending))" @cancel.prevent="!busy && confirmation?.close()">
        <div class="tw-dialog-head"><h2 id="protocol-confirm-title">确认{{ actionLabel }}协议</h2></div>
        <div class="tw-dialog-content">
          <p>受影响任务：{{ affected.length ? affected.join('、') : '暂无已绑定任务' }}。等待中的扫码会取消，已启动的套票任务会停止，账号凭据保留。</p>
          <p v-if="pending === 'restart'">协议恢复后，请手动重新启动套票任务。</p>
          <p v-if="actionError" class="tw-alert" role="alert">{{ actionError }}</p>
        </div>
        <div class="tw-dialog-footer">
          <span>{{ busy ? '处理中…' : '' }}</span>
          <div><button type="button" :disabled="busy" @click="confirmation?.close()">取消</button><button type="button"  :class="pending === 'stop' ? 'tw-danger' : 'tw-primary'" :disabled="busy || disabled" @click="control(pending)">确认{{ actionLabel }}</button></div>
        </div>
      </dialog>
    </Teleport>
  </section>
</template>

<style scoped>

.sidebar-service{display:flex;flex-direction:column;align-items:stretch;justify-content:flex-start;gap:8px;margin:0;padding:0;border:0;border-radius:0;background:transparent;color:var(--app-ink);font-size:12px}.sidebar-service>div:first-child{display:flex;flex-wrap:wrap;align-items:center;gap:10px}.sidebar-service strong{font-size:13px;font-weight:600}.sidebar-service>div:first-child>span{margin-left:auto;font-size:11px;color:var(--app-success);background:#9bcaac12;border:1px solid #9bcaac30;border-radius:4px;padding:2px 6px}.sidebar-service small{flex-basis:100%;font-size:11px;line-height:1.7;overflow-wrap:anywhere;color:var(--app-muted)}.sidebar-service>div:nth-child(2){display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px}.sidebar-service button{font:inherit;font-size:11px;padding:6px 3px;border:1px solid var(--app-line);border-radius:5px;background:var(--app-soft);color:var(--app-ink)}.sidebar-service button{min-width:0}.sidebar-service button:hover:enabled{border-color:var(--app-accent);color:var(--app-accent)}.sidebar-service p{font-size:11px;line-height:1.6;margin:0;color:var(--app-warning)}

.sidebar-service>div:first-child>span:not([data-state="running"]){color:var(--app-warning);background:var(--app-warning-bg);border-color:var(--app-warning-line)}
.sidebar-service button:focus-visible{outline:2px solid var(--app-accent);outline-offset:3px}
@media(pointer:coarse){.sidebar-service button{min-height:44px}}

.sidebar-service .sidebar-service-mini{display:none}
.sidebar-service-dot{width:5px;height:5px;border-radius:50%;background:var(--app-warning);flex:none}
.sidebar-service-dot[data-state="running"]{background:var(--app-success)}
.sidebar-service-dot[data-state="stopped"]{background:var(--app-muted)}
.sidebar-service-dot[data-state="failed"]{background:var(--app-error)}

.sidebar-service-collapsed .sidebar-service-mini { display:flex; flex-direction:column; align-items:center; gap:6px; }
.sidebar-service-mini strong { font-size:11px; line-height:1.4; }
.sidebar-service-mini span { display:flex; align-items:center; gap:4px; font-size:10px; color:var(--app-muted); white-space:nowrap; }
</style>
<style scoped src="./workspace-dialog.css"></style>
