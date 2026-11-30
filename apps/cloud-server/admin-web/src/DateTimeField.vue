<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{ modelValue: string; label: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const date = ref('')
const parts = ref(['00', '00', '00'])
const fields = ref<HTMLInputElement[]>([])
const units = ['时', '分', '秒']
const limit = (index: number) => index === 0 ? 23 : 59
const normalized = (value: string, index: number) => String(Math.min(limit(index), Math.max(0, Number(value) || 0))).padStart(2, '0')
function value() { return date.value ? `${date.value}T${parts.value.map(normalized).join(':')}` : '' }
watch(() => props.modelValue, incoming => {
  if (incoming === value()) return
  const [day = '', time = '00:00:00'] = incoming.split('T')
  date.value = day
  parts.value = time.split(':').slice(0, 3)
  while (parts.value.length < 3) parts.value.push('00')
}, { immediate: true })
function update() { emit('update:modelValue', value()) }
function select(event: Event) { (event.target as HTMLInputElement).select() }
function input(index: number, event: Event) {
  const target = event.target as HTMLInputElement
  parts.value[index] = target.value.replace(/\D/g, '').slice(0, 2)
  target.value = parts.value[index]
  if (parts.value[index].length === 2) {
    parts.value[index] = normalized(parts.value[index], index)
    fields.value[index + 1]?.focus()
  }
  update()
}
function blur(index: number) { parts.value[index] = normalized(parts.value[index], index); update() }
function step(index: number, delta: number) {
  const modulus = limit(index) + 1
  parts.value[index] = String((Number(normalized(parts.value[index], index)) + delta + modulus) % modulus).padStart(2, '0')
  update()
}
function key(index: number, event: KeyboardEvent) {
  if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
    event.preventDefault()
    step(index, event.key === 'ArrowUp' ? 1 : -1)
    fields.value[index]?.select()
  }
}
</script>

<template>
  <div class="datetime-field" role="group" :aria-label="label">
    <span class="datetime-label">{{ label }}</span>
    <div class="datetime-controls">
      <input v-model="date" class="datetime-date" type="date" :aria-label="`${label}日期`" required @change="update" />
      <div class="datetime-clock">
        <template v-for="(unit, index) in units" :key="unit">
          <span v-if="index" class="datetime-colon" aria-hidden="true">:</span>
          <div class="datetime-part">
            <input :ref="el => { if (el) fields[index] = el as HTMLInputElement }" :value="parts[index]" type="text" inputmode="numeric" maxlength="2" pattern="[0-9]{1,2}" required :aria-label="`${label}${unit}`" @focus="select" @click="select" @input="input(index, $event)" @blur="blur(index)" @keydown="key(index, $event)" />
            <div class="datetime-steppers">
              <button type="button" :aria-label="`${label}${unit}加一`" @click="step(index, 1)">▲</button>
              <button type="button" :aria-label="`${label}${unit}减一`" @click="step(index, -1)">▼</button>
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.datetime-field{display:grid;gap:8px;margin:18px 0;min-width:0}
.datetime-label{color:#59677e;font-size:12px}
.datetime-controls{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
.datetime-controls .datetime-date{flex:1;min-width:150px;height:40px;min-height:40px}
.datetime-clock{display:flex;align-items:center;gap:6px;flex-shrink:0}
.datetime-part{display:flex;height:40px;border:1px solid #dce3ed;border-radius:6px;background:#fff;overflow:hidden}
.datetime-part:focus-within{border-color:#7ea5f7;box-shadow:0 0 0 3px #2563eb12}
.datetime-field .datetime-part input{width:38px;min-width:0;height:38px;min-height:0;border:0;border-radius:0;text-align:center;padding:0;color:#243247;background:transparent;font:500 15px/1.5 ui-monospace,Consolas,monospace;font-variant-numeric:tabular-nums}
.datetime-field .datetime-part input:focus{box-shadow:none}
.datetime-colon{color:#718096}
.datetime-steppers{display:grid;border-left:1px solid #e6ebf2}
.datetime-steppers button{width:22px;min-height:0;padding:0;border:0;border-radius:0;color:#718096;background:#f7f9fd;font-size:9px;line-height:1}
.datetime-steppers button+button{border-top:1px solid #e6ebf2}
.datetime-steppers button:hover:not(:disabled){color:#2563eb;background:#eaf1ff}
@media(max-width:480px){.datetime-controls .datetime-date{flex-basis:100%}.datetime-clock{justify-content:space-between;width:100%}.datetime-field .datetime-part input{width:45px;font-size:16px}}
@media(pointer:coarse){.datetime-part{height:48px}.datetime-field .datetime-part input{height:46px}.datetime-steppers button{width:30px}.datetime-controls .datetime-date{height:44px}}
</style>
