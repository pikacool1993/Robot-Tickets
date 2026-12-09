<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import WheelColumn from './WheelColumn.vue'

const props = withDefaults(defineProps<{ modelValue: string; label: string; required?: boolean }>(), {
  required: false,
})
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const date = ref('')
const parts = ref(['00', '00', '00'])
const isOpen = ref(false)
const pickerType = ref<'date' | 'time'>('date')
const sheet = ref<HTMLElement>()
const yearValues = Array.from({ length: 201 }, (_, index) => 1900 + index)
const monthValues = Array.from({ length: 12 }, (_, index) => index + 1)
const hourValues = Array.from({ length: 24 }, (_, index) => index)
const minuteValues = Array.from({ length: 60 }, (_, index) => index)
const selected = reactive({ year: 2026, month: 1, day: 1, hour: 0, minute: 0, second: 0 })
const dayValues = computed(() => Array.from(
  { length: new Date(selected.year, selected.month, 0).getDate() },
  (_, index) => index + 1,
))
const dateLabel = computed(() => {
  if (!date.value) return '选择年月日'
  const [year, month, day] = date.value.split('-').map(Number)
  const weekday = new Intl.DateTimeFormat('zh-CN', { weekday: 'short' }).format(new Date(year, month - 1, day, 12))
  return year + '年' + month + '月' + day + '日 ' + weekday
})
const timeLabel = computed(() => date.value ? parts.value.map(part => part.padStart(2, '0')).join(':') : '先选择日期')

function pad(value: number) {
  return String(value).padStart(2, '0')
}

function syncFromModel(incoming: string) {
  if (!incoming) {
    date.value = ''
    parts.value = ['00', '00', '00']
    return
  }
  const [day = '', time = '00:00:00'] = incoming.split('T')
  date.value = day
  parts.value = time.split(':').slice(0, 3).map((part, index) =>
    pad(Math.min(index === 0 ? 23 : 59, Math.max(0, Number(part) || 0))))
  while (parts.value.length < 3) parts.value.push('00')
}

watch(() => props.modelValue, incoming => {
  if (incoming !== currentValue()) syncFromModel(incoming)
}, { immediate: true })

function currentValue() {
  return date.value ? date.value + 'T' + parts.value.map(part => part.padStart(2, '0')).join(':') : ''
}

function update() {
  emit('update:modelValue', currentValue())
}

function seedPicker() {
  const [year = '', month = '', day = ''] = date.value.split('-')
  const base = date.value ? new Date(Number(year), Number(month) - 1, Number(day), 12) : new Date()
  selected.year = base.getFullYear()
  selected.month = base.getMonth() + 1
  selected.day = Math.min(base.getDate(), new Date(selected.year, selected.month, 0).getDate())
  selected.hour = Number(parts.value[0]) || 0
  selected.minute = Number(parts.value[1]) || 0
  selected.second = Number(parts.value[2]) || 0
}

async function openPicker(type: 'date' | 'time') {
  if (type === 'time' && !date.value) return
  seedPicker()
  pickerType.value = type
  isOpen.value = true
  await nextTick()
  sheet.value?.focus()
}

function cancelPicker() {
  isOpen.value = false
}

function confirmPicker() {
  if (pickerType.value === 'date') {
    selected.day = Math.min(selected.day, dayValues.value.length)
    date.value = String(selected.year).padStart(4, '0') + '-' + pad(selected.month) + '-' + pad(selected.day)
  } else {
    parts.value = [pad(selected.hour), pad(selected.minute), pad(selected.second)]
  }
  update()
  cancelPicker()
}

function clearValue() {
  date.value = ''
  parts.value = ['00', '00', '00']
  update()
  cancelPicker()
}

function keepDayInMonth() {
  selected.day = Math.min(selected.day, dayValues.value.length)
}

function dismiss(event: KeyboardEvent) {
  if (event.key === 'Escape') cancelPicker()
}

function trapFocus(event: KeyboardEvent) {
  if (event.key !== 'Tab') return
  const elements = sheet.value?.querySelectorAll<HTMLElement>('button:not(:disabled), [role="listbox"]')
  if (!elements?.length) return
  const first = elements[0]
  const last = elements[elements.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

watch(() => selected.year, keepDayInMonth)
watch(() => selected.month, keepDayInMonth)
</script>

<template>
  <div class="datetime-field" role="group" :aria-label="label">
    <span class="datetime-label">{{ label }} <span v-if="required" aria-hidden="true" class="required-mark">*</span></span>
    <div class="datetime-pickers">
      <button type="button" class="datetime-trigger" :class="{ 'has-value': date }"
        :aria-label="label + '日期：' + dateLabel" aria-haspopup="dialog"
        :aria-expanded="isOpen && pickerType === 'date'" @click="openPicker('date')">
        <span class="calendar-icon" aria-hidden="true"></span>
        <span class="trigger-value">{{ dateLabel }}</span>
        <span class="trigger-chevron" aria-hidden="true">⌄</span>
      </button>
      <button type="button" class="datetime-trigger time-trigger" :class="{ 'has-value': date }"
        :disabled="!date" :aria-label="label + '时间：' + timeLabel" aria-haspopup="dialog"
        :aria-expanded="isOpen && pickerType === 'time'" @click="openPicker('time')">
        <span class="clock-icon" aria-hidden="true"></span>
        <span class="trigger-value">{{ timeLabel }}</span>
        <span class="trigger-chevron" aria-hidden="true">⌄</span>
      </button>
    </div>

    <Teleport to="body">
      <div v-if="isOpen" class="picker-backdrop" @click.self="cancelPicker" @keydown.esc="dismiss">
        <section ref="sheet" class="picker-sheet" role="dialog" aria-modal="true"
          :aria-label="label + '选择器'" tabindex="-1" @keydown="trapFocus">
          <header class="picker-header">
            <button type="button" class="picker-cancel" @click="cancelPicker">取消</button>
            <strong>{{ label }} · {{ pickerType === 'date' ? '日期' : '时间' }}</strong>
            <button type="button" class="picker-done" @click="confirmPicker">完成</button>
          </header>
          <div class="picker-selection" aria-live="polite">
            <template v-if="pickerType === 'date'">{{ selected.year }}年{{ selected.month }}月{{ selected.day }}日</template>
            <template v-else>{{ pad(selected.hour) }}:{{ pad(selected.minute) }}:{{ pad(selected.second) }}</template>
          </div>
          <div class="wheel-row">
            <template v-if="pickerType === 'date'">
              <WheelColumn label="年" :values="yearValues" v-model="selected.year"
                :format="value => String(value) + '年'" />
              <WheelColumn label="月" :values="monthValues" v-model="selected.month"
                :format="value => String(value) + '月'" />
              <WheelColumn label="日" :values="dayValues" v-model="selected.day"
                :format="value => String(value) + '日'" />
            </template>
            <template v-else>
              <WheelColumn label="时" :values="hourValues" v-model="selected.hour" :format="pad" />
              <WheelColumn label="分" :values="minuteValues" v-model="selected.minute" :format="pad" />
              <WheelColumn label="秒" :values="minuteValues" v-model="selected.second" :format="pad" />
            </template>
          </div>
          <footer class="picker-footer">
            <span>北京时间 · UTC+8</span>
            <button v-if="!required && pickerType === 'date'" type="button" class="picker-clear" @click="clearValue">清除日期和时间</button>
          </footer>
        </section>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.datetime-field { display: grid; gap: 5px; min-width: 0; }
.datetime-label { color: #52627a; font-size: 12px; }
.required-mark { color: #a5222b; }
.datetime-pickers { display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr); gap: 8px; min-width: 0; }
.datetime-trigger {
  display: flex; align-items: center; gap: 9px; width: 100%; min-width: 0;
  min-height: 46px; padding: 8px 11px; border: 1px solid #e2e8f2;
  border-radius: 12px; background: #f8f9fc; color: #66748b; text-align: left;
  font: 500 14px/1.4 system-ui, "Microsoft YaHei", sans-serif;
}
.datetime-trigger.has-value { color: #21489e; border-color: #dce6ff; background: #f1f5ff; }
.datetime-trigger:disabled { color: #98a2b3; border-color: #e9edf3; background: #f7f8fa; opacity: 1; cursor: not-allowed; }
.datetime-trigger:focus-visible { outline: 2px solid #668cf2; outline-offset: 2px; }
.calendar-icon {
  position: relative; flex: 0 0 17px; width: 17px; height: 17px;
  border: 1.6px solid currentColor; border-radius: 5px; opacity: .85;
}
.calendar-icon::before { content: ""; position: absolute; inset: 4px 0 auto; border-top: 1.5px solid currentColor; }
.calendar-icon::after {
  content: ""; position: absolute; top: -3px; left: 4px; width: 6px; height: 3px;
  border-inline: 1.5px solid currentColor;
}
.clock-icon {
  position: relative; flex: 0 0 17px; width: 17px; height: 17px;
  border: 1.6px solid currentColor; border-radius: 50%; opacity: .85;
}
.clock-icon::before { content: ""; position: absolute; top: 3px; left: 7px; width: 1px; height: 5px; background: currentColor; }
.clock-icon::after { content: ""; position: absolute; top: 7px; left: 7px; width: 4px; height: 1px; background: currentColor; }
.trigger-value { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.trigger-chevron { font-size: 17px; font-weight: 400; opacity: .58; }
.picker-backdrop {
  position: fixed; z-index: 20; inset: 0; display: flex; align-items: flex-end; justify-content: center;
  padding: var(--safe-top) var(--safe-right) 0 var(--safe-left);
  background: #17223766; overscroll-behavior: contain;
}
.picker-sheet {
  width: min(100%, 560px); padding: 0 12px calc(10px + var(--safe-bottom));
  max-height: calc(100vh - var(--safe-top));
  max-height: calc(100dvh - var(--safe-top)); overflow-y: auto; overscroll-behavior: contain;
  border: 1px solid #e6eaf1; border-bottom: 0; border-radius: 20px 20px 0 0;
  background: #f8f9fc; color: #172237; box-shadow: 0 -12px 44px #17223724;
  outline: none; animation: rise .2s ease-out;
}
.picker-header {
  display: grid; grid-template-columns: 1fr auto 1fr; align-items: center;
  min-height: 54px; border-bottom: 1px solid #e7eaf0;
}
.picker-header strong { font-size: 14px; text-align: center; }
.picker-header button {
  min-height: 40px; padding: 0 8px; border: 0; background: transparent;
  font: 500 14px system-ui, sans-serif;
}
.picker-cancel { justify-self: start; color: #61708a; }
.picker-done { justify-self: end; color: #2463eb; font-weight: 650 !important; }
.picker-selection { padding: 12px 0 5px; color: #44536d; text-align: center; font-size: 14px; font-variant-numeric: tabular-nums; }
.wheel-row {
  position: relative; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1px; padding: 0 1px;
}
.wheel-row::after {
  content: ""; position: absolute; pointer-events: none; inset: 102px 0 auto; height: 40px;
  border-block: 1px solid #dce2eb; border-radius: 6px; background: #e9edf536; z-index: 0;
}
.wheel-row > * { position: relative; z-index: 1; }
.picker-footer {
  display: flex; justify-content: space-between; align-items: center; gap: 6px;
  min-height: 35px; color: #8590a2; font-size: 11px;
}
.picker-clear { min-height: 32px; border: 0; background: transparent; color: #2463eb; padding: 4px 8px; }
@keyframes rise { from { transform: translateY(18px); opacity: .75; } to { transform: translateY(0); opacity: 1; } }
@media (min-width: 700px) {
  .picker-backdrop {
    align-items: center;
    padding: calc(18px + var(--safe-top)) calc(18px + var(--safe-right)) calc(18px + var(--safe-bottom)) calc(18px + var(--safe-left));
  }
  .picker-sheet {
    border: 1px solid #e6eaf1; border-radius: 20px; padding-bottom: 12px;
    max-height: calc(100vh - 36px - var(--safe-top) - var(--safe-bottom));
    max-height: calc(100dvh - 36px - var(--safe-top) - var(--safe-bottom));
  }
  .wheel-row { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 360px) {
  .picker-sheet { padding-inline: 7px; }
  .wheel-row { gap: 0; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .datetime-trigger { font-size: 13px; }
}
@media (prefers-reduced-motion: reduce) {
  .picker-sheet { animation: none; }
}
</style>
