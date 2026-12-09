<script setup lang="ts">
import { ref, watch } from 'vue'
import ContactActions from './ContactActions.vue'
import { amountDue, attendeeNames, formatTime, money, parseCents, ticketState, type Attendee, type Registration } from './registration'

const props = defineProps<{ entry: Registration; busy: boolean }>()
const emit = defineEmits<{
  back: []; edit: []; convert: []; remove: [];
  issue: [id: string, issued: boolean]; payment: [paid: number, refund: number];
}>()
const visibleDocuments = ref<string[]>([])
const paid = ref('')
const refund = ref('')
const paymentError = ref('')
watch([() => props.entry.paid_cents, () => props.entry.refund_cents], ([paidCents, refundCents]) => {
  paid.value = String(paidCents / 100)
  refund.value = String(refundCents / 100)
}, { immediate: true })

function changeTicket(person: Attendee, event: Event) {
  const select = event.target as HTMLSelectElement
  const issued = select.value === 'true'
  select.value = String(person.issued)
  emit('issue', person.id, issued)
}

function toggleDocument(id: string) {
  visibleDocuments.value = visibleDocuments.value.includes(id)
    ? visibleDocuments.value.filter(value => value !== id) : [...visibleDocuments.value, id]
}

function savePayment() {
  const paidValue = parseCents(paid.value)
  const refundValue = parseCents(refund.value)
  if (paidValue === null || refundValue === null || refundValue < 0 || paidValue < refundValue) {
    paymentError.value = '请检查金额。退款不能超过实收，金额最多保留两位小数。'
    return
  }
  paymentError.value = ''
  emit('payment', paidValue, refundValue)
}
</script>

<template>
  <button type="button" class="text-button back" :disabled="busy" @click="emit('back')">‹ 返回</button>
  <div class="between">
    <div><h1>{{ entry.kind === 'formal' ? attendeeNames(entry) : '意向登记' }}</h1></div>
    <span v-if="entry.kind === 'formal'" class="badge" :data-status="ticketState(entry)">{{ ticketState(entry) }}</span>
    <span v-else class="badge">{{ entry.converted_at ? '已转正式登记' : '待开售' }}</span>
  </div>
  <p class="muted">{{ entry.show_name }} · {{ entry.city }} · {{ formatTime(entry.show_time) }}</p>
  <ContactActions :phone="entry.phone" :wechat="entry.wechat" />
  <div v-if="entry.kind === 'formal'" class="panel sale-info">
    <span v-if="entry.sale_time">开票时间 <strong>{{ formatTime(entry.sale_time) }}</strong></span>
    <span v-if="entry.ticket_round">第 <strong>{{ entry.ticket_round }}</strong> 轮开票</span>
    <span v-if="!entry.sale_time && !entry.ticket_round" class="muted">开票时间和轮次尚未设置</span>
  </div>
  <template v-if="entry.kind === 'formal'">
    <form class="panel stack" @submit.prevent="savePayment">
      <div class="between"><h2>收款</h2><strong class="amount">应收 {{ money(amountDue(entry)) }}</strong></div>
      <div class="form-grid">
        <label>实收<input v-model="paid" inputmode="decimal" required :disabled="busy"></label>
        <label>退款<input v-model="refund" inputmode="decimal" required :disabled="busy"></label>
      </div>
      <p v-if="paymentError" class="error" role="alert">{{ paymentError }}</p>
      <div class="between"><small>净实收 {{ money(entry.paid_cents - entry.refund_cents) }}</small>
        <button type="submit" :disabled="busy">保存收款</button>
      </div>
    </form>
    <h2>观演人 · {{ entry.attendees.length }} 位</h2>
    <div class="attendee-list stack">
    <article v-for="person in entry.attendees" :key="person.id" class="panel stack">
      <div class="between">
        <strong>{{ person.name }}</strong>
        <label class="inline-label"><span class="sr-only">{{ person.name }}出票状态</span>
          <select :value="String(person.issued)" :disabled="busy" @change="changeTicket(person, $event)">
            <option value="false">待出票</option><option value="true">已出票</option>
          </select>
        </label>
      </div>
      <div class="between">
        <small>{{ person.documentType ?? '身份证' }}{{ person.documentType === '其他' && person.documentTypeName ? '（' + person.documentTypeName + '）' : '' }}
          {{ visibleDocuments.includes(person.id) ? person.documentNumber : '••••••••••••' + person.documentNumber.slice(-4) }}</small>
        <button type="button" class="text-button" :aria-pressed="visibleDocuments.includes(person.id)" @click="toggleDocument(person.id)">
          {{ visibleDocuments.includes(person.id) ? '隐藏' : '查看' }}
        </button>
      </div>
      <small v-if="person.ticketRequests.length">{{ person.ticketRequests.join(' · ') }}</small>
      <small class="amount">总费用 {{ money(person.feeCents) }} · 利润 {{ money(person.profitCents) }} · 成本 {{ money(person.feeCents - person.profitCents) }}</small>
    </article>
    </div>
  </template>
  <div v-if="entry.note" class="panel stack"><h2>备注</h2><p class="note">{{ entry.note }}</p></div>
  <div class="between form-footer">
    <button type="button" class="danger" :disabled="busy" @click="emit('remove')">删除</button>
    <div class="actions">
      <button type="button" :disabled="busy" @click="emit('edit')">编辑登记</button>
      <button v-if="entry.kind === 'intent' && !entry.converted_at" type="button" class="primary"
        :disabled="busy" @click="emit('convert')">转正式登记</button>
    </div>
  </div>
</template>
