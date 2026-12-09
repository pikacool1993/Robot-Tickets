<script setup lang="ts">
import { computed, ref } from 'vue'
import DateTimeField from './DateTimeField.vue'
import { DOCUMENT_TYPES, money, parseCents, type Attendee, type RegistrationDraft } from './registration'

const props = defineProps<{
  initial: RegistrationDraft
  title: string
  busy: boolean
  scenes: RegistrationDraft[]
}>()
const emit = defineEmits<{ save: [draft: RegistrationDraft]; back: [] }>()

function attendee(person?: Attendee) {
  return {
    id: person?.id ?? crypto.randomUUID(),
    name: person?.name ?? '',
    documentType: person?.documentType ?? '身份证',
    documentTypeName: person?.documentTypeName ?? '',
    documentNumber: person?.documentNumber ?? '',
    wishes: person?.ticketRequests.join('、') ?? '',
    fee: person ? String(person.feeCents / 100) : '',
    profit: person ? String(person.profitCents / 100) : '',
    issued: person?.issued ?? false,
  }
}

const entry = ref({
  show_name: props.initial.show_name, city: props.initial.city,
  show_time: props.initial.show_time?.slice(0, 16) ?? '',
  sale_time: props.initial.sale_time?.slice(0, 16) ?? '',
  ticket_round: props.initial.ticket_round === null ? '' : String(props.initial.ticket_round),
  phone: props.initial.phone, wechat: props.initial.wechat, note: props.initial.note,
})
const formal = props.initial.kind === 'formal'
const people = ref(props.initial.attendees.map(attendee))
if (formal && !people.value.length) people.value.push(attendee())
const error = ref('')
const total = computed(() => {
  const amounts = people.value.map(person => parseCents(person.fee))
  if (amounts.some(amount => amount === null)) return '—'
  return money(amounts.reduce<number>((sum, amount) => sum + (amount ?? 0), 0))
})

function cost(fee: string, profit: string) {
  const a = parseCents(fee)
  const b = parseCents(profit)
  return a === null || b === null ? '—' : money(a - b)
}

function fillScene(event: Event) {
  const target = event.target as HTMLSelectElement
  const scene = props.scenes[Number(target.value)]
  if (target.value && scene) {
    entry.value.show_name = scene.show_name
    entry.value.city = scene.city
    entry.value.show_time = scene.show_time?.slice(0, 16) ?? ''
  }
  target.value = ''
}

function submit() {
  error.value = ''
  const { show_name, city, phone, wechat, note, show_time, sale_time, ticket_round } = entry.value
  if (![show_name, city].every(value => value.trim())) {
    error.value = '请填写演出名称和城市。'
    return
  }
  if (!phone.trim() && !wechat.trim()) {
    error.value = '手机号和微信号至少填写一项。'
    return
  }
  if (formal && !show_time) {
    error.value = '请选择演出场次时间。'
    return
  }
  const round = ticket_round.trim() ? Number(ticket_round) : null
  if (round !== null && (!Number.isSafeInteger(round) || round < 1 || round > 999)) {
    error.value = '开票轮次请填写 1 到 999 之间的整数。'
    return
  }
  if (formal && sale_time && show_time && sale_time > show_time) {
    error.value = '开票时间不能晚于演出场次时间。'
    return
  }

  const attendees: Attendee[] = []
  for (const person of people.value) {
    const feeCents = parseCents(person.fee)
    const profitCents = parseCents(person.profit)
    const documentNumber = person.documentNumber.trim()
    const validNumber = person.documentType === '身份证'
      ? /^[0-9]{17}[0-9Xx]$/.test(documentNumber)
      : documentNumber.length > 0 && documentNumber.length <= 40
    if (!person.name.trim() || !validNumber || (person.documentType === '其他' && !person.documentTypeName.trim())) {
      error.value = '请填写证件上的姓名、证件类型和有效证件号码。选择其他证件时还需填写证件名称。'
      return
    }
    if (feeCents === null || feeCents < 0 || profitCents === null) {
      error.value = '请填写有效的单张总费用和利润，金额最多保留两位小数。'
      return
    }
    attendees.push({
      id: person.id, name: person.name.trim(), documentType: person.documentType,
      documentTypeName: person.documentType === '其他' ? person.documentTypeName.trim() : '',
      documentNumber: person.documentType === '身份证' ? documentNumber.toUpperCase() : documentNumber,
      ticketRequests: [...new Set(person.wishes.split(/[、，,\n]+/).map(value => value.trim()).filter(Boolean))],
      feeCents, profitCents, issued: person.issued,
    })
  }

  emit('save', {
    kind: props.initial.kind, show_name: show_name.trim(), city: city.trim(),
      show_time: show_time || null, sale_time: formal && sale_time ? sale_time : null,
      ticket_round: formal ? round : null, phone: phone.trim(), wechat: wechat.trim(),
    note: note.trim(), attendees, paid_cents: props.initial.paid_cents, refund_cents: props.initial.refund_cents,
  })
}
</script>

<template>
  <button type="button" class="text-button back" :disabled="busy" @click="emit('back')">‹ 返回</button>
  <h1>{{ title }}</h1>
  <form class="stack registration-form" @submit.prevent="submit">
    <fieldset class="panel form-grid event-fields" :disabled="busy">
      <legend>演出和客户联系方式</legend>
      <label v-if="formal && scenes.length" class="full">带入已登记场次
        <select @change="fillScene">
          <option value="">选择场次</option>
          <option v-for="(scene, index) in scenes" :key="index" :value="String(index)">
            {{ scene.show_name }} · {{ scene.city }} · {{ scene.show_time?.replace('T', ' ').slice(0, 16) }}
          </option>
        </select>
      </label>
      <label>演出名称<input v-model="entry.show_name" maxlength="120" required></label>
      <label>城市<input v-model="entry.city" maxlength="60" required></label>
      <DateTimeField v-model="entry.show_time" class="full" label="演出场次（北京时间）" :required="formal" />
      <DateTimeField v-if="formal" v-model="entry.sale_time" class="full" label="演出开票时间（北京时间）" />
      <label v-if="formal">第几轮开票
        <input v-model="entry.ticket_round" type="number" min="1" max="999" step="1"
          inputmode="numeric" placeholder="可选" aria-label="第几轮开票">
      </label>
      <label>手机号<input v-model.trim="entry.phone" type="tel" inputmode="tel" maxlength="40" autocomplete="off" placeholder="可选"></label>
      <label>微信号<input v-model.trim="entry.wechat" maxlength="120" autocomplete="off" placeholder="可选"></label>
      <small class="full">手机号和微信号至少填写一项。</small>
    </fieldset>
    <template v-if="formal">
      <div class="between"><h2>观演人 · {{ people.length }} 位</h2>
        <button type="button" :disabled="busy || people.length >= 100" @click="people.push(attendee())">＋ 添加观演人</button>
      </div>
      <fieldset v-for="(person, index) in people" :key="person.id" class="panel form-grid attendee-fields" :disabled="busy">
        <legend>观演人 {{ index + 1 }}</legend>
        <label class="identity-field">证件类型
          <select v-model="person.documentType">
            <option v-for="documentType in DOCUMENT_TYPES" :key="documentType" :value="documentType">{{ documentType }}</option>
          </select>
        </label>
        <label class="identity-field">{{ person.documentType === '身份证' ? '身份证姓名' : '证件姓名' }}
          <input v-model="person.name" autocomplete="off" maxlength="80" required>
        </label>
        <label v-if="person.documentType === '其他'" class="full identity-field">证件名称
          <input v-model="person.documentTypeName" autocomplete="off" maxlength="40" placeholder="例如：回乡证" required>
        </label>
        <label class="full identity-field">{{ person.documentType === '身份证' ? '身份证号码' : '证件号码' }}
          <input v-model.trim="person.documentNumber" autocomplete="off" autocapitalize="characters" spellcheck="false"
            :maxlength="person.documentType === '身份证' ? 18 : 40"
            :pattern="person.documentType === '身份证' ? '[0-9]{17}[0-9Xx]' : undefined"
            :placeholder="person.documentType === '身份证' ? '18 位，末位可为 X' : '输入证件号码'" required>
        </label>
        <label class="full">票面需求<input v-model="person.wishes" maxlength="500" placeholder="例如 680、980、内场"></label>
        <label>单张总费用<input v-model="person.fee" inputmode="decimal" placeholder="0.00" required></label>
        <label>单张利润<input v-model="person.profit" inputmode="decimal" placeholder="0.00" required></label>
        <div class="between full">
          <span class="muted">单张成本 <output class="amount">{{ cost(person.fee, person.profit) }}</output></span>
          <button v-if="people.length > 1" type="button" class="text-button" @click="people.splice(index, 1)">移除</button>
        </div>
      </fieldset>
    </template>
    <label class="panel">{{ formal ? '备注' : '跟进备注' }}
      <textarea v-model="entry.note" maxlength="2000" :disabled="busy" rows="2"></textarea>
    </label>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <div class="between form-footer save-dock">
      <strong v-if="formal">订单应收 <output class="amount">{{ total }}</output></strong><span v-else></span>
      <button type="submit" class="primary" :disabled="busy">{{ busy ? '保存中…' : '保存登记' }}</button>
    </div>
  </form>
</template>
