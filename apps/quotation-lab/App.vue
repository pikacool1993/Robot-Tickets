<script setup lang="ts">
import { computed, ref, watch, onMounted } from 'vue'
import { createClient, type SupabaseClient } from '@supabase/supabase-js'
import {
  parse,
  inspect,
  equal,
  ruleKey,
  describeRule,
  RULE_KIND_EXAMPLES,
  readPack,
  rulePack,
  type Rule,
  type Sample,
  type Pack,
} from 'quotation-engine'
const cloudUrl = import.meta.env.VITE_SUPABASE_URL as string | undefined
const cloudKey = import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY as
  string | undefined
const supabase: SupabaseClient | null =
  cloudUrl && cloudKey ? createClient(cloudUrl, cloudKey) : null
type State = {
  revision: number
  rules: Rule[]
  samples: Sample[]
  reports: unknown[]
  releases?: Pack[]
}
const fileInput = ref<HTMLInputElement>()
const cloudEmail = ref(''),
  cloudPassword = ref(''),
  cloudUser = ref(''),
  cloudOpen = ref(false),
  cloudBusy = ref(false)

async function cloudLogin() {
  if (!supabase)
    return (error.value = '未配置 Supabase 地址和 Publishable Key。')
  cloudBusy.value = true
  error.value = ''
  try {
    const { error: e } = await supabase.auth.signInWithPassword({
      email: cloudEmail.value,
      password: cloudPassword.value,
    })
    if (e) throw e
    cloudOpen.value = false
    notice.value = '云端登录成功。'
  } catch (e) {
    error.value = '云端登录失败：' + String(e)
  } finally {
    cloudBusy.value = false
  }
}
async function cloudLogout() {
  if (supabase) await supabase.auth.signOut()
  cloudUser.value = ''
}
async function publishCloud() {
  if (!supabase)
    return (error.value = '未配置 Supabase 地址和 Publishable Key。')
  if (!cloudUser.value) return (cloudOpen.value = true)
  if (!rules.value.length) return (error.value = '当前没有可发布的规则。')
  cloudBusy.value = true
  error.value = ''
  try {
    const release = String(Date.now())
    const pack = rulePack(release, rules.value)
    const { data: old } = await supabase
      .from('quotation_rule_versions')
      .select('id')
      .eq('is_published', true)
      .maybeSingle()
    if (old) {
      const { error: e } = await supabase
        .from('quotation_rule_versions')
        .update({ is_published: false })
        .eq('id', old.id)
      if (e) throw e
    }
    const { error: e } = await supabase
      .from('quotation_rule_versions')
      .insert({
        release,
        engine_version: pack.engine,
        rules: pack.rules,
        note: '由报价研习室发布',
        is_published: true,
        supersedes_id: old?.id || null,
      })
    if (e) throw e
    notice.value = `已发布云端规则 R${release}，正式报价 App 下次打开时会提示更新。`
  } catch (e) {
    error.value = '云端发布失败：' + String(e)
  } finally {
    cloudBusy.value = false
  }
}
function remove(r: Rule) {
  if (confirm('停用此规则？'))
    void commit(
      rules.value.filter((t) => ruleKey(t) !== ruleKey(r)),
      '规则已停用。',
    )
}
function openSample(e: Event) {
  const el = e.target as HTMLSelectElement
  source.value = el.value
  el.value = ''
}
const db = ref<State>(),
  busy = ref(false),
  error = ref(''),
  notice = ref(''),
  source = ref(''),
  line = ref(0),
  editing = ref(''),
  mode = ref('heading'),
  prefix = ref(''),
  seat = ref(''),
  manage = ref(false)
const rules = computed(() => db.value?.rules ?? [])
const lines = computed(() => source.value.split(/\r?\n/))
const audit = computed(() => inspect(source.value, rules.value))
const problems = computed(() =>
  audit.value.issues.filter((i) => i.reason !== '未定位到报价'),
)
const raw = computed(() => lines.value[line.value - 1]?.trim() || '')
const active = computed(() => line.value > 0 || !!editing.value)
const examples = computed(() => db.value?.samples ?? [])
async function load() {
  try {
    const response = await fetch('/api/lab')
    if (!response.ok) throw Error('读取失败')
    const { seed, ...data } = await response.json()
    db.value = data
    error.value = ''
  } catch {
    error.value = '无法连接本地研习室，请检查服务并刷新。'
  }
}
load()
if (supabase) {
  supabase.auth.getSession().then(({ data }) => {
    cloudUser.value = data.session?.user.email || ''
  })
  supabase.auth.onAuthStateChange(
    (_e, session) => (cloudUser.value = session?.user.email || ''),
  )
}
function close() {
  line.value = 0
  editing.value = ''
  error.value = ''
  notice.value = ''
}
watch(source, close)
function edit(n: number, r?: Rule) {
  close()
  manage.value = false
  line.value = n
  editing.value = r ? ruleKey(r) : ''
  const text = raw.value
  const title = text.match(/^(\d{3,5})\s*([^\d]+)$/)
  const amount = text.match(/^([^\d]+?)\s*\d+$/)
  const surcharge = text.match(/([\u4e00-\u9fffA-Za-z0-9]+?)(?:\+|加)\s*\d/)
  mode.value = r
    ? r.kind || 'label'
    : title
      ? 'heading'
      : surcharge
        ? 'surcharge'
        : amount
        ? 'label'
        : 'section'
  prefix.value = r?.prefix ?? title?.[2] ?? surcharge?.[1] ?? amount?.[1] ?? text
  seat.value = r?.seat || prefix.value
}
const trial = computed(() => {
  if (!active.value || !db.value) return null
  const label = prefix.value.trim()
  if (!label) return { reason: '请填写固定文字。' }
  const r: Rule =
    mode.value === 'label'
      ? { prefix: label, seat: seat.value.trim() || label }
      : { kind: mode.value as Rule['kind'], prefix: label, seat: '' }
  const next = rules.value.filter((t) => ruleKey(t) !== editing.value)
  if (next.some((t) => ruleKey(t) === ruleKey(r)))
    return { reason: '已有相同规则，无需重复添加。' }
  next.splice(
    editing.value
      ? rules.value.findIndex((t) => ruleKey(t) === editing.value)
      : next.length,
    0,
    r,
  )
  try {
    rulePack('1', next)
  } catch {
    return { reason: '请检查固定文字。票面和价格由系统提取，无需填写数字。' }
  }
  const result = inspect(source.value, next)
  const rows = result.rows.filter(
    (row, i) => !audit.value.rows.some((old) => equal([old], [row])),
  )
  if (!editing.value) {
    const hit =
      mode.value === 'heading'
        ? raw.value.replace(/^\d{3,5}\s*/, '') === label
        : mode.value === 'section'
          ? raw.value === label
          : mode.value === 'surcharge'
            ? raw.value.includes(label) && /(?:加|\+)\s*\d/.test(raw.value.slice(raw.value.indexOf(label)))
          : raw.value.replace(/\s*\d+$/, '') === label
    if (!hit) return { reason: '这条规则没有匹配选中的原文，请检查固定文字。' }
    if (mode.value !== 'surcharge' && (!rows.length || rows.every((row) => row.warning)))
      return { reason: '没有识别出新的有效条目。若原结果正确，直接跳过即可。' }
  }
  return { rules: next, result, rows, reason: '' }
})
async function commit(nextRules: Rule[], msg: string) {
  if (!db.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const state = db.value
    for (const s of state.samples) {
      if (!s.expected) continue
      const old = parse(s.text, state.rules),
        updated = parse(s.text, nextRules)
      for (const n of new Set(
        [...old, ...updated, ...s.expected].map((r) => r.line),
      )) {
        const gold = s.expected.filter((r) => r.line === n)
        if (
          equal(
            old.filter((r) => r.line === n),
            gold,
          ) &&
          !equal(
            updated.filter((r) => r.line === n),
            gold,
          )
        )
          throw Error(`会改错「${s.text.split('\n')[0]}」第 ${n} 行，未保存。`)
      }
    }
    const pack = rulePack(String(state.revision + 1) + '1', nextRules)
    const next = {
      ...state,
      rules: pack.rules,
      releases: [pack, ...(state.releases || [])],
    }
    const response = await fetch('/api/lab', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(next),
    })
    if (!response.ok)
      throw Error(
        response.status === 409
          ? '其他窗口已更新规则，请刷新后重试。'
          : '本地保存失败，请重试。',
      )
    next.revision = await response.json()
    db.value = next
    close()
    notice.value = msg
  } catch (e) {
    error.value = String(e)
  } finally {
    busy.value = false
  }
}
function save() {
  if (trial.value?.rules)
    void commit(
      trial.value.rules,
      editing.value ? '已更新规则。' : '已加入原有规则，报价已重新解析。',
    )
}
function download() {
  if (!db.value) return
  const latest = db.value.releases?.[0]
  const id =
    latest && JSON.stringify(latest.rules) === JSON.stringify(rules.value)
      ? latest.release
      : String(db.value.revision) + '1'
  const pack = rulePack(id, rules.value)
  const a = document.createElement('a')
  a.href = URL.createObjectURL(
    new Blob([JSON.stringify(pack, null, 2)], { type: 'application/json' }),
  )
  a.download = `quotation-R${id}.json`
  a.click()
  URL.revokeObjectURL(a.href)
  notice.value = `已导出 ${rules.value.length} 条规则。在报价 App 的「规则包与本机历史」中导入此文件。`
}
async function importFile(e: Event) {
  const el = e.target as HTMLInputElement
  const file = el.files?.[0]
  el.value = ''
  if (!file) return
  try {
    const text = await file.text()
    if (file.name.endsWith('.txt')) {
      source.value = text
      return
    }
    const pack = readPack(text)
    const extra = pack.rules.filter(
      (r) => !rules.value.some((t) => ruleKey(t) === ruleKey(r)),
    )
    if (!extra.length) {
      notice.value = '没有新规则，已有规则保持不变。'
      return
    }
    if (confirm(`追加 ${extra.length} 条新规则，保留已有规则？`))
      await commit([...rules.value, ...extra], '已合并规则包。')
  } catch (e) {
    error.value = String(e)
  }
}
function restore(pack: Pack) {
  if (
    confirm(
      `恢复 R${pack.release} 的 ${pack.rules.length} 条规则？当前版本仍可在历史中查看。`,
    )
  )
    void commit(pack.rules, '已恢复所选版本。')
}
</script>
<template>
  <div :inert="busy">
    <header>
      <b>✦　报价研习室</b
      ><button @click="manage = true">已有规则 · {{ rules.length }}</button
      ><span v-if="cloudUser">{{ cloudUser }}</span
      ><button v-if="cloudUser" @click="cloudLogout">退出云端</button
      ><button v-else @click="cloudOpen = true">云端登录</button
      ><button
        class="primary"
        :disabled="!rules.length || active || cloudBusy"
        @click="download"
      >
        导出全部规则</button
      ><button
        class="primary"
        :disabled="!rules.length || active || cloudBusy"
        @click="publishCloud"
      >
        发布到云端
      </button>
    </header>
    <div v-if="cloudOpen" class="overlay">
      <article>
        <h2>Supabase 云端登录</h2>
        <label>邮箱<input v-model="cloudEmail" type="email" /></label
        ><label>密码<input v-model="cloudPassword" type="password" /></label>
        <div class="bar">
          <button @click="cloudOpen = false">取消</button
          ><button class="primary" :disabled="cloudBusy" @click="cloudLogin">
            登录
          </button>
        </div>
      </article>
    </div>
    <main>
      <p role="alert" v-if="error" class="alert">{{ error }}</p>
      <p v-if="notice" role="status">{{ notice }}</p>
      <article>
        <div class="bar">
          <h2>供应商报价</h2>
          <select aria-label="打开旧样本" @change="openSample">
            <option value="">打开旧样本</option>
            <option v-for="s in examples" :value="s.text">
              {{ s.text.split('\n')[0] }} · {{ s.text.split('\n').length }} 行
            </option></select
          ><button @click="fileInput?.click()">导入文件</button
          ><input
            hidden
            ref="fileInput"
            type="file"
            accept=".txt,.json"
            @change="importFile"
          /><button @click="source = ''">清空</button>
        </div>
        <textarea
          v-model="source"
          :rows="source.trim() ? 5 : 10"
          :disabled="!db"
          placeholder="在这里粘贴报价，自动使用已有规则解析。"
        />
      </article>
      <template v-if="source.trim() && db">
        <div class="bar">
          <h2>
            识别结果 · {{ audit.rows.filter((r) => !r.warning).length }} 条
          </h2>
          <span v-if="problems.length" class="alert"
            >{{ problems.length }} 处需核对</span
          ><span v-else-if="audit.rows.length"
            >未发现异常，核对无误即可跳过</span
          ><span v-else>未识别出报价，请点原文行添加规则</span>
        </div>
        <div class="work">
          <article>
            <h3>点击原文行添加规则</h3>
            <div class="scroll">
              <template v-for="(text, i) in lines"
                ><button
                  v-if="text.trim()"
                  class="line"
                  :class="{
                    selected: i + 1 === line,
                    issue: problems.some((p) => p.line === i + 1),
                  }"
                  @click="edit(i + 1)"
                >
                  <small>{{ i + 1 }}</small>
                  <div>
                    {{ text
                    }}<small
                      v-for="p in problems.filter((x) => x.line === i + 1)"
                      >{{ p.reason }}</small
                    >
                  </div>
                  <b>＋</b>
                </button></template
              >
            </div>
          </article>
          <article>
            <h3>{{ active ? '保存后的结果' : '当前报价明细' }}</h3>
            <div class="scroll">
              <table>
                <thead>
                  <tr>
                    <th
                      v-for="h in [
                        '行',
                        '日期',
                        '票面',
                        '区域',
                        '座位',
                        '成本',
                        '余票',
                      ]"
                    >
                      {{ h }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="r in trial?.result?.rows || audit.rows"
                    :class="{
                      issue: r.warning,
                      selected: trial?.rows?.includes(r),
                    }"
                    @click="edit(r.line)"
                  >
                    <td
                      v-for="v in [
                        r.line,
                        r.date,
                        r.face,
                        r.area,
                        r.seat,
                        r.price,
                        r.stock,
                      ]"
                    >
                      {{ v || '—' }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </article>
        </div>
      </template>
      <div v-if="manage" class="overlay" @click.self="manage = false">
        <article>
          <div class="bar">
            <h2>已有规则</h2>
            <button @click="manage = false">关闭</button>
          </div>
          <p v-if="error" class="alert">{{ error }}</p>
          <div v-for="r in rules" class="bar row">
            <span>{{ describeRule(r) }}</span><button @click="edit(0, r)">
              编辑</button
            ><button @click="remove(r)">停用</button>
          </div>
          <details>
            <summary>历史版本</summary>
            <div class="bar row" v-for="p in db?.releases">
              <span>R{{ p.release }} · {{ p.rules.length }} 条</span
              ><button @click="restore(p)">恢复</button>
            </div>
          </details>
        </article>
      </div>
      <div v-if="active" class="overlay" @click.self="close">
        <article>
          <div class="bar">
            <h2>{{ editing ? '编辑规则' : '添加规则' }}</h2>
            <button @click="close">取消</button>
          </div>
          <p v-if="line">第 {{ line }} 行　{{ raw }}</p>
          <label
            >这行表示什么？<select v-model="mode">
              <option value="heading">票面 + 区域，后续报价沿用</option>
              <option value="section">区域标题，后续报价沿用</option>
              <option value="label">固定名称 + 价格</option>
              <option value="surcharge">附加费用，不参与客户加价</option>
            </select></label
          >
          <label
            >{{
              mode === 'heading'
                ? '票面后面的文字'
                : mode === 'label'
                  ? '价格前面的文字'
                  : mode === 'surcharge'
                    ? '附加费用名称'
                  : '区域名称'
            }}<input v-model="prefix" /></label
          ><label v-if="mode === 'label'"
            >表格中的名称<input v-model="seat"
          /></label>
          <small>{{
            mode === 'heading'
              ? '例如 1580极致玩家，只填极致玩家'
              : mode === 'label'
                ? '例如 专席1800，只填专席'
                : mode === 'surcharge'
                  ? RULE_KIND_EXAMPLES.surcharge
                : '例如 贵宾席，填写完整标题'
          }}</small>
          <p v-if="error || trial?.reason" class="alert">
            {{ error || trial?.reason }}
          </p>
          <template v-else
            ><h3>预览 · {{ trial?.rows?.length }} 条变化</h3>
            <div class="preview">
              <div v-for="r in trial?.rows">
                {{
                  [r.date, r.face, r.area, r.seat, r.price, r.warning]
                    .filter(Boolean)
                    .join(' · ')
                }}
              </div>
            </div></template
          >
          <button class="primary" :disabled="!trial?.rules" @click="save">
            {{ editing ? '保存修改' : '加入已有规则' }}
          </button>
        </article>
      </div>
    </main>
  </div>
</template>
