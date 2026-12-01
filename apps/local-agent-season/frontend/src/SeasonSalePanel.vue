<script setup lang="ts">
import { computed, ref } from 'vue'
import { backend, type AutoRefreshSettings, type SeasonOrderDelay, type TaskView } from './bridge'
import FeishuPanel from './FeishuPanel.vue'
import OrderAlarm from './OrderAlarm.vue'

const props = defineProps<{ sale?: TaskView['sale']; autoRefresh?: AutoRefreshSettings; orderDelay?: SeasonOrderDelay; busy: boolean }>()
const emit = defineEmits<{ sync: []; settingsSaved: [] }>()
const dialog = ref<HTMLDialogElement>()
const settings = ref<HTMLDialogElement>()
const defaultSettings = (): AutoRefreshSettings => ({ enabled: false, intervalMinutes: 30 })
const defaultOrderDelay = (): SeasonOrderDelay => ({ orderMinMS: 4500, orderMaxMS: 7500 })
const draft = ref(defaultSettings())
const delayDraft = ref(defaultOrderDelay())
const saving = ref(false), settingsOpen = ref(false), settingsError = ref('')
function openSettings() {
  draft.value = { ...(props.autoRefresh ?? defaultSettings()) }
  delayDraft.value = { ...(props.orderDelay ?? defaultOrderDelay()) }
  settingsError.value = ''
  settingsOpen.value = true
  settings.value?.showModal()
}
async function saveSettings() {
  if (saving.value) return
  saving.value = true
  settingsError.value = ''
  try {
    await backend().SaveSeasonOrderDelay({ ...delayDraft.value })
    await backend().SaveAutoRefreshSettings({ ...draft.value })
    settings.value?.close()
    emit('settingsSaved')
  } catch (error) {
    settingsError.value = error instanceof Error ? error.message : String(error)
  } finally {
    saving.value = false
  }
}
defineExpose({ openSettings })
const clockFormat = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' })
const dateFormat = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
})
const checked = computed(() => !!props.sale && props.sale.status !== 'unsynced')
const liveClock = computed(() => clockFormat.format(new Date(props.sale?.now || Date.now())))
const saleDate = computed(() => {
  const value = props.sale?.sale_at
  if (!value || value.startsWith('0001-')) return '未配置'
  const parts = Object.fromEntries(dateFormat.formatToParts(new Date(value)).map(part => [part.type, part.value]))
  return [parts.year, parts.month, parts.day].join('/') + ' ' + [parts.hour, parts.minute, parts.second].join(':')
})
const orderMin = computed({ get: () => delayDraft.value.orderMinMS / 1000, set: (v: number) => { delayDraft.value.orderMinMS = Math.round(v * 1000) } })
const orderMax = computed({ get: () => delayDraft.value.orderMaxMS / 1000, set: (v: number) => { delayDraft.value.orderMaxMS = Math.round(v * 1000) } })
const statusText = computed(() => {
  const sale = props.sale
  if (!sale) return '正在同步'
  switch (sale.status) {
    case 'open': return '已到开售时间'
    case 'disabled': return '云端已停用'
    case 'unconfigured': return '等待云端配置'
    case 'unsynced': return '云端时间未同步'
  }
  const seconds = Math.max(0, Math.ceil((Date.parse(sale.sale_at) - Date.parse(sale.now)) / 1000))
  if (seconds >= 86400) return '距开售 ' + Math.floor(seconds / 86400) + '天 ' + Math.floor(seconds % 86400 / 3600) + '小时'
  const h = Math.floor(seconds / 3600), m = Math.floor(seconds % 3600 / 60)
  return '距开售 ' + [h ? h + '时' : '', m ? m + '分' : '', seconds % 60 + '秒'].filter(Boolean).join(' ')
})
</script>

<template>
  <section class="inventory-panel" aria-label="套票与任务工具栏">
    <div class="inventory-heading">
      <div class="inventory-title"><slot name="title" /></div>
      <span class="inventory-divider" aria-hidden="true"></span>
      <button type="button" class="inventory-match" aria-haspopup="dialog" :title="sale?.name || '套票未配置'" @click="dialog?.showModal()">
        <span class="inventory-match-name">{{ sale?.name || '套票未配置' }}</span>
        <span class="inventory-match-details">查看详情 <span aria-hidden="true">›</span></span>
      </button>
      <span class="inventory-enabled" :class="{ enabled: sale?.enabled }">{{ sale?.enabled ? '已启用' : '未启用' }}</span>
      <div class="inventory-clock">
        <time class="inventory-live-time" :datetime="sale?.now"><span>北京时间</span><b>{{ liveClock }}</b></time>
        <span :class="{ ready: checked }"><i aria-hidden="true"></i>{{ checked ? '已校准' : '未校准' }}</span>
        <button type="button" class="inventory-calibrate" :disabled="busy" @click="$emit('sync')">校准时间</button>
      </div>
    </div>
    <div class="inventory-meta">
      <span>开售 <b>{{ saleDate }}</b></span>
      <span class="inventory-sale" :class="{ stopped: sale?.status === 'disabled' }">{{ statusText }}</span>
      <span class="inventory-refresh-status" :class="{ enabled: autoRefresh?.enabled }"><i aria-hidden="true"></i>{{ autoRefresh?.enabled ? '定时刷新已开启 · 每 ' + autoRefresh.intervalMinutes + ' 分钟' : '定时刷新已关闭' }}</span>
    </div>
    <slot />
    <dialog ref="dialog" class="inventory-dialog" aria-labelledby="season-sale-dialog-title">
      <header class="inventory-dialog-head">
        <div><h2 id="season-sale-dialog-title">套票详情</h2><p>{{ sale?.name || '套票未配置' }}</p></div>
        <button class="inventory-close" type="button" aria-label="关闭弹窗" @click="dialog?.close()">×</button>
      </header>
      <div class="inventory-dialog-content">
        <dl class="inventory-details">
          <div><dt>开售时间</dt><dd>{{ saleDate }}（北京时间）</dd></div>
          <div><dt>开售状态</dt><dd>{{ statusText }}</dd></div>
        </dl>
      </div>
      <footer class="inventory-dialog-footer details-footer"><div><button type="button" @click="dialog?.close()">关闭</button></div></footer>
    </dialog>
    <dialog ref="settings" class="inventory-dialog client-settings-dialog" aria-labelledby="season-settings-title" @close="settingsOpen = false" @cancel.prevent="!saving && settings?.close()">
      <header class="inventory-dialog-head">
        <h2 id="season-settings-title">客户端设置</h2>
        <button class="inventory-close" type="button" aria-label="关闭弹窗" :disabled="saving" @click="settings?.close()">×</button>
      </header>
      <div class="inventory-dialog-content">
        <form id="season-settings-form" @submit.prevent="saveSettings">
          <fieldset class="inventory-settings" :disabled="saving">
            <h3 class="settings-section-title">首次下单偏移</h3>
            <div class="settings-row">
              <span id="season-order-range-label" class="settings-row-label">随机等待范围</span>
              <div class="settings-range" role="group" aria-labelledby="season-order-range-label">
                <input v-model.number="orderMin" aria-label="首次下单最早偏移（秒）" title="最早偏移" type="number" min="0" max="86400" step="0.001" required />
                <span class="settings-range-separator" aria-hidden="true">—</span>
                <input v-model.number="orderMax" aria-label="首次下单最晚偏移（秒）" title="最晚偏移" type="number" :min="orderMin" max="86400" step="0.001" required />
                <span class="settings-unit">秒</span>
              </div>
            </div>
            <p class="settings-help">开售后库存及套票信息照常立即查询；只有首次创建订单会按此范围随机等待。</p>
            <h3 class="settings-section-title">定时刷新</h3>
            <div class="settings-row">
              <span class="settings-row-label">自动刷新</span>
              <label class="settings-checkbox" for="auto-refresh-enabled"><input id="auto-refresh-enabled" v-model="draft.enabled" type="checkbox" /><span>所有已授权任务</span></label>
            </div>
            <div class="settings-row">
              <label for="auto-refresh-minutes" class="settings-row-label">刷新间隔</label>
              <div class="settings-range settings-range-single"><input id="auto-refresh-minutes" v-model.number="draft.intervalMinutes" type="number" min="1" max="1440" step="1" required /><span class="settings-unit">分钟</span></div>
            </div>
          </fieldset>
        </form>
        <OrderAlarm v-if="settingsOpen" settings />
        <FeishuPanel v-if="settingsOpen" />
        <p v-if="settingsError" role="alert">{{ settingsError }}</p>
      </div>
      <footer class="inventory-dialog-footer">
        <button type="button" :disabled="saving" @click="{ draft = defaultSettings(); delayDraft = defaultOrderDelay() }">恢复默认设置</button>
        <div>
          <button type="button" :disabled="saving" @click="settings?.close()">取消</button>
          <button type="submit" form="season-settings-form" class="inventory-primary" :disabled="saving">{{ saving ? '保存中…' : '保存设置' }}</button>
        </div>
      </footer>
    </dialog>
  </section>
</template>

<style scoped src="./season-sale-panel.css"></style>
