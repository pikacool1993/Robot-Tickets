<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{
  label: string
  values: number[]
  modelValue: number
  format?: (value: number) => string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: number] }>()
const wheel = ref<HTMLElement>()
let settleTimer: ReturnType<typeof setTimeout> | undefined
const rowHeight = 40

function indexOf(value: number) {
  return Math.max(0, props.values.indexOf(value))
}

async function position(value: number) {
  await nextTick()
  if (wheel.value) wheel.value.scrollTop = indexOf(value) * rowHeight
}

function onScroll() {
  clearTimeout(settleTimer)
  settleTimer = setTimeout(() => {
    if (!wheel.value) return
    const index = Math.max(0, Math.min(props.values.length - 1, Math.round(wheel.value.scrollTop / rowHeight)))
    const value = props.values[index]
    if (value !== undefined && value !== props.modelValue) emit('update:modelValue', value)
  }, 90)
}

function onKeydown(event: KeyboardEvent) {
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const currentIndex = indexOf(props.modelValue)
  const nextIndex = event.key === 'Home' ? 0
    : event.key === 'End' ? props.values.length - 1
      : Math.max(0, Math.min(props.values.length - 1, currentIndex + (event.key === 'ArrowDown' ? 1 : -1)))
  wheel.value?.scrollTo({ top: nextIndex * rowHeight, behavior: 'smooth' })
}

watch(() => [props.modelValue, props.values] as const, () => void position(props.modelValue), { immediate: true })
onBeforeUnmount(() => clearTimeout(settleTimer))
</script>

<template>
  <div class="wheel-column">
    <span class="wheel-label">{{ label }}</span>
    <div ref="wheel" class="wheel-window" role="listbox" tabindex="0"
      :aria-label="label" :aria-activedescendant="label + '-' + modelValue"
      @scroll.passive="onScroll" @keydown="onKeydown">
      <div class="wheel-spacer" aria-hidden="true"></div>
      <div v-for="value in values" :id="label + '-' + value" :key="value"
        class="wheel-option" :class="{ selected: value === modelValue }"
        role="option" :aria-selected="value === modelValue">
        {{ format ? format(value) : value }}
      </div>
      <div class="wheel-spacer" aria-hidden="true"></div>
    </div>
  </div>
</template>

<style scoped>
.wheel-column { display: grid; grid-template-rows: 22px 200px; min-width: 0; text-align: center; }
.wheel-label { color: #718096; font-size: 11px; line-height: 22px; }
.wheel-window {
  position: relative; min-width: 0; height: 200px; overflow-y: auto;
  overscroll-behavior: contain; scrollbar-width: none; scroll-snap-type: y mandatory;
  scroll-padding-block: 80px;
  mask-image: linear-gradient(to bottom, transparent, #000 17%, #000 83%, transparent);
}
.wheel-window::-webkit-scrollbar { display: none; }
.wheel-option { height: 40px; scroll-snap-align: center; }
.wheel-spacer { height: 80px; scroll-snap-align: none; pointer-events: none; }
.wheel-option {
  display: grid; place-items: center; color: #8792a4; font-size: 16px;
  font-variant-numeric: tabular-nums; white-space: nowrap;
}
.wheel-option.selected { color: #172237; font-size: 19px; font-weight: 600; }
</style>
