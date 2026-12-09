export interface Attendee {
  id: string
  name: string
  documentType: DocumentType
  documentTypeName: string
  documentNumber: string
  ticketRequests: string[]
  feeCents: number
  profitCents: number
  issued: boolean
}

export const DOCUMENT_TYPES = ['身份证', '护照', '港澳居民来往内地通行证', '台湾居民来往大陆通行证', '其他'] as const
export type DocumentType = typeof DOCUMENT_TYPES[number]

export interface RegistrationDraft {
  kind: 'formal' | 'intent'
  show_name: string
  city: string
  show_time: string | null
  sale_time: string | null
  ticket_round: number | null
  phone: string
  wechat: string
  note: string
  attendees: Attendee[]
  paid_cents: number
  refund_cents: number
}

export interface Registration extends RegistrationDraft {
  id: string
  version: number
  converted_at: string | null
}

export const TICKET_STATES = ['待出票', '部分出票', '已出票'] as const
export type TicketState = typeof TICKET_STATES[number]

export const sameScene = (entry: RegistrationDraft, scene: RegistrationDraft) =>
  entry.show_name === scene.show_name && entry.city === scene.city && entry.show_time === scene.show_time

export const amountDue = (entry: RegistrationDraft) =>
  entry.attendees.reduce((sum, attendee) => sum + attendee.feeCents, 0)

export const orderCost = (entry: RegistrationDraft) =>
  entry.attendees.reduce((sum, attendee) => sum + attendee.feeCents - attendee.profitCents, 0)

export const orderProfit = (entry: RegistrationDraft) => entry.paid_cents - orderCost(entry)

export function ticketState(entry: RegistrationDraft): TicketState {
  const issued = entry.attendees.filter(attendee => attendee.issued).length
  if (!issued) return '待出票'
  return issued === entry.attendees.length ? '已出票' : '部分出票'
}

export function parseCents(value: string): number | null {
  if (!/^-?\d+(?:\.\d{1,2})?$/.test(value)) return null
  const cents = Math.round(Number(value) * 100)
  return Number.isSafeInteger(cents) && Math.abs(cents) <= 99_999_999_999 ? cents : null
}

const currency = new Intl.NumberFormat('zh-CN', {
  style: 'currency', currency: 'CNY', minimumFractionDigits: 0, maximumFractionDigits: 2,
})

export const money = (cents: number) => currency.format(cents / 100)

const weekdayFormat = new Intl.DateTimeFormat('zh-CN', { weekday: 'short', timeZone: 'UTC' })

export function formatTime(value: string | null, mode?: 'weekday' | 'compact'): string {
  if (!value) return '场次待定'
  const [date, time = ''] = value.split('T')
  const [year, month, day] = date.split('-')
  const clock = time.slice(0, 5)
  const calendarDay = mode ? new Date(date + 'T00:00:00Z') : null
  const weekday = calendarDay && Number.isFinite(calendarDay.getTime())
    ? weekdayFormat.format(calendarDay) + ' '
    : ''
  return mode === 'compact'
    ? weekday + clock
    : year + '年' + Number(month) + '月' + Number(day) + '日 ' + weekday + clock
}

export function matches(entry: RegistrationDraft, query: string): boolean {
  return [entry.show_name, entry.city, entry.phone, entry.wechat, ...entry.attendees.map(person => person.name)]
    .some(value => value.toLowerCase().includes(query.trim().toLowerCase()))
}

export function emptyDraft(kind: RegistrationDraft['kind']): RegistrationDraft {
  return { kind, show_name: '', city: '', show_time: null, sale_time: null, ticket_round: null,
    phone: '', wechat: '', note: '', attendees: [], paid_cents: 0, refund_cents: 0 }
}

export function contactLabel(entry: Pick<RegistrationDraft, 'phone' | 'wechat'>): string {
  return entry.phone || entry.wechat || '未填写联系方式'
}

export function attendeeNames(entry: Pick<RegistrationDraft, 'attendees'>): string {
  return entry.attendees.map(person => person.name).join('、') || '登记详情'
}
