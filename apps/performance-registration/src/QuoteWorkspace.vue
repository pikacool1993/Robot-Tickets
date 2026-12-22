<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  inspect,
  readPack,
  adjust,
  cents,
  customerText,
  resolveRepair,
  type Pack,
  type Row,
  type Position,
} from 'quotation-engine'
const props = defineProps<{ owner: string }>()
const storage = 'quotation:' + props.owner
const pack = ref<Pack>(),
  file = ref<HTMLInputElement>(),
  message = ref(''),
  problem = ref('')
const source = ref(''),
  original = ref(''),
  filter = ref(''),
  custom = ref(''),
  revision = ref(''),
  preview = ref(''),
  output = ref<HTMLTextAreaElement>()
const issues = ref<{ line: number; reason: string }[]>([]),
  positions = ref<Position[]>([])
const excludedLines = ref<number[]>([]),
  correctionPrices = ref<Record<number, string[]>>({})
type Item = { row: Row; cost: number[]; price: number[]; selected: boolean }
const items = ref<Item[]>([])
type Snapshot = {
  source: string
  items: Item[]
  positions: Position[]
  excludedLines?: number[]
  revision: string
  at: string
}
const history = ref<Snapshot[]>([])
try {
  const json = localStorage.getItem(storage)
  if (json) pack.value = readPack(json)
  history.value = JSON.parse(localStorage.getItem(storage + ':history') || '[]')
} catch {
  problem.value = '本机数据读取失败，请重新导入规则包。'
}
const currentPack = computed(() =>
  pack.value ? 'R' + pack.value.release : '内置规则',
)
async function install(e: Event) {
  const input = e.target as HTMLInputElement
  const f = input.files?.[0]
  input.value = ''
  if (!f) return
  try {
    if (f.size > 500000) throw Error('规则包过大')
    const next = readPack(await f.text())
    if (
      !confirm(
        `应用 R${next.release}（${next.rules.length} 条扩展模板）？下次解析生效。`,
      )
    )
      return
    localStorage.setItem(storage, JSON.stringify(next))
    pack.value = next
    problem.value = ''
    message.value = '规则已保存，下次解析生效。'
  } catch (e) {
    problem.value = String(e)
  }
}
function resetPack() {
  localStorage.removeItem(storage)
  pack.value = undefined
  message.value = '下次解析将使用内置规则。'
}
const money = (values: number[]) => values.map((v) => String(v / 100)).join('-')
function make(row: Row): Item {
  const cost = row.price.split('-').map(cents)
  const selected = !row.warning && cost.every(Number.isFinite)
  return {
    row,
    cost: selected ? cost : [],
    price: selected ? [...cost] : [],
    selected,
  }
}
const stale = computed(() => source.value !== original.value)
const ready = computed(
  () =>
    !stale.value &&
    items.value.length > 0 &&
    !issues.value.length &&
    items.value.every(
      (x) => !x.row.warning && (x.price.length || x.row.price === '无'),
    ),
)
const visible = computed(() =>
  items.value.filter(({ row: r }) =>
    [r.date, r.area, r.face, r.seat, r.event]
      .join(' ')
      .toLowerCase()
      .includes(filter.value.trim().toLowerCase()),
  ),
)
const picked = computed(() =>
  visible.value.filter((x) => x.selected && x.price.length),
)
function select(on: boolean) {
  for (const x of visible.value) x.selected = !!x.price.length && on
}
function clear() {
  source.value =
    original.value =
    filter.value =
    preview.value =
    message.value =
    problem.value =
      ''
  items.value = []
  issues.value = []
  positions.value = []
  excludedLines.value = []
  correctionPrices.value = {}
}
async function paste() {
  try {
    source.value = await navigator.clipboard.readText()
  } catch {
    problem.value = '请在输入框内长按或按 Ctrl+V 粘贴。'
  }
}
function parseSource() {
  if (items.value.length && !confirm('重新解析会重置本次调价，继续？')) return
  const audit = inspect(source.value, pack.value?.rules)
  items.value = audit.rows.map(make)
  positions.value = audit.positions
  original.value = source.value
  revision.value = currentPack.value
  filter.value = message.value = problem.value = ''
  issues.value = audit.issues.filter(
    (i) => !audit.rows.some((r) => r.line === i.line && r.repair),
  )
  excludedLines.value = []
  correctionPrices.value = {}
  for (const issue of issues.value) {
    if (issue.reason.includes('价格数与日期不符')) {
      const row = audit.rows.find((r) => r.line === issue.line)
      if (row)
        correctionPrices.value[issue.line] = row.date
          .split('/')
          .map((_, i) => row.price.split('/')[i] || '')
    }
  }
}
function repair(x: Item) {
  const i = items.value.indexOf(x),
    rows = resolveRepair(x.row)
  if (!rows.length) return
  for (const p of positions.value) {
    if (p.first === i) p.count = rows.length
    else if (p.first > i) p.first += rows.length - 1
  }
  items.value.splice(i, 1, ...rows.map(make))
}

function resolveDateIssue(issue: { line: number; reason: string }) {
  const values = correctionPrices.value[issue.line] || []
  const valid = /^(?:无|\d+(?:\.\d{1,2})?)$/
  if (values.length < 2 || values.some((v) => !valid.test(v.trim()))) {
    problem.value =
      '每个日期都要填写价格或“无”；未知价格请排除该行或等待供应商确认。'
    return
  }
  const first = items.value.findIndex(
    (x) => x.row.line === issue.line && x.row.warning,
  )
  if (first < 0) return
  const original = items.value[first].row
  const days = original.date.split('/')
  if (days.length !== values.length) {
    problem.value = '日期数量和价格数量不匹配。'
    return
  }
  const rows = days.map((date, i) => ({
    ...original,
    date,
    price: values[i].trim(),
    warning: '',
    repair: undefined,
  }))
  const delta = rows.length - 1
  for (const p of positions.value) {
    if (p.line === issue.line) p.count = rows.length
    else if (p.first > first) p.first += delta
  }
  items.value.splice(first, 1, ...rows.map(make))
  issues.value = issues.value.filter((x) => x !== issue)
  delete correctionPrices.value[issue.line]
  problem.value = ''
  message.value = `已按 ${days.length} 个日期保存价格，请检查表格。`
}
function excludeIssue(issue: { line: number; reason: string }) {
  const indices = items.value
    .map((x, i) => (x.row.line === issue.line ? i : -1))
    .filter((i) => i >= 0)
  if (!indices.length) {
    issues.value = issues.value.filter((x) => x !== issue)
    return
  }
  const first = indices[0]
  items.value = items.value.filter((x) => x.row.line !== issue.line)
  positions.value = positions.value
    .filter((p) => p.line !== issue.line)
    .map((p) => ({
      ...p,
      first: p.first - indices.filter((i) => i < p.first).length,
    }))
  excludedLines.value = [...new Set([...excludedLines.value, issue.line])]
  issues.value = issues.value.filter((x) => x !== issue)
  delete correctionPrices.value[issue.line]
  message.value = `已排除第 ${issue.line} 行，预览时不会输出此行。`
  problem.value = ''
}
function apply(delta: number) {
  if (!Number.isSafeInteger(delta) || Math.abs(delta) > 99999999999) {
    problem.value = '请填写有效的正金额，最多两位小数。'
    return
  }
  const changes = picked.value.map((x) =>
    delta ? adjust(x.cost, x.price, delta) : [...x.cost],
  )
  if (changes.some((a) => a.some((v) => v > 99999999999))) {
    problem.value = '金额超出范围'
    return
  }
  picked.value.forEach((x, i) => (x.price = changes[i]))
  problem.value = ''
  message.value =
    delta < 0 ? '已减价，最多减至成本。' : `已更新 ${changes.length} 条`
}
function manual(x: Item, e: Event) {
  const input = e.target as HTMLInputElement
  const a = input.value.trim().split('-').map(cents)
  if (a.length !== x.cost.length || !a.every(Number.isFinite) || a[0] > a[1])
    problem.value = '请输入有效客户价，区间格式如 400-500。'
  else {
    x.price = a
    problem.value = ''
  }
  input.value = money(x.price)
}
function diff(x: Item) {
  return x.price.map((v, i) => v - x.cost[i])
}
function show(only: boolean) {
  problem.value = message.value = ''
  try {
    preview.value = only
      ? picked.value
          .map(({ row: r, price }) =>
            [
              r.event,
              r.date,
              r.face,
              r.area,
              r.seat,
              money(price),
              r.stock && '余' + r.stock,
              r.note,
            ]
              .filter(Boolean)
              .join(' '),
          )
          .join('\n')
      : customerText(
          original.value,
          positions.value,
          items.value.map((x) => money(x.price) || '无'),
          excludedLines.value,
        )
  } catch (e) {
    problem.value = String(e)
  }
}
async function copy() {
  try {
    await navigator.clipboard.writeText(preview.value)
    preview.value = ''
    message.value = '已复制客户报价'
  } catch {
    output.value?.select()
    message.value = '请手动复制选中的文本。'
  }
}
function persist(next: Snapshot[]) {
  try {
    localStorage.setItem(storage + ':history', JSON.stringify(next))
    history.value = next
    message.value = '已更新本机历史'
  } catch {
    problem.value = '本机保存失败，请检查剩余空间。'
  }
}
function save() {
  persist(
    JSON.parse(
      JSON.stringify(
        [
          {
            source: original.value,
            items: items.value,
            positions: positions.value,
            excludedLines: excludedLines.value,
            revision: revision.value,
            at: new Date().toLocaleString(),
          },
          ...history.value,
        ].slice(0, 30),
      ),
    ),
  )
}
function restore(s: Snapshot) {
  if (source.value && !confirm('载入历史将替换当前草稿，继续？')) return
  clear()
  const h = JSON.parse(JSON.stringify(s))
  source.value = original.value = h.source
  items.value = h.items
  positions.value = h.positions
  excludedLines.value = h.excludedLines || []
  revision.value = h.revision
}
</script>
<template>
  <section class="stack quote">
    <div class="between page-heading">
      <h1>客户报价</h1>
      <small
        >{{ currentPack }} · {{ pack?.rules.length || 0 }} 条扩展模板</small
      >
    </div>
    <details class="panel">
      <summary>规则包与本机历史 · {{ history.length }}</summary>
      <div class="tools">
        <input
          hidden
          ref="file"
          type="file"
          accept=".json"
          @change="install"
        /><button @click="file?.click()">导入规则包</button
        ><button v-if="pack" @click="resetPack">恢复内置规则</button
        ><small>仅本机保存最近 30 份</small>
      </div>
      <div v-for="(h, i) in history" class="between">
        <button class="record" @click="restore(h)">
          {{ h.at }} · {{ h.source.split('\n')[0] }}</button
        ><button @click="persist(history.filter((_, j) => j !== i))">
          删除
        </button>
      </div>
    </details>
    <div class="panel stack">
      <div class="between">
        <h2>供应商原文</h2>
        <button class="text-button" @click="paste">粘贴</button>
      </div>
      <textarea
        v-model="source"
        :rows="items.length ? 3 : 8"
        placeholder="粘贴供应商报价，保留原始换行"
      />
      <div class="between">
        <button @click="clear">清空</button
        ><small v-if="items.length && stale">原文已变更，请重新解析</small
        ><button
          class="primary"
          :disabled="!source.trim()"
          @click="parseSource"
        >
          {{ items.length ? '重新解析' : '解析报价' }}
        </button>
      </div>
    </div>
    <p v-if="problem" class="error">{{ problem }}</p>
    <small v-else role="status">{{ message }}</small>
    <template v-if="!stale">
      <div class="panel stack" v-for="issue in issues">
        <b>第 {{ issue.line }} 行 · {{ issue.reason }}</b>
        <p>{{ original.split('\n')[issue.line - 1] }}</p>
        <div
          v-if="issue.reason.includes('价格数与日期不符')"
          class="tools correction-prices"
        >
          <label
            v-for="(day, index) in (
              items.find((x) => x.row.line === issue.line)?.row.date || ''
            ).split('/')"
            :key="day"
            >{{ day }}
            <input
              v-model.trim="correctionPrices[issue.line][index]"
              placeholder="价格或无"
            />
          </label>
          <button class="primary" @click="resolveDateIssue(issue)">
            保存逐日价格
          </button>
        </div>
        <button
          v-if="issue.reason.includes('沿用')"
          @click="issues = issues.filter((x) => x !== issue)"
        >
          已核对，保留原文</button
        ><button class="text-button" @click="excludeIssue(issue)">
          排除此行，继续预览其他报价</button
        ><small>价格未知时不要填“无”。</small>
      </div>
      <template v-for="x in items"
        ><div
          class="panel stack"
          v-if="
            x.row.warning && !issues.some((issue) => issue.line === x.row.line)
          "
        >
          <b>第 {{ x.row.line }} 行 · {{ x.row.warning }}</b>
          <p>{{ original.split('\n')[x.row.line - 1] }}</p>
          <div class="tools" v-if="x.row.repair">
            <label v-for="(d, i) in x.row.repair.dates"
              >{{ d
              }}<input
                v-model.trim="x.row.repair.prices[i]"
                placeholder="价格或无" /></label
            ><button
              :disabled="!resolveRepair(x.row).length"
              @click="repair(x)"
            >
              确认逐日价格
            </button>
          </div>
          <small v-else>请修改原文并重新解析。</small>
        </div></template
      >
      <template v-if="items.length">
        <div class="panel stack">
          <div class="between">
            <h2>报价明细 · {{ items.length }} 条</h2>
            <small>{{ revision }} · 已选 {{ picked.length }} 条</small>
          </div>
          <input
            type="search"
            v-model="filter"
            placeholder="筛选日期、票面、区域或座位"
          />
          <div class="tools">
            <button @click="select(true)">全选</button
            ><button @click="select(false)">取消全选</button
            ><small>仅调节当前筛选中勾选的条目</small>
          </div>
          <div class="tools">
            <button
              v-for="d in [-100, -50, 50, 100]"
              :disabled="!picked.length"
              @click="apply(d * 100)"
            >
              {{ d > 0 ? '+' : '' }}{{ d }}</button
            ><button @click="apply(0)" :disabled="!picked.length">重置</button>
          </div>
          <div class="tools">
            <input
              v-model="custom"
              inputmode="decimal"
              placeholder="自定义金额"
            /><button
              v-for="sign in [-1, 1]"
              :disabled="!picked.length || !(cents(custom) > 0)"
              @click="apply(sign * cents(custom))"
            >
              {{ sign > 0 ? '加价' : '减价' }}
            </button>
          </div>
          <div class="grid">
            <table>
              <thead>
                <tr>
                  <th>选</th>
                  <th>日期</th>
                  <th>票面</th>
                  <th>区域 / 座位</th>
                  <th>成本</th>
                  <th>已加价</th>
                  <th>客户价</th>
                </tr>
              </thead>
              <tbody>
                <template v-for="(x, i) in visible"
                  ><tr v-if="!i || visible[i - 1].row.event !== x.row.event">
                    <td colspan="7" class="event">{{ x.row.event }}</td>
                  </tr>
                  <tr :class="{ loss: diff(x).some((v) => v < 0) }">
                    <td>
                      <input
                        type="checkbox"
                        v-model="x.selected"
                        :disabled="!x.price.length"
                        :aria-label="'选择第' + (i + 1) + '项'"
                      />
                    </td>
                    <td>{{ x.row.date || '—' }}</td>
                    <td>{{ x.row.face || '—' }}</td>
                    <td>
                      {{
                        [
                          x.row.area,
                          x.row.seat,
                          x.row.stock && '余' + x.row.stock,
                          x.row.note,
                        ]
                          .filter(Boolean)
                          .join(' ') || '—'
                      }}
                    </td>
                    <td>{{ x.row.price || '待核对' }}</td>
                    <td>
                      {{
                        diff(x)
                          .map((v) => v / 100)
                          .join(' / ') || '—'
                      }}
                    </td>
                    <td>
                      <input
                        v-if="x.price.length"
                        :value="money(x.price)"
                        :aria-label="'客户价' + (i + 1)"
                        @change="manual(x, $event)"
                      /><span v-else>{{
                        x.row.warning ? '待核对' : '无票'
                      }}</span>
                    </td>
                  </tr></template
                >
              </tbody>
            </table>
          </div>
          <div class="tools">
            <button :disabled="!ready" @click="save">保存历史</button
            ><button :disabled="!ready || !picked.length" @click="show(true)">
              预览选中</button
            ><button class="primary" :disabled="!ready" @click="show(false)">
              预览全部
            </button>
          </div>
          <small
            >全部预览保留原排版，包含未勾选项。未调价的条目将按成本显示。{{
              excludedLines.length
                ? ' 已排除 ' + excludedLines.length + ' 行待确认内容。'
                : ''
            }}</small
          >
        </div>
      </template></template
    >
    <div class="shade" v-if="preview">
      <div class="panel stack">
        <h2>客户报价预览</h2>
        <textarea readonly ref="output" :value="preview" rows="14" /><small>{{
          message || '请核对价格及原文备注后复制。'
        }}</small>
        <div class="between">
          <button @click="preview = ''">返回调整</button
          ><button class="primary" @click="copy">复制报价</button>
        </div>
      </div>
    </div>
  </section>
</template>
<style scoped>
.quote {
  gap: 12px;
}
.tools {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.tools input {
  width: 116px;
}
.tools button {
  flex: auto;
}
.grid {
  overflow: auto;
  max-height: 50vh;
}
table {
  border-spacing: 0;
  width: 100%;
  font-variant-numeric: tabular-nums;
}
td,
th {
  text-align: left;
  padding: 6px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}
th {
  position: sticky;
  top: 0;
  background: #f5f7fc;
  color: var(--quiet);
  font-size: 12px;
}
.grid input[type='checkbox'] {
  width: 18px;
  accent-color: var(--blue);
}
td input:not([type='checkbox']) {
  width: 108px;
  font-weight: 600;
}
.event {
  background: var(--soft);
  white-space: normal;
}
.loss {
  color: var(--danger);
  background: #fff0ee;
}
summary {
  cursor: pointer;
}
details .tools {
  margin: 10px 0;
}
.shade {
  position: fixed;
  inset: 0;
  background: #09163080;
  display: grid;
  place-items: center;
  z-index: 99;
}
.shade .panel {
  width: min(94vw, 620px);
  max-height: 90dvh;
  overflow: auto;
  padding: 18px;
}
.record {
  white-space: normal;
  text-align: left;
  border: none;
}
.quote textarea {
  line-height: 1.7;
}
.quote button {
  font-size: 13px;
}
@media (max-width: 700px) {
  .grid table,
  .grid tbody {
    display: block;
  }
  .grid thead {
    display: none;
  }
  .grid tr {
    display: grid;
    grid-template-columns: 30px 1fr 1fr minmax(92px, 1.25fr);
    align-items: center;
    border-bottom: 1px solid var(--line);
    padding: 5px 0;
  }
  .grid td {
    white-space: normal;
    overflow-wrap: anywhere;
    border: 0;
    padding: 3px;
    font-size: 13px;
  }
  .grid td.event {
    grid-column: 1/-1;
    padding: 6px;
  }
  .grid td:nth-child(5) {
    grid-column: 2;
  }
  .grid td:nth-child(5)::before {
    content: '成本';
  }
  .grid td:nth-child(6)::before {
    content: '已加价';
  }
  .grid td:nth-child(7)::before {
    content: '客户价';
  }
  .grid td::before {
    display: block;
    color: var(--quiet);
    font-size: 11px;
  }
  .grid td input:not([type='checkbox']) {
    width: 100%;
    padding-inline: 4px;
  }
  .grid td:nth-child(4) {
    text-align: right;
  }
}
</style>
