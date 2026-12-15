<script setup lang="ts">
import RuntimeLogView from './RuntimeLogView.vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { backend, type AddressForm, type AuthAttempt, type IPPoolView, type Person, type State, type Task, type TaskView, type ProxyProfile, type ScanProxy } from './bridge'
import ScanAuthorization from './ScanAuthorization.vue'
import SeasonOrders from './SeasonOrders.vue'
import IPPoolsPage from './IPPoolsPage.vue'
import SeasonSalePanel from './SeasonSalePanel.vue'
import TaskToast from './TaskToast.vue'
import TaskCSVImport from './TaskCSVImport.vue'
import OrderAlarm from './OrderAlarm.vue'
import { confirmDialog } from './dialogKeyboard'

const clientLogDialog = ref<HTMLDialogElement>()
const clientLogOpen = ref(false)
const logDialogOpen = ref(false)

const props = defineProps<{ state: State; page: 'tasks' | 'orders' | 'ips' }>()
const view = ref<TaskView>()
const salePanel = ref<InstanceType<typeof SeasonSalePanel>>()
const csvImport = ref<InstanceType<typeof TaskCSVImport>>()
const ipBindings = ref<IPPoolView['bindings']>({})
const notice = ref('')
const tierSaveFailed = ref(false)
const submitting = (id: number) => ['waiting_order', 'submitting_order', 'stopping_order'].includes(run(id) || '')
const canRefresh = (task: Task) => !submitting(task.id) && task.protocolStatus === 'alive' && task.businessStatus !== 'loading'
const safeImage = computed(() => /^data:image\/(png|jpe?g|gif|webp);base64,/i.test(attempt.value?.image || '') ? attempt.value!.image : '')
function ipLabel(id: number) {
 const exits = ipBindings.value[id]
 return 'N1：' + (exits?.N1?.exit || '未分配') + ' · N5：' + (exits?.N5?.exit || '未分配')
}
async function loadIPs() { ipBindings.value = (await backend().GetIPPools()).bindings }
function switchIP(id: number) {
 return action(async () => { notice.value = await backend().RandomizeTaskIP(id); await loadIPs() })
}
function refreshAll() {
 return action(async () => {
  const targets = (view.value?.tasks || []).filter(canRefresh)
  const errors: string[] = []
  for (const task of targets) {
   try { await backend().RefreshReferencePeople(task.id) }
   catch (error) { errors.push('任务 ' + task.id + '：' + message(error)) }
  }
  notice.value = '已提交刷新 ' + (targets.length - errors.length) + ' 个'
  error.value = errors.join('；')
 })
}
const error = ref(''), dialogError = ref(''), busy = ref(false), query = ref('')
const result = ref<{ started: number[]; skipped: Record<string, string> }>()
const dialog = ref<HTMLDialogElement>(), activeID = ref(0)
const panel = ref<'tiers' | 'people' | 'address' | 'note' | 'auth' | 'reauth' | 'logs' | 'delete'>('tiers')
const labels = { tiers:'套票档位', people:'观演人', address:'收货地址', note:'任务备注', auth:'微信账号授权', reauth:'确认重新授权', logs:'操作日志', delete:'删除任务' }
const active = computed(() => view.value?.tasks.find(t => t.id === activeID.value))
const personDetails = ref(new Map<string, Person>())
const personLoading = ref(new Set<string>())
let detailGeneration = 0
function clearPersonDetails() {
 detailGeneration++
 personDetails.value.clear()
 personLoading.value.clear()
}
watch(() => JSON.stringify(active.value?.people ?? []), clearPersonDetails)

async function togglePersonDetails(personID: string) {
 if (personDetails.value.delete(personID)) return
 if (personLoading.value.has(personID)) return
 const taskID = activeID.value
 const generation = detailGeneration
 personLoading.value.add(personID)
 dialogError.value = ''
 try {
  const person = await backend().GetTaskPersonDetails(taskID, personID)
  if (generation === detailGeneration && panel.value === 'people' && dialog.value?.open) {
   personDetails.value.set(personID, person)
  }
 } catch (error) {
  if (generation === detailGeneration) dialogError.value = message(error)
 } finally {
  if (generation === detailGeneration) personLoading.value.delete(personID)
 }
}

function refreshPeople() {
 clearPersonDetails()
 return action(() => backend().RefreshReferencePeople(activeID.value), true)
}
const picked = ref<string[]>([]), names = ref<string[]>([]), note = ref('')
const emptyAddress = (): AddressForm => ({ province:'', city:'', district:'', address:'', name:'', phone:'', region:[] })
const address = ref(emptyAddress())
const attempt = ref<AuthAttempt>()
const now = ref(Date.now())
const authRemaining = computed(() => attempt.value?.expiresAt ? Math.max(0, Math.ceil((Date.parse(attempt.value.expiresAt) - now.value) / 1000)) : 0)
let timer: ReturnType<typeof setInterval> | undefined
let polling = false
let ipTimer: ReturnType<typeof setInterval> | undefined
const fmt = new Intl.DateTimeFormat('zh-CN', { timeZone:'Asia/Shanghai', year:'numeric', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', second:'2-digit', hourCycle:'h23' })
function fullTime(value: string) {
 const date = new Date(value)
 return Number.isNaN(date.getTime()) ? value : fmt.format(date)
}
function clock(value: string) { return fullTime(value).split(' ').at(-1) }
const rows = computed(() => {
 const q = query.value.trim().toLowerCase()
 return (view.value?.tasks || []).filter(t => !q || [String(t.id), t.wechatNickname, t.note, ...(t.viewerNames || []), ...(t.tierNames || [])].some(x => x?.toLowerCase().includes(q)))
})
const missing = computed(() => {
 const t = active.value
 if (!t || t.businessStatus !== 'ready') return []
 const known = new Set(t.people?.map(p => p.name.trim()))
 return names.value.map(n => n.trim()).filter(n => n && !known.has(n))
})
const run = (id: number) => view.value?.runs[id]?.status
const locked = (id: number) => ['waiting','checking_stock','sale_ready','checking_members','waiting_order','submitting_order','stopping_order','maintenance','maintenance_failed'].includes(run(id) || '')
function status(t: Task) {
 if (run(t.id) === 'waiting') return '等待开售'
 if (run(t.id) === 'checking_stock') return '库存监控中'
 if (run(t.id) === 'checking_members') return '正在核对观演人'
 if (run(t.id) === 'waiting_order') return '等待首次下单时间'
 if (run(t.id) === 'submitting_order') return '正在创建订单'
 if (run(t.id) === 'stopping_order') return '正在等待下单结果'
 if (run(t.id) === 'order_created') return '订单已创建'
 if (run(t.id) === 'order_save_error') return '订单保存失败'
 if (run(t.id) === 'member_error') return '观演人需处理'
 if (run(t.id) === 'sale_ready') return '已抽中档位'
 if (run(t.id) === 'stock_error') return '查询库存失败'
 if (run(t.id) === 'session_expired') return '会话已失效'
 if (run(t.id) === 'maintenance') return '维护中'
 if (run(t.id) === 'maintenance_failed') return '维护失败'
 if (t.protocolStatus === 'missing') return '账号不存在'
 if (t.protocolStatus === 'expired') return '需重新授权'
 if (!t.protocolStatus) return '待授权'
 if (t.paused) return '维护已暂停'
 if (t.protocolStatus !== 'alive') return '状态未知'
 if (t.businessStatus === 'loading') return '准备中'
 if (['failed', 'config_error', 'blocked'].includes(t.businessStatus)) return '需处理'
 if (!t.shippingAddress || t.viewerNames?.filter(Boolean).length !== 2 || !t.tierNames?.length) return '待配置'
 return t.businessStatus === 'ready' ? '已就绪' : '待就绪'
}
function message(e: unknown) { return e instanceof Error ? e.message : String(e) }
async function refresh() {
 if (polling) return
 polling = true
 try {
  view.value = await backend().GetTasks()
  now.value = Date.now()
  if (dialog.value?.open && panel.value === 'auth' && attempt.value && !['failed','confirmed','cancelled','expired','timeout'].includes(attempt.value.status)) {
   const id = activeID.value
   const next = await backend().GetAuthorization(id)
   if (dialog.value?.open && panel.value === 'auth' && id === activeID.value) attempt.value = next
  }
 } finally { polling = false }
}
function reload() { void refresh().catch(e => { error.value = message(e) }) }
async function action(fn: () => Promise<unknown>, inDialog = false) {
 if (busy.value) return
 const target = inDialog ? dialogError : error
 target.value = ''; busy.value = true
 try { await fn(); await refresh() } catch(e) { target.value = message(e) } finally { busy.value = false }
}
async function open(t: Task, mode: typeof panel.value) {
 clearPersonDetails()
 activeID.value = t.id; panel.value = mode; logDialogOpen.value = mode === 'logs'; dialogError.value = ''; attempt.value = undefined
 tierSaveFailed.value = false
 picked.value = [...(t.tierNames || [])]
 names.value = [t.viewerNames?.[0] || '', t.viewerNames?.[1] || '']
 address.value = t.shippingAddress ? { ...t.shippingAddress.form } : emptyAddress()
 note.value = t.note
 await nextTick()
 if (!dialog.value?.open) dialog.value?.showModal()
 if (mode === 'auth' || mode === 'reauth') {
  scanProfile.value = null; scanProvince.value = ''; scanCity.value = ''; scanOnly.value = true; scanError.value = ''
 }
 if (mode === 'auth') void authorize()
}
function openAuth(t: Task) {
 open(t, t.protocolStatus === 'alive' ? 'reauth' : 'auth')
}
function confirmReauthorization() {
 panel.value = 'auth'
 void authorize()
}
const scanProfiles=ref<ProxyProfile[]>([]),scanProfile=ref<number|null>(null),scanProvince=ref(''),scanCity=ref(''),scanOnly=ref(true),scanError=ref('')
async function loadScanProfiles(){if(props.state.authProtocol!=='yyb')return;try{scanProfiles.value=await backend().GetProxyProfiles();scanError.value=''}catch(e){scanError.value=message(e)}}
function authorize() {
 if (props.state.authProtocol === 'yyb' && !scanProfiles.value.length) void loadScanProfiles()
 return action(async () => {
  const id = activeID.value
  const options: ScanProxy = {provider_profile_id: scanProfile.value, region_province: scanProvince.value, region_city: scanCity.value, scan_only: !!scanProfile.value && scanOnly.value}
  attempt.value = props.state.authProtocol === 'yyb' ? await backend().BeginAuthorizationWithProxy(id, options) : await backend().BeginAuthorization(id)
 }, true)
}
function toggle(name: string, checked: boolean) {
 picked.value = checked ? [...picked.value, name] : picked.value.filter(x => x !== name)
 void saveTiers()
}
function saveTiers() {
 return action(async () => {
  tierSaveFailed.value = true
  await backend().SaveSeasonSelection(activeID.value, picked.value, names.value)
  tierSaveFailed.value = false
 }, true)
}
function closeDialog(discard = false) {
 if (!busy.value && (!tierSaveFailed.value || discard)) dialog.value?.close()
}
function confirmTaskDialog() {
 if (busy.value) return
 if (panel.value === 'reauth') confirmReauthorization()
 else if (panel.value === 'delete') void save()
 else closeDialog()
}
function tierLabel(task: Task) {
 const names = new Set(task.tierNames || [])
 const ordered = (view.value?.catalog.tiers || []).map(tier => tier.name).filter(name => names.delete(name))
 return [...ordered, ...names].join('、')
}
function save() {
 if (panel.value === 'auth' || panel.value === 'logs' || panel.value === 'reauth') return
 if (locked(activeID.value) && panel.value !== 'note') return
 return action(async () => {
  const id = activeID.value
  switch (panel.value) {
   case 'tiers': case 'people': await backend().SaveSeasonSelection(id, picked.value, names.value); break
   case 'address': await backend().SaveTaskAddress(id, { form: address.value }); break
   case 'note': await backend().SaveTaskNote(id,note.value); break
   case 'delete': await backend().DeleteTask(id); break
  }
  dialog.value?.close()
 },true)
}
function launch(id: number) {
 if (busy.value) return
 result.value = undefined
 return action(async () => { result.value = await backend().StartSeasonTasks(id) })
}
function toggleTask(task: Task) {
 if (run(task.id) === 'order_created') {
  return action(async () => {
   await backend().PrepareSeasonRepurchase(task.id)
   if (result.value) delete result.value.skipped[task.id]
  })
 }
 if (locked(task.id)) return action(() => backend().StopSeasonTasks(task.id))
 return launch(task.id)
}
function taskTone(t: Task) {
 if (view.value?.runs[t.id]?.message || ['stock_error', 'maintenance_failed', 'member_error', 'order_save_error'].includes(run(t.id) || '') || result.value?.skipped[t.id] || ['需重新授权', '需处理', '待配置'].includes(status(t))) return 'warning'
 if (locked(t.id) || ['检查中', '准备中', '待就绪'].includes(status(t))) return 'pending'
 return ['已就绪', '订单已创建'].includes(status(t)) ? 'ready' : 'neutral'
}
onMounted(() => {
 void refresh().catch(e => { error.value = message(e) })
 timer = setInterval(() => { if (!busy.value) void refresh().catch(e => { error.value = message(e) }) }, 750)
 void loadIPs().catch(e => { error.value = message(e) })
 ipTimer = setInterval(() => { if (!busy.value) void loadIPs().catch(() => {}) }, 2000)
})
onUnmounted(() => { if (timer) clearInterval(timer); if (ipTimer) clearInterval(ipTimer) })
</script>

<template>
  <main class="tw" aria-label="任务工作台">
    <Teleport v-if="page === 'tasks'" to="body">
      <div class="task-toast-stack" role="region" aria-label="客户端通知">
        <OrderAlarm />
        <TaskToast :message="notice" />
        <TaskToast :message="error" warning />
        <TaskToast :message="view?.configError || ''" warning />
        <TaskToast :message="state.notice || ''" />
        <TaskToast :message="result ? '已启动 ' + result.started.length + ' 条任务' : ''" :warning="!!result && Object.keys(result.skipped).length > 0">
          <div v-if="result" class="tw-toast-details">
            <div v-for="(why, id) in result.skipped" :key="id">任务 {{ id }} · {{ why }}</div>
          </div>
        </TaskToast>
      </div>
    </Teleport>
    <IPPoolsPage v-if="page === 'ips'" :protocol="state.authProtocol" />
    <SeasonOrders v-else-if="page === 'orders'" />
    <section v-else class="tw-body">
      <TaskCSVImport ref="csvImport" @imported="reload" />
      <section class="tw-task-controls" aria-label="任务操作">
        <SeasonSalePanel ref="salePanel" :sale="view?.sale" :auto-refresh="view?.autoRefresh" :order-delay="view?.orderDelay" :busy="busy" @settings-saved="reload()" @sync="action(() => backend().RefreshSeasonSale())">
          <template #title><h1>任务 <span class="tw-task-count">{{ view?.tasks.length ?? 0 }}</span></h1></template>
          <div class="tw-toolbar">
            <div class="tw-task-search-actions">
              <button class="tw-primary" :disabled="busy || !view" @click="action(() => backend().CreateTask())">新建任务</button>
              <button type="button" aria-haspopup="dialog" :disabled="busy || !view" @click="csvImport?.open()">导入任务</button>
              <div class="tw-search" role="search">
                <input v-model="query" type="search" aria-label="搜索任务" placeholder="搜索任务" title="支持搜索编号、微信昵称、备注、观演人或档位" autocomplete="off" />
                <button v-if="query" type="button" class="tw-search-clear" aria-label="清空搜索" @click="query = ''">清空</button>
              </div>
            </div>
            <div class="tw-task-actions" role="group" aria-label="任务批量操作">
              <button type="button" @click="clientLogOpen = true; clientLogDialog?.showModal()">客户端日志</button>
              <button :disabled="busy || !view?.tasks.some(t => !locked(t.id) && !['order_created', 'order_save_error'].includes(run(t.id) || ''))" title="检查全部任务，不受搜索过滤影响" @click="launch(0)">全部启动</button>
              <button :disabled="busy || !view?.tasks.some(t => locked(t.id))" @click="action(() => backend().StopSeasonTasks(0))">全部停止</button>
              <button :disabled="busy || !view?.tasks.some(canRefresh)" @click="refreshAll">全部刷新</button>
              <button :disabled="busy || !view?.tasks.length" title="全部任务随机切换 IP" aria-label="全部任务随机切换 IP" @click="switchIP(0)">切换IP</button>
              <button :disabled="busy || !view" aria-haspopup="dialog" @click="salePanel?.openSettings()">设置</button>
            </div>
          </div>
        </SeasonSalePanel>
      </section>

      <div class="tw-columns" aria-hidden="true">
        <span>编号</span><span>微信账号 / 备注</span><span>套票档位</span><span>观演人</span><span>收货地址</span><span>操作</span>
      </div>
      <div v-if="!view" class="tw-empty" role="status">正在读取本地任务…</div>
      <div v-else-if="!view.tasks.length" class="tw-empty">
        <h2>创建你的第一个任务</h2>
        <button class="tw-primary" :disabled="busy" @click="action(() => backend().CreateTask())">＋ 新建任务</button>
      </div>
      <div v-else-if="!rows.length" class="tw-empty">
        <h2>没有匹配的任务</h2><button @click="query = ''">清空搜索</button>
      </div>
      <div class="tw-list">
        <article v-for="task in rows" :key="task.id" class="tw-task" :data-tone="taskTone(task)" :aria-label="'任务 ' + task.id">
          <span class="tw-number">{{ task.id }}</span>
          <div class="tw-account">
            <div class="tw-account-avatar" aria-hidden="true">{{ (task.wechatNickname || '微').slice(0, 1) }}<img v-if="task.protocolAvatar" :src="task.protocolAvatar" alt="" @error="($event.target as HTMLImageElement).hidden = true" /></div>
            <div class="tw-account-title">
              <strong :title="task.wechatNickname">{{ task.wechatNickname || (task.protocolStatus ? '已绑定账号' : '尚未授权') }}</strong>
              <span v-if="task.accountRestriction === 'blocked'" class="tw-account-blocked" title="该账号已被俱乐部拉黑">拉黑</span>
            </div>
            <span class="tw-ip-exits" :title="ipLabel(task.id)">{{ ipLabel(task.id) }}</span>
            <div class="tw-account-badges">
              <span class="tw-status" :title="view?.runs[task.id]?.message || result?.skipped[task.id] || view?.runs[task.id]?.orderId || (task.paused && task.protocolStatus === 'alive' ? '点击刷新可恢复业务维护' : task.businessMessage)"><span class="tw-status-dot" aria-hidden="true"></span>{{ status(task) }}</span>
              <span class="tw-account-connection">
                <span class="tw-account-state" :class="{ online: task.protocolStatus === 'alive' }">{{ task.protocolStatus === 'alive' ? '微信在线' : task.protocolStatus === 'expired' ? '授权失效' : task.protocolStatus === 'missing' ? '账号不存在' : task.protocolStatus ? '状态未知' : '未绑定微信' }}</span>
                <span class="tw-account-protocol">{{ state.authProtocol === 'yyb' ? 'YYB' : '微信协议' }}</span>
              </span>
            </div>
          </div>
          <button class="tw-summary tw-seats" :disabled="busy" aria-haspopup="dialog" :title="tierLabel(task)" @click="open(task, 'tiers')">
            <span class="tw-field">{{ view?.runs[task.id]?.tier ? '已抽中档位 ↗' : '所选档位 ↗' }}</span>
            <span class="tw-value">{{ view?.runs[task.id]?.tier?.name || tierLabel(task) || '选择套票档位' }}</span>
          </button>
          <button class="tw-summary tw-people" :disabled="busy" aria-haspopup="dialog" :title="task.viewerNames?.filter(Boolean).join('、') || task.businessMessage" @click="open(task, 'people')">
            <span class="tw-field">预填观演人 {{ task.viewerNames?.filter(Boolean).length || 0 }}人 ↗</span><span class="tw-value">{{ task.viewerNames?.filter(Boolean).join('、') || '填写两位姓名' }}</span>
          </button>
          <button class="tw-summary tw-address" :disabled="busy" aria-haspopup="dialog" @click="open(task, 'address')">
            <span class="tw-field">收货地址 ↗</span>
            <span class="tw-value">{{ task.shippingAddress ? '已填写' : '填写地址' }}</span>
          </button>
          <button class="tw-summary tw-note-summary" :disabled="busy" aria-haspopup="dialog" :title="task.note || '添加备注或特殊说明'" @click="open(task, 'note')">
            <span class="tw-field">备注</span><span class="tw-value">{{ task.note || '添加备注或特殊说明' }}</span>
          </button>
          <button class="tw-log" :class="{ 'tw-log-error': view?.runs[task.id]?.message || result?.skipped[task.id] || ['error', 'warning'].includes(task.latest?.level || '') }" type="button" :disabled="busy" aria-haspopup="dialog" :aria-label="'查看任务 ' + task.id + ' 的操作日志'" :title="view?.runs[task.id]?.message || result?.skipped[task.id] || task.latest?.text || '查看操作日志'" @click="open(task, 'logs')">
            <span v-if="view?.runs[task.id]?.message || result?.skipped[task.id]">{{ view?.runs[task.id]?.message || result?.skipped[task.id] }}</span>
            <template v-else-if="task.latest"><time :datetime="task.latest.at">{{ clock(task.latest.at) }}</time><span>{{ task.latest.text }}</span></template>
            <span v-else>暂无操作日志</span>
          </button>
          <div class="tw-task-operations" role="group" :aria-label="'任务 ' + task.id + ' 操作'">
            <button class="tw-start" :disabled="busy || ['stopping_order', 'order_save_error', 'session_expired'].includes(run(task.id) || '')" @click="toggleTask(task)">{{ run(task.id) === 'order_created' ? '再次购票' : locked(task.id) ? '停止' : '启动' }}</button>
            <button :disabled="busy || !canRefresh(task)" :title="task.paused ? '恢复业务维护并刷新观演人' : '刷新参考观演人名单'" @click="action(() => backend().RefreshReferencePeople(task.id))">{{ task.businessStatus === 'loading' ? '刷新中…' : '刷新' }}</button>
            <button :disabled="busy || task.businessStatus === 'loading' || submitting(task.id)" @click="openAuth(task)">{{ task.protocolStatus ? '重新授权' : '开始授权' }}</button>
            <button :disabled="busy" :title="ipLabel(task.id)" @click="switchIP(task.id)">切换 IP</button>
            <button class="tw-operation-delete" :disabled="busy || locked(task.id)" @click="open(task, 'delete')">删除</button>
          </div>
        </article>
      </div>
    </section>

    <dialog ref="clientLogDialog" class="tw-dialog wide" aria-labelledby="client-logs-title" @close="clientLogOpen = false">
      <div class="tw-dialog-head"><h2 id="client-logs-title">客户端日志</h2><button type="button" aria-label="关闭" @click="clientLogDialog?.close()">×</button></div>
      <div class="tw-dialog-content"><RuntimeLogView v-if="clientLogOpen" /></div>
    </dialog>
    <dialog ref="dialog" class="tw-dialog" :class="{ wide: panel === 'tiers' || panel === 'logs', 'tw-log-dialog': panel === 'logs', 'tw-scan-dialog': panel === 'auth' }" aria-labelledby="tw-dialog-title" @close="clearPersonDetails(); logDialogOpen = false" @cancel.prevent="closeDialog()" @keydown="['tiers', 'logs', 'reauth', 'delete'].includes(panel) && confirmDialog($event, confirmTaskDialog)">
      <template v-if="active">
        <div class="tw-dialog-head">
          <div><h2 id="tw-dialog-title">{{ labels[panel] }}</h2><p>编号 {{ activeID }}</p></div>
          <button class="tw-close" type="button" aria-label="关闭弹窗" :disabled="busy || tierSaveFailed" @click="closeDialog()">×</button>
        </div>
        <div class="tw-dialog-content">
          <p v-if="dialogError && panel !== 'auth'" class="tw-alert" role="alert">{{ dialogError }}</p>
          <div v-if="panel === 'tiers' && tierSaveFailed" class="tw-people-actions">
            <button :disabled="busy" @click="saveTiers">重试保存</button>
            <button :disabled="busy" @click="closeDialog(true)">放弃未保存更改</button>
          </div>
          <p v-if="result?.skipped[activeID] && panel === 'logs'" class="tw-alert" role="status">{{ result.skipped[activeID] }}</p>
          <p v-if="locked(activeID) && ['tiers','people','address'].includes(panel)" class="tw-note">任务已启动，停止后可修改。</p>
          <form v-if="['tiers', 'people', 'address', 'note', 'delete'].includes(panel)" id="task-details-form" @submit.prevent="save">
            <fieldset class="tw-details-form" :disabled="busy || (locked(activeID) && panel !== 'note')">
              <template v-if="panel === 'tiers'">
                <div v-if="view?.configError" class="tw-alert">{{ view.configError }}</div>
                <div class="tw-tier-options">
                  <label v-for="tier in view?.catalog.tiers" :key="tier.name" class="tw-choice" :class="{ checked: picked.includes(tier.name) }">
                    <input type="checkbox" :checked="picked.includes(tier.name)" @change="toggle(tier.name, ($event.target as HTMLInputElement).checked)" />
                    <span>{{ tier.name }}<small>¥{{ tier.price }}</small></span>
                  </label>
                </div>
              </template>
              <template v-else-if="panel === 'people'">
                <div class="tw-address-grid">
                  <label>第一观演人<input v-model="names[0]" maxlength="50" /></label>
                  <label>第二观演人<input v-model="names[1]" maxlength="50" /></label>
                </div>
                <p v-if="missing.length" class="tw-note" role="status">参考名单中未找到 {{ missing.join('、') }}，仍可保存并启动。</p>
              </template>
              <template v-else-if="panel === 'address'">
                <div class="tw-address-grid">
                  <label>收货人<input v-model="address.name" required maxlength="50" autocomplete="shipping name"/></label>
                  <label>手机号<input v-model="address.phone" required type="tel" inputmode="numeric" pattern="1[0-9]{10}" maxlength="11" autocomplete="shipping tel"/></label>
                </div>
                <div class="tw-address-grid tw-regions">
                  <label>省份<input v-model="address.province" required maxlength="50" autocomplete="shipping address-level1"/></label>
                  <label>城市<input v-model="address.city" required maxlength="50" autocomplete="shipping address-level2"/></label>
                  <label>区／县<input v-model="address.district" required maxlength="50" autocomplete="shipping address-level3"/></label>
                </div>
                <label>详细地址<textarea v-model="address.address" required maxlength="200" rows="3" autocomplete="shipping street-address" placeholder="街道、小区、楼栋和房间号"></textarea></label>
              </template>
              <template v-else-if="panel === 'note'">
                <textarea v-model="note" aria-label="任务备注" rows="6" placeholder="填写本任务的备注或特殊说明" maxlength="500"></textarea>
                <p class="tw-note-count">{{ Array.from(note).length }} / 500 字</p>
              </template>
              <p v-else class="tw-delete-note">确认删除 {{ activeID }}？任务配置和本地授权信息将被清除，删除不可恢复。</p>
            </fieldset>
          </form>
          <section v-if="panel === 'people'" class="tw-reference">
            <h3>微信账号参考名单</h3>
            <p class="tw-note">仅供核对。{{ active.businessMessage }}</p>
            <p v-if="active.accountRestriction === 'unknown'" class="tw-note">拉黑状态未确认</p>
            <div class="tw-people-actions">
              <button type="button" :disabled="busy || !canRefresh(active)" @click="refreshPeople">刷新名单</button>
              <button v-if="active.protocolStatus !== 'alive'" type="button" :disabled="busy" @click="openAuth(active)">前往授权</button>
            </div>
            <div v-for="person in active.people || []" :key="person.id" class="tw-person">
              <div class="tw-person-choice">
                <span>
                  <strong>{{ person.name }}{{ person.self ? '（本人）' : '' }}</strong>
                  <template v-if="personDetails.has(person.id)">
                    <small>证件号码：{{ personDetails.get(person.id)?.card || '未提供' }}</small>
                    <small>手机号：{{ personDetails.get(person.id)?.phone || '未提供' }}</small>
                    <small v-if="personDetails.get(person.id)?.card.includes('*') || personDetails.get(person.id)?.phone.includes('*')">接口仅返回脱敏信息，暂无法显示完整内容。</small>
                  </template>
                  <small v-else-if="person.card || person.phone">{{ [person.card, person.phone].filter(Boolean).join(' · ') }}</small>
                </span>
              </div>
              <button type="button" class="tw-person-details" :disabled="busy || personLoading.has(person.id)" :aria-expanded="personDetails.has(person.id)" @click="togglePersonDetails(person.id)">
                {{ personLoading.has(person.id) ? '读取中…' : personDetails.has(person.id) ? '收起' : '显示完整信息' }}
              </button>
            </div>
            <p v-if="!active.people?.length" class="tw-note">暂无参考观演人。</p>
          </section>
          <div v-if="panel === 'auth'">
 <div v-if="state.authProtocol==='yyb'" class="scan-proxy-options">
 <label>本次扫码代理<select v-model="scanProfile" :disabled="busy"><option :value="null">继承全局连接设置</option><option v-for="p in scanProfiles" :key="p.id" :value="p.id">{{p.name}}</option></select></label><button :disabled="busy" @click="loadScanProfiles">刷新配置</button>
 <template v-if="scanProfile"><label>省份<input v-model="scanProvince" placeholder="留空不限地区" :disabled="busy"/></label><label>城市<input v-model="scanCity" placeholder="留空不限城市" :disabled="busy"/></label><label><input type="checkbox" v-model="scanOnly" :disabled="busy"/>仅本次扫码使用代理，成功后直连</label><small>重新取码后生效。动态代理可能扣费，不自动保活。</small></template><small v-if="scanError">{{scanError}}</small></div>
          <ScanAuthorization :task-id="activeID" :client-number="state.clientNumber" :protocol="attempt?.protocol || state.authProtocol" :image="safeImage" :status="attempt?.status || 'creating'" :message="dialogError || attempt?.message || ''" :remaining="authRemaining" :busy="busy" :logged-in="active.protocolStatus === 'alive'" @refresh="authorize" />
          </div>
          <template v-if="panel === 'reauth'">
            <p>任务 {{ state.clientNumber }}-{{ activeID }} 已登录协议账号，确认重新扫码授权吗？</p>
            <p class="tw-note">新授权成功后才会替换绑定。</p>
          </template>
          <RuntimeLogView v-if="logDialogOpen && panel === 'logs'" :key="activeID" :task-id="activeID" :entries="active.logs" />
        </div>
        <div class="tw-dialog-footer">
          <span role="status" aria-live="polite">{{ busy ? '处理中…'  : panel === 'tiers' && !locked(activeID) ? '修改自动保存' : '' }}</span>
          <div>
            <button v-if="panel === 'address' && active.shippingAddress && !locked(activeID)" :disabled="busy" @click="action(async () => { await backend().SaveTaskAddress(activeID, null); dialog?.close() }, true)">清除地址</button>
            <button v-if="panel === 'tiers'" class="tw-primary" :disabled="busy || tierSaveFailed" @click="closeDialog()">{{ locked(activeID) ? '关闭' : '完成' }}</button>
            <button v-else :disabled="busy" @click="closeDialog()">{{ ['logs', 'auth'].includes(panel) || locked(activeID) && panel !== 'note' ? '关闭' : '取消' }}</button>
            <button v-if="panel === 'reauth'" class="tw-primary" :disabled="busy" @click="confirmReauthorization">确认重新授权</button>
            <button v-else-if="!['logs', 'auth', 'tiers'].includes(panel) && (!locked(activeID) || panel === 'note')" type="submit" form="task-details-form" :class="panel === 'delete' ? 'tw-danger' : 'tw-primary'" :disabled="busy">{{ panel === 'delete' ? '确认删除' : '保存' }}</button>
          </div>
        </div>
      </template>
    </dialog>
  </main>
</template>

<style scoped src="./workspace-dialog.css"></style>
<style scoped src="./task-workspace.css"></style>

<style scoped>
.scan-proxy-options{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:12px;font-size:11px}.scan-proxy-options label{margin:0;display:flex;align-items:center;gap:5px}.scan-proxy-options select,.scan-proxy-options input:not([type=checkbox]){max-width:160px;min-width:0;color:var(--app-ink);background:var(--app-panel);border:1px solid var(--app-line);border-radius:5px;padding:5px}.scan-proxy-options small{width:100%;color:var(--app-warning)}
</style>
