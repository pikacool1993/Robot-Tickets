<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { api } from './api.ts'

const matchID = ref(''), loading = ref(false), error = ref(''), result = ref<any | null>(null)
const toast = ref('')
let toastTimer: ReturnType<typeof setTimeout> | undefined
onUnmounted(() => clearTimeout(toastTimer))
const rawText = computed(() => result.value ? JSON.stringify(result.value.detail ?? result.value, null, 2) : '')
const detail = () => result.value?.detail?.data || result.value?.detail || result.value
const pick = (...keys: string[]) => {
  const d = detail() || {}
  for (const key of keys) if (d[key] !== undefined && d[key] !== null && d[key] !== '') return d[key]
  return '—'
}
const team = (side: string) => ({ name: pick(`team${side}_name`, `team${side}`), logo: pick(`team${side}_logo`) })
const saleStatus = computed(() => {
  const value = pick('sale', 'sale_status')
  return { text: String(value) === '1' ? '已开启' : String(value) === '0' ? '未开启' : value, active: String(value) === '1' }
})
const formatDate = (value: any) => {
  if (value === '—') return value
  const date = typeof value === 'number' ? new Date(value < 20000000000 ? value * 1000 : value) : new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN', { hour12: false })
}
async function query() {
  const id = Number(matchID.value)
  if (!Number.isInteger(id) || id < 1) { error.value = '请输入正整数比赛 ID'; return }
  loading.value = true; error.value = ''; result.value = null
  try { result.value = await api.matchDetail(id) }
  catch (e) { error.value = e instanceof Error ? e.message : '查询失败' }
  finally { loading.value = false }
}
async function copyRaw() {
  if (!result.value) return
  try { await navigator.clipboard.writeText(rawText.value); toast.value = '已复制原始响应' }
  catch { toast.value = '复制失败，请检查浏览器剪贴板权限，或选中文本手动复制' }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.value = '' }, 3000)
}
</script>

<template>
  <section class="panel match-tool">
    <div v-if="toast" class="tool-toast" role="status">{{ toast }}</div>
    <div class="tool-heading">
      <h2>官方比赛详情查询</h2>
      <form class="tool-form" @submit.prevent="query">
        <label for="match-id">比赛 ID</label>
        <input id="match-id" v-model.trim="matchID" inputmode="numeric" placeholder="输入比赛 ID" />
        <button :disabled="loading">{{ loading ? '查询中…' : '查询详情' }}</button>
      </form>
    </div>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <template v-if="result">
      <section class="match-card">
        <div class="match-card-heading">
          <span class="match-number">比赛 ID {{ pick('id', 'match_id') }}</span>
          <span class="sale-status" :class="{ active: saleStatus.active }"><i></i>售票{{ saleStatus.text }}</span>
        </div>
        <div class="match-summary">
          <div class="team team-home">
            <img v-if="team('1').logo !== '—'" referrerpolicy="no-referrer" :src="team('1').logo" :alt="team('1').name" />
            <strong>{{ team('1').name }}</strong>
          </div>
          <div class="match-vs">VS</div>
          <div class="team team-away">
            <img v-if="team('2').logo !== '—'" referrerpolicy="no-referrer" :src="team('2').logo" :alt="team('2').name" />
            <strong>{{ team('2').name }}</strong>
          </div>
        </div>
        <dl class="match-facts">
          <div><dt>比赛时间</dt><dd>{{ formatDate(pick('time_s', 'start_time', 'match_time')) }}</dd></div>
          <div><dt>开售时间</dt><dd>{{ formatDate(pick('line_s_time', 'sale_start')) }}</dd></div>
          <div><dt>截止时间</dt><dd>{{ formatDate(pick('line_e_time', 'sale_end')) }}</dd></div>
        </dl>
      </section>
      <section class="raw-result">
        <div class="raw-result-head">
          <strong>原始响应 <span>JSON</span></strong>
          <div class="raw-actions">
            <button class="copy-button" @click="copyRaw">复制原始响应</button>
            <button class="clear-button" @click="result = null">清除</button>
          </div>
        </div>
        <pre tabindex="0" aria-label="比赛详情原始响应">{{ rawText }}</pre>
      </section>
    </template>
    <div v-else-if="!error" class="query-empty">{{ loading ? '正在获取比赛详情…' : '输入比赛 ID，查看球队、售票时间及原始响应' }}</div>
  </section>
</template>

<style scoped>
.match-tool{padding:20px;overflow:hidden}
.tool-heading{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.tool-heading h2{font-size:17px}
.tool-form{display:flex;align-items:center;gap:8px;margin:0}
.tool-form label{color:var(--text-secondary);font-size:12px;white-space:nowrap}
.tool-form input{width:168px;min-height:34px;height:34px;padding:0 10px}
.tool-form button,.raw-actions button{min-height:34px;padding:0 12px;font-size:12px;white-space:nowrap}
.match-card{margin-top:16px;border:1px solid var(--line);border-radius:10px;overflow:hidden;background:linear-gradient(120deg,#f6f9ff,#fff 65%)}
.match-card-heading{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:12px 16px 0;font-size:12px}
.match-number{color:var(--text-secondary);font-variant-numeric:tabular-nums}
.sale-status{display:inline-flex;align-items:center;gap:6px;color:var(--text-secondary);background:#f0f0f3;padding:4px 8px;border-radius:6px}
.sale-status i{width:6px;height:6px;border-radius:50%;background:currentColor}
.sale-status.active{background:#e8f7ed;color:#248a3d}
.match-summary{display:grid;grid-template-columns:minmax(0,1fr) 48px minmax(0,1fr);align-items:center;gap:16px;max-width:760px;margin:0 auto;padding:16px}
.team{display:flex;align-items:center;gap:12px;min-width:0;font-size:18px}
.team strong{overflow-wrap:anywhere;font-weight:650}
.team-home{justify-content:flex-start;text-align:right;flex-direction:row-reverse}
.team-away{justify-content:flex-start}
.team img{width:48px;height:48px;object-fit:contain;flex-shrink:0}
.match-vs{text-align:center;color:#8b98ad;font-size:18px;font-weight:700;font-style:italic}
.match-facts{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));margin:0;border-top:1px solid var(--line);background:#ffffffb3}
.match-facts div{display:grid;gap:5px;padding:12px 16px;min-width:0}
.match-facts div+div{border-left:1px solid var(--line)}
.match-facts dt{color:var(--text-secondary);font-size:12px}
.match-facts dd{margin:0;font-size:13px;font-weight:550;overflow-wrap:anywhere;font-variant-numeric:tabular-nums}
.raw-result{margin-top:16px;border:1px solid var(--line);border-radius:10px;overflow:hidden}
.raw-result-head{display:flex;justify-content:space-between;align-items:center;gap:8px;padding:8px 12px;border-bottom:1px solid var(--line)}
.raw-result-head strong{display:flex;align-items:center;gap:8px;font-size:13px}
.raw-result-head strong span{font-size:10px;color:var(--text-secondary);background:#f0f0f3;border-radius:4px;padding:3px 5px;font-weight:500}
.raw-actions{display:flex;gap:6px}
.copy-button{background:#eaf3ff;color:#0066cc}
.copy-button:hover:not(:disabled){background:#dcecff}
.clear-button{background:transparent;color:var(--text-secondary)}
.clear-button:hover:not(:disabled){background:#f0f0f3}
.raw-result pre{max-height:52vh;min-height:120px;overflow:auto;margin:0;padding:14px 16px;background:#f8f9fc;color:#344054;font:12px/1.65 ui-monospace,SFMono-Regular,Consolas,monospace;white-space:pre-wrap;overflow-wrap:anywhere;tab-size:2}
.query-empty{padding:32px 12px 18px;text-align:center;color:var(--text-secondary);font-size:13px}
.tool-toast{position:fixed;top:24px;left:50%;transform:translateX(-50%);max-width:calc(100vw - 32px);padding:10px 18px;background:#24292f;color:#fff;border-radius:8px;z-index:1000;box-shadow:0 4px 20px #0002;font-size:13px}
@media(max-width:700px){.match-tool{padding:16px}.tool-heading{align-items:flex-start;flex-direction:column}.tool-form{width:100%}.tool-form input{flex:1;min-width:0;width:auto}.team{flex-direction:column;gap:8px;text-align:center;font-size:15px}.team-home,.team-away{justify-content:center}.match-summary{gap:8px;padding:16px 12px}.match-facts{grid-template-columns:1fr}.match-facts div{grid-template-columns:72px minmax(0,1fr);gap:8px;padding:9px 12px}.match-facts div+div{border-left:0;border-top:1px solid var(--line)}.raw-result-head{flex-wrap:wrap}}
</style>
