<script setup lang="ts">
import QuoteWorkspace from './QuoteWorkspace.vue'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import LoadingView from './LoadingView.vue'
import LoginPage from './LoginPage.vue'
import RegistrationForm from './RegistrationForm.vue'
import RegistrationDetail from './RegistrationDetail.vue'
import ContactActions from './ContactActions.vue'
import { conflictMessage, isDemo, records, supabase } from './store'
import {
  amountDue, attendeeNames, contactLabel, emptyDraft, formatTime, matches, money, orderCost, orderProfit, sameScene, ticketState, TICKET_STATES,
  type Registration, type RegistrationDraft, type TicketState,
} from './registration'

type View = 'home' | 'scene' | 'detail' | 'form' | 'stats' | 'quotes'
interface Scene {
  reference: RegistrationDraft
  orders: Registration[]
  issuedCount: number
}

const view = ref<View>('home')
const kind = ref<RegistrationDraft['kind']>('formal')
const rows = shallowRef<Registration[]>([])
const scene = shallowRef<RegistrationDraft>()
const selected = shallowRef<Registration>()
const draft = shallowRef<RegistrationDraft>()
const original = shallowRef<Registration>()
const conversion = shallowRef<Registration>()
const previous = ref<View>('home')
const filter = ref<TicketState | ''>('')
const query = ref('')
const sceneQuery = ref('')
const notice = ref('')
const error = ref('')
const busy = ref(false)
const conflict = ref(false)
const deleteCandidate = shallowRef<Registration>()
const email = ref('')
const password = ref('')
const access = ref<'loading' | 'setup' | 'login' | 'denied' | 'ready'>(
  isDemo ? 'ready' : supabase ? 'loading' : 'setup',
)
let activeUser: string | null | undefined
let epoch = 0
let stopAuth: (() => void) | undefined
let authTimer: ReturnType<typeof setTimeout> | undefined

const orderedRows = computed(() => [...rows.value].sort((left, right) => {
  if (left.show_time === null && right.show_time !== null) return 1
  if (left.show_time !== null && right.show_time === null) return -1
  return (right.show_time ?? '').localeCompare(left.show_time ?? '') || left.id.localeCompare(right.id)
}))

const scenes = computed(() => {
  const grouped = new Map<string, Scene>()
  for (const row of orderedRows.value) {
    if (row.kind !== 'formal') continue
    const id = JSON.stringify([row.show_name, row.city, row.show_time])
    const group = grouped.get(id)
    const issued = ticketState(row) === '已出票' ? 1 : 0
    if (group) {
      group.orders.push(row)
      group.issuedCount += issued
    } else grouped.set(id, { reference: row, orders: [row], issuedCount: issued })
  }
  return [...grouped.values()]
})
const visibleScenes = computed(() => scenes.value.filter(group => group.orders.some(row => matches(row, query.value))))
const sceneOrders = computed(() => orderedRows.value.filter(row => row.kind === 'formal' && scene.value && sameScene(row, scene.value)))
const visibleOrders = computed(() => sceneOrders.value.filter(row =>
  matches(row, sceneQuery.value) && (!filter.value || ticketState(row) === filter.value)))
const intents = computed(() => orderedRows.value.filter(row => row.kind === 'intent' && matches(row, query.value)))
const pendingOrderCount = computed(() =>
  rows.value.filter(row => row.kind === 'formal' && ticketState(row) !== '已出票').length)
const pendingIntentCount = computed(() =>
  rows.value.filter(row => row.kind === 'intent' && !row.converted_at).length)
const percent = new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 1 })
const stats = computed(() => {
  let orders = 0
  let issued = 0
  let turnover = 0
  let profit = 0
  for (const row of rows.value) {
    if (row.kind !== 'formal') continue
    orders++
    if (ticketState(row) === '已出票') issued++
    turnover += row.paid_cents - row.refund_cents
    profit += orderProfit(row) - row.refund_cents
  }
  const issueRate = orders ? percent.format(issued / orders) : '—'
  return { orders, issued, issueRate, turnover, profit }
})
const sceneChoices = computed(() => scenes.value.map(group => group.reference))
const formTitle = computed(() => conversion.value ? '转正式登记' : original.value ? '编辑登记' :
  draft.value?.kind === 'intent' ? '新增意向客户' : '新增客户')

function reset() {
  rows.value = []
  scene.value = undefined
  selected.value = undefined
  draft.value = undefined
  original.value = undefined
  conversion.value = undefined
  deleteCandidate.value = undefined
  view.value = 'home'
  kind.value = 'formal'
  query.value = ''
  sceneQuery.value = ''
  filter.value = ''
  notice.value = ''
  error.value = ''
  conflict.value = false
  busy.value = false
}

function authChanged(userId: string | null) {
  if (activeUser === userId) return
  activeUser = userId
  const operation = ++epoch
  clearTimeout(authTimer)
  reset()
  access.value = userId ? 'loading' : 'login'
  if (!userId) return

  // Start API calls outside the auth event callback.
  authTimer = setTimeout(async () => {
    try {
      const { data, error: authError } = await supabase!.rpc('can_use_performance_registration')
      if (operation !== epoch) return
      if (authError) {
        access.value = 'denied'
        error.value = '无法验证登记权限，请检查 Supabase 配置后重试。'
        return
      }
      if (!data) {
        access.value = 'denied'
        return
      }
      access.value = 'ready'
      await refresh()
    } catch {
      if (operation !== epoch) return
      access.value = 'denied'
      error.value = '无法验证登记权限，请稍后重试。'
    }
  }, 0)
}

onMounted(() => {
  if (isDemo) void refresh()
  if (!supabase) return
  const { data } = supabase.auth.onAuthStateChange((_event, session) => authChanged(session?.user.id ?? null))
  stopAuth = () => data.subscription.unsubscribe()
})
onUnmounted(() => {
  ++epoch
  clearTimeout(authTimer)
  stopAuth?.()
})

async function signIn() {
  if (!supabase || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const { error: signInError } = await supabase.auth.signInWithPassword({ email: email.value.trim(), password: password.value })
    if (signInError) error.value = '登录失败，请检查邮箱、密码及网络。'
    else password.value = ''
  } catch {
    error.value = '登录失败，请检查网络后重试。'
  } finally {
    busy.value = false
  }
}

async function signOut() {
  if (!supabase || busy.value) return
  const { error: signOutError } = await supabase.auth.signOut({ scope: 'local' })
  if (signOutError) error.value = '退出登录失败，请重试。'
}

async function refresh(resolveConflict = false) {
  if (!records || busy.value) return
  const operation = epoch
  busy.value = true
  error.value = ''
  try {
    const fetched = await records.list()
    if (operation !== epoch) return
    rows.value = fetched
    if (selected.value) selected.value = fetched.find(row => row.id === selected.value?.id)
    if (resolveConflict) {
      go(selected.value ? 'detail' : scene.value ? 'scene' : 'home')
      notice.value = '已加载最新记录。'
    }
  } catch (failure) {
    if (operation === epoch) error.value = problem(failure)
  } finally {
    if (operation === epoch) busy.value = false
  }
}

async function mutate(task: () => Promise<void>, onSuccess: () => void) {
  if (!records || busy.value || conflict.value) return
  const operation = epoch
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await task()
    if (operation === epoch) onSuccess()
  } catch (failure) {
    if (operation === epoch) {
      error.value = problem(failure)
      conflict.value = error.value === conflictMessage
    }
  } finally {
    if (operation === epoch) busy.value = false
  }
}

function problem(value: unknown) {
  return value instanceof Error ? value.message : '操作失败，请重试。'
}

function go(next: View) {
  view.value = next
  notice.value = ''
  error.value = ''
  conflict.value = false
  deleteCandidate.value = undefined
  void nextTick(() => window.scrollTo(0, 0))
}

function navigateBack() {
  if (view.value === 'form') go(previous.value)
  else if (view.value === 'detail') {
    if (selected.value?.kind === 'intent') showHome('intent')
    else go('scene')
  } else if (view.value === 'scene') showHome('formal')
}

function openScene(reference: RegistrationDraft) {
  scene.value = reference
  selected.value = undefined
  sceneQuery.value = ''
  filter.value = ''
  go('scene')
}

function openDetail(entry: Registration) {
  selected.value = entry
  go('detail')
}

function showHome(tab: RegistrationDraft['kind'] = kind.value) {
  kind.value = tab
  query.value = ''
  scene.value = undefined
  selected.value = undefined
  go('home')
}

function showSection(section: 'quotes' | 'stats') {
  if (view.value === section) return
  scene.value = undefined
  selected.value = undefined
  go(section)
}

function toDraft(entry: RegistrationDraft): RegistrationDraft {
  const { kind, show_name, city, show_time, sale_time, ticket_round, phone, wechat, note, attendees, paid_cents, refund_cents } = entry
  return { kind, show_name, city, show_time, sale_time, ticket_round, phone, wechat, note, attendees, paid_cents, refund_cents }
}

function startForm(type: RegistrationDraft['kind'], entry?: Registration, source?: Registration) {
  previous.value = view.value
  original.value = entry
  conversion.value = source
  const initial = entry ? toDraft(entry) : emptyDraft(type)
  if (source) {
    const { show_name, city, show_time, phone, wechat, note } = source
    Object.assign(initial, { show_name, city, show_time, phone, wechat, note })
  } else if (!entry && type === 'formal' && scene.value) {
    const { show_name, city, show_time } = scene.value
    Object.assign(initial, { show_name, city, show_time })
  }
  draft.value = initial
  go('form')
}

function put(row: Registration) {
  rows.value = [row, ...rows.value.filter(entry => entry.id !== row.id)]
  if (selected.value?.id === row.id) selected.value = row
}

async function saveForm(value: RegistrationDraft) {
  let saved: Registration
  const source = conversion.value
  await mutate(async () => { saved = await records!.save(value, original.value, source) }, () => {
    put(saved)
    if (source) put({ ...source, converted_at: new Date().toISOString(), version: source.version + 1 })
    if (previous.value === 'detail' && !source) {
      if (saved.kind === 'formal') scene.value = saved
      openDetail(saved)
    } else if (saved.kind === 'formal') openScene(saved)
    else showHome('intent')
    draft.value = undefined
    original.value = undefined
    conversion.value = undefined
    notice.value = source ? '已转为正式登记。' : '已保存登记。'
  })
}

async function update(entry: Registration, changes: Partial<RegistrationDraft>, message: string) {
  let saved: Registration
  await mutate(async () => { saved = await records!.save({ ...toDraft(entry), ...changes }, entry) }, () => {
    put(saved)
    notice.value = message
  })
}

async function remove(entry: Registration) {
  await mutate(() => records!.remove(entry), () => {
    rows.value = rows.value.filter(row => row.id !== entry.id)
    selected.value = undefined
    go(entry.kind === 'intent' ? 'home' : 'scene')
    notice.value = '已删除登记。'
  })
}

function issue(entry: Registration, id?: string, issued = true) {
  const attendees = entry.attendees.map(person => !id || person.id === id ? { ...person, issued } : person)
  void update(entry, { attendees }, '已更新出票状态。')
}

function wishes(entry: Registration) {
  return [...new Set(entry.attendees.flatMap(person => person.ticketRequests))].join(' · ')
}
</script>

<template>
  <LoadingView v-if="access === 'loading' || (access === 'login' && busy)" mode="auth" />
  <LoginPage v-else-if="access === 'login'" v-model:email="email" v-model:password="password"
    :busy="busy" :error="error" @submit="signIn" />
  <div v-else class="app-shell" :class="{ 'with-workspace': access === 'ready', 'with-dock': access === 'ready' && (view === 'home' || view === 'scene' || view === 'quotes' || view === 'stats') }">
    <header class="app-bar">
      <button v-if="access === 'ready' && (view === 'scene' || view === 'detail' || view === 'form')"
        class="nav-back" type="button" :disabled="busy" @click="navigateBack">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m14.5 5-7 7 7 7" /></svg>
        {{ view === 'scene' ? '演出订单' : '返回' }}
      </button>
      <div v-else class="brand"><img src="/icon.svg" width="28" height="28" alt=""><strong>SuperStar</strong></div>
      <span v-if="isDemo" class="muted">本地演示</span>
      <button v-else-if="access === 'ready' || access === 'denied'" type="button" class="text-button"
        :disabled="busy" @click="signOut">退出登录</button>
    </header>

    <nav v-if="access === 'ready'" class="workspace-nav" aria-label="桌面主导航">
      <button type="button" :aria-current="view !== 'stats' && view !== 'quotes' && kind === 'formal' ? 'page' : undefined"
        :disabled="busy || view === 'form'" @click="showHome('formal')">
        <span class="dock-icon calendar-icon" aria-hidden="true"></span>订单
        <span v-if="pendingOrderCount" class="nav-count" :title="`未全部出票 ${pendingOrderCount} 单`">
          <span class="sr-only">未全部出票 </span>{{ pendingOrderCount }}
        </span>
      </button>
      <button type="button" :aria-current="view !== 'stats' && view !== 'quotes' && kind === 'intent' ? 'page' : undefined"
        :disabled="busy || view === 'form'" @click="showHome('intent')">
        <span class="dock-icon person-icon" aria-hidden="true"></span>意向
        <span v-if="pendingIntentCount" class="nav-count" :title="`待转正式登记 ${pendingIntentCount} 笔`">
          <span class="sr-only">待转正式登记 </span>{{ pendingIntentCount }}
        </span>
      </button>
      <button type="button" :aria-current="view === 'quotes' ? 'page' : undefined" :disabled="busy || view === 'form'" @click="showSection('quotes')">
        <svg class="dock-icon quote-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 3h9l8 8a2 2 0 0 1 0 3l-7 7a2 2 0 0 1-3 0l-8-8V4a1 1 0 0 1 1-1Z"/><circle cx="8" cy="8" r="1.6"/></svg>报价
      </button>
      <button type="button" :aria-current="view === 'stats' ? 'page' : undefined"
        :disabled="busy || view === 'form'" @click="showSection('stats')">
        <span class="dock-icon stats-icon" aria-hidden="true"></span>统计
      </button>
    </nav>

    <main class="page stack">
      <QuoteWorkspace v-if="access === 'ready'" v-show="view==='quotes'" :key="activeUser || 'demo'" :owner="activeUser || 'demo'" />
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div v-if="conflict" class="between">
        <small v-if="view === 'form'">重新加载会放弃当前表单修改。</small>
        <button type="button" :disabled="busy" @click="refresh(true)">重新加载</button>
      </div>
      <p v-if="notice" class="notice" role="status">{{ notice }}</p>

      <section v-if="access === 'setup'" class="panel stack">
        <h1>等待配置</h1><p>请先配置 Supabase 项目地址和公开密钥。</p>
      </section>
      <section v-else-if="access === 'denied'" class="panel stack">
        <h1>暂无登记权限</h1><p>请联系管理员开通账号权限后重新登录。</p>
      </section>

      <template v-else-if="view === 'home'">
        <div class="page-heading between">
          <h1>{{ kind === 'formal' ? '演出订单' : '意向客户' }}</h1>
          <div class="actions">
            <button type="button" class="icon-button" aria-label="刷新登记" :disabled="busy" @click="refresh()">↻</button>
            <button type="button" class="primary desktop-only" :disabled="busy" @click="startForm(kind)">＋ 新增登记</button>
          </div>
        </div>
        <div class="search-box">
          <span class="search-icon" aria-hidden="true"></span>
          <input v-model="query" type="search" aria-label="搜索登记" placeholder="搜索演出、城市、手机号或微信号">
        </div>
        <LoadingView v-if="busy" :mode="kind" :compact="!!rows.length" />
        <template v-if="(!busy || rows.length) && kind === 'formal'">
          <button v-for="group in visibleScenes" :key="JSON.stringify([group.reference.show_name, group.reference.city, group.reference.show_time])" type="button" class="scene-card mobile-only"
            :class="{ 'scene-completed': group.issuedCount === group.orders.length }"
            @click="openScene(group.reference)">
            <span class="date-mark"><small>{{ group.reference.show_time?.slice(5, 7) }}月</small>
              <strong>{{ group.reference.show_time?.slice(8, 10) }}</strong>
            </span>
            <span class="stack scene-name"><strong>{{ group.reference.city }} · {{ group.reference.show_name }}</strong>
              <small>{{ formatTime(group.reference.show_time, 'compact') }} · {{ group.orders.length }} 笔订单</small>
              <span class="scene-counts">
                <span class="badge" :data-status="group.issuedCount < group.orders.length ? '待出票' : undefined">待处理 {{ group.orders.length - group.issuedCount }}</span>
                <span class="badge" :data-status="group.issuedCount ? '已出票' : undefined">成功出单 {{ group.issuedCount }}</span>
              </span>
            </span>
            <span class="arrow" aria-hidden="true">›</span>
          </button>
          <table v-if="visibleScenes.length" class="desktop-table">
            <caption class="sr-only">演出订单</caption>
            <thead><tr><th scope="col">城市 · 演出</th><th scope="col">场次</th><th scope="col">订单数量</th><th scope="col">待处理</th><th scope="col">成功出单</th></tr></thead>
            <tbody>
              <tr v-for="group in visibleScenes" :key="JSON.stringify([group.reference.show_name, group.reference.city, group.reference.show_time])"
                class="drilldown-row" :class="{ 'scene-completed': group.issuedCount === group.orders.length }"
                @click="openScene(group.reference)">
                <th scope="row"><button type="button" class="table-link" @click.stop="openScene(group.reference)">{{ group.reference.city }} · {{ group.reference.show_name }} ›</button></th>
                <td>{{ formatTime(group.reference.show_time, 'weekday') }}</td>
                <td>{{ group.orders.length }}</td>
                <td><span class="badge" :data-status="group.issuedCount < group.orders.length ? '待出票' : undefined">{{ group.orders.length - group.issuedCount }} 单</span></td>
                <td><span class="badge" :data-status="group.issuedCount ? '已出票' : undefined">{{ group.issuedCount }} 单</span></td>
              </tr>
            </tbody>
          </table>
          <p v-if="!visibleScenes.length" class="empty">{{ query ? '暂无匹配场次' : '暂无场次，新增正式登记后会自动归组。' }}</p>
        </template>
        <template v-else-if="!busy || rows.length">
          <button v-for="entry in intents" :key="entry.id" type="button" class="intent-card panel stack mobile-only" @click="openDetail(entry)">
            <span class="between"><strong>{{ entry.city }} · {{ entry.show_name }}</strong><span class="badge">{{ entry.converted_at ? '已转正式登记' : '待开售' }}</span></span>
            <small>{{ formatTime(entry.show_time) }}</small>
            <small>手机 {{ entry.phone || '—' }} · 微信 {{ entry.wechat || '—' }}</small>
            <small v-if="entry.note">{{ entry.note }}</small>
          </button>
          <table v-if="intents.length" class="desktop-table">
            <caption class="sr-only">意向客户</caption>
            <thead><tr><th scope="col">手机号</th><th scope="col">微信号</th><th scope="col">城市 · 意向演出</th><th scope="col">状态</th><th scope="col">备注</th></tr></thead>
            <tbody>
              <tr v-for="entry in intents" :key="entry.id" class="drilldown-row" @click="openDetail(entry)">
                <th scope="row"><button type="button" class="table-link" :aria-label="'查看 ' + contactLabel(entry) + ' 的登记'"
                  @click.stop="openDetail(entry)">{{ entry.phone || '—' }}</button></th>
                <td>{{ entry.wechat || '—' }}</td><td>{{ entry.city }} · {{ entry.show_name }}</td>
                <td><span class="badge">{{ entry.converted_at ? '已转正式登记' : '待开售' }}</span></td>
                <td>{{ entry.note || '—' }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="!intents.length" class="empty">{{ query ? '暂无匹配客户' : '暂无意向客户' }}</p>
        </template>
      </template>

      <template v-else-if="view === 'stats'">
        <div class="page-heading between">
          <h1>演出统计</h1>
          <button type="button" class="icon-button" aria-label="刷新统计" :disabled="busy" @click="refresh()">↻</button>
        </div>
        <LoadingView v-if="busy" mode="stats" :compact="!!rows.length" />
        <dl v-if="rows.length || (!busy && !error)" class="stats-grid">
          <div class="panel stat-card">
            <dt>订单数量</dt>
            <dd>{{ stats.orders }} <small>单</small></dd>
            <dd class="stat-note">全部正式订单</dd>
          </div>
          <div class="panel stat-card">
            <dt>出单率</dt>
            <dd>{{ stats.issueRate }}</dd>
            <dd class="stat-note">全部出票 {{ stats.issued }} / {{ stats.orders }} 单</dd>
          </div>
          <div class="panel stat-card">
            <dt>总流水</dt>
            <dd>{{ money(stats.turnover) }}</dd>
            <dd class="stat-note">实收减退款</dd>
          </div>
          <div class="panel stat-card">
            <dt>总利润</dt>
            <dd>{{ money(stats.profit) }}</dd>
            <dd class="stat-note">总流水减订单成本</dd>
          </div>
        </dl>
      </template>

      <template v-else-if="view === 'scene' && scene">
        <div class="scene-heading between">
          <div class="stack"><h1>{{ scene.show_name }}</h1><p>{{ scene.city }} · {{ formatTime(scene.show_time) }}</p></div>
          <button type="button" class="primary desktop-only" :disabled="busy" @click="startForm('formal')">＋ 新增客户</button>
        </div>
        <div class="search-box">
          <span class="search-icon" aria-hidden="true"></span>
          <input v-model="sceneQuery" type="search" aria-label="搜索本场客户" placeholder="搜索本场手机号或微信号">
        </div>
        <div class="filters" role="group" aria-label="出票状态">
          <button v-for="status in ['', ...TICKET_STATES] as const" :key="status" type="button" :aria-pressed="filter === status"
            @click="filter = status">{{ status || '全部' }}</button>
        </div>
        <div class="stack order-list mobile-only">
          <article v-for="entry in visibleOrders" :key="entry.id" class="panel stack"
            :class="{ 'drilldown-row': !busy }" @click="!busy && openDetail(entry)">
            <div class="between"><button type="button" class="record-title" :disabled="busy" @click.stop="openDetail(entry)">{{ attendeeNames(entry) }} ›</button>
              <span class="badge" :data-status="ticketState(entry)">{{ ticketState(entry) }}</span>
            </div>
            <small>{{ entry.attendees.length }} 位观演人{{ wishes(entry) ? ' · ' + wishes(entry) : '' }}</small>
            <ContactActions :phone="entry.phone" :wechat="entry.wechat" />
            <small v-if="entry.sale_time || entry.ticket_round">
              {{ entry.sale_time ? '开票 ' + formatTime(entry.sale_time) : '' }}{{ entry.sale_time && entry.ticket_round ? ' · ' : '' }}{{ entry.ticket_round ? '第 ' + entry.ticket_round + ' 轮' : '' }}
            </small>
            <div class="order-money amount">
              <small>应收 {{ money(amountDue(entry)) }}</small><small>实收 {{ money(entry.paid_cents) }}</small>
              <small>利润 {{ money(orderProfit(entry)) }}</small><small>成本 {{ money(orderCost(entry)) }}</small>
            </div>
            <div v-if="ticketState(entry) !== '已出票'" class="record-footer">
              <button type="button" class="text-button" :disabled="busy || conflict"
                :aria-label="attendeeNames(entry) + '整单标为已出票'" @click.stop="issue(entry)">整单标为已出票</button>
            </div>
          </article>
        </div>
        <table v-if="visibleOrders.length" class="desktop-table order-table">
          <caption class="sr-only">本场客户登记</caption>
          <thead><tr><th scope="col">观演人</th><th scope="col">联系方式</th><th scope="col">观演人数</th><th scope="col">票面需求</th><th scope="col">开票时间 / 轮次</th><th scope="col">状态</th><th scope="col" class="numeric">应收</th><th scope="col" class="numeric">实收</th><th scope="col" class="numeric">利润</th><th scope="col" class="numeric">成本</th><th scope="col">操作</th></tr></thead>
          <tbody>
            <tr v-for="entry in visibleOrders" :key="entry.id" :class="{ 'drilldown-row': !busy }" @click="!busy && openDetail(entry)">
              <th scope="row"><button type="button" class="table-link" :disabled="busy" @click.stop="openDetail(entry)">{{ attendeeNames(entry) }} ›</button></th>
              <td><ContactActions :phone="entry.phone" :wechat="entry.wechat" /></td>
              <td>{{ entry.attendees.length }} 位</td><td>{{ wishes(entry) || '—' }}</td>
              <td>{{ entry.sale_time ? formatTime(entry.sale_time) : '—' }}{{ entry.ticket_round ? ' · 第 ' + entry.ticket_round + ' 轮' : '' }}</td>
              <td><span class="badge" :data-status="ticketState(entry)">{{ ticketState(entry) }}</span></td>
              <td class="numeric amount">{{ money(amountDue(entry)) }}</td><td class="numeric amount">{{ money(entry.paid_cents) }}</td>
              <td class="numeric amount">{{ money(orderProfit(entry)) }}</td><td class="numeric amount">{{ money(orderCost(entry)) }}</td>
              <td><button v-if="ticketState(entry) !== '已出票'" type="button" class="text-button" :disabled="busy || conflict"
                :aria-label="attendeeNames(entry) + '整单标为已出票'" @click.stop="issue(entry)">整单标为已出票</button><span v-else>—</span></td>
            </tr>
          </tbody>
        </table>
        <p v-if="!visibleOrders.length" class="empty">暂无符合条件的客户</p>
      </template>

      <RegistrationDetail v-else-if="view === 'detail' && selected" :key="selected.id" :entry="selected" :busy="busy"
        @edit="startForm(selected.kind, selected)"
        @convert="startForm('formal', undefined, selected)" @remove="deleteCandidate = selected"
        @issue="(id, issued) => selected && issue(selected, id, issued)"
        @payment="(paid, refund) => selected && update(selected, { paid_cents: paid, refund_cents: refund }, '已保存收款。')">
      </RegistrationDetail>

      <RegistrationForm v-else-if="view === 'form' && draft" :initial="draft" :title="formTitle" :busy="busy"
        :scenes="sceneChoices" @save="saveForm">
      </RegistrationForm>

      <section v-if="deleteCandidate" class="panel stack" role="alert">
        <p>删除「{{ attendeeNames(deleteCandidate) }}」的登记？</p>
        <div class="actions">
          <button type="button" :disabled="busy" @click="deleteCandidate = undefined">取消</button>
          <button type="button" class="danger" :disabled="busy || conflict" @click="remove(deleteCandidate)">确认删除</button>
        </div>
      </section>
    </main>
    <nav v-if="access === 'ready' && (view === 'home' || view === 'quotes' || view === 'stats')" class="app-dock" aria-label="主导航">
      <div class="dock-inner home-dock">
        <button type="button" class="dock-tab" :aria-current="view === 'home' && kind === 'formal' ? 'page' : undefined"
          @click="showHome('formal')">
          <span class="dock-icon calendar-icon" aria-hidden="true">
            <span v-if="pendingOrderCount" class="nav-count">{{ pendingOrderCount }}</span>
          </span>
          <span>订单</span>
          <span v-if="pendingOrderCount" class="sr-only">未全部出票 {{ pendingOrderCount }} 单</span>
        </button>
        <button type="button" class="dock-tab" :aria-current="view === 'home' && kind === 'intent' ? 'page' : undefined"
          @click="showHome('intent')">
          <span class="dock-icon person-icon" aria-hidden="true">
            <span v-if="pendingIntentCount" class="nav-count">{{ pendingIntentCount }}</span>
          </span>
          <span>意向</span>
          <span v-if="pendingIntentCount" class="sr-only">待转正式登记 {{ pendingIntentCount }} 笔</span>
        </button>
        <button type="button" class="dock-add" :disabled="busy" @click="startForm(view === 'home' ? kind : 'formal')">
          <span class="add-icon" aria-hidden="true">+</span><span>新增登记</span>
        </button>
        <button type="button" class="dock-tab" :aria-current="view === 'quotes' ? 'page' : undefined" @click="showSection('quotes')">
          <svg class="dock-icon quote-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 3h9l8 8a2 2 0 0 1 0 3l-7 7a2 2 0 0 1-3 0l-8-8V4a1 1 0 0 1 1-1Z"/><circle cx="8" cy="8" r="1.6"/></svg><span>报价</span>
        </button>
        <button type="button" class="dock-tab" :aria-current="view === 'stats' ? 'page' : undefined" @click="showSection('stats')">
          <span class="dock-icon stats-icon" aria-hidden="true"></span><span>统计</span>
        </button>
      </div>
    </nav>
    <div v-else-if="access === 'ready' && view === 'scene' && scene" class="app-dock">
      <div class="dock-inner">
        <button type="button" class="primary dock-primary" :disabled="busy" @click="startForm('formal')">＋ 新增客户</button>
      </div>
    </div>
  </div>
</template>
