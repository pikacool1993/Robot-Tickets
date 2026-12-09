<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{ phone: string; wechat: string }>()
const dialog = ref<HTMLDialogElement>()
const feedback = ref('')

async function copy(field: 'phone' | 'wechat') {
  const value = props[field]
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    feedback.value = field === 'phone' ? '手机号已复制' : '微信号已复制'
  } catch {
    feedback.value = '未能复制，请点「查看」后手动复制。'
  }
}
</script>

<template>
  <div class="contact-actions">
    <div v-if="phone || wechat" class="contact-buttons">
      <button v-if="phone" type="button" aria-label="复制手机号" title="复制手机号" @click.stop="copy('phone')">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M13 13a14 14 0 0 1-5-5l2-2-3-4-3 1c-2 1 0 7 4 11 2 2 5 4 7 5" />
          <rect x="15" y="14" width="7" height="8" rx="1.5" /><path d="M19 14v-2a1 1 0 0 0-1-1h-5" />
        </svg>
      </button>
      <button v-if="wechat" type="button" aria-label="复制微信号" title="复制微信号" @click.stop="copy('wechat')">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M14 15a10 10 0 0 1-6 0l-4 2 1-4a6 6 0 0 1-2-4c0-3 3-6 8-6s8 3 8 6" />
          <path d="M8 9h.01M14 9h.01" stroke-width="2.6" />
          <rect x="15" y="14" width="7" height="8" rx="1.5" /><path d="M19 14v-2a1 1 0 0 0-1-1h-5" />
        </svg>
      </button>
      <button type="button" aria-haspopup="dialog" aria-label="查看联系方式" title="查看联系方式" @click.stop="dialog?.showModal()">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6-10-6-10-6Z" /><circle cx="12" cy="12" r="2.5" />
        </svg>
      </button>
    </div>
    <small v-else>未填写联系方式</small>
    <small v-if="feedback" class="contact-feedback" role="status">{{ feedback }}</small>
    <dialog v-if="phone || wechat" ref="dialog" class="contact-dialog" aria-label="联系方式" @click.stop>
      <div class="stack">
        <h2>联系方式</h2>
        <p v-if="phone">手机号：{{ phone }}</p>
        <p v-if="wechat">微信号：{{ wechat }}</p>
        <button type="button" autofocus @click="dialog?.close()">关闭</button>
      </div>
    </dialog>
  </div>
</template>
