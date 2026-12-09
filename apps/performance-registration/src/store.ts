import { createClient } from '@supabase/supabase-js'
import type { Registration, RegistrationDraft } from './registration'

const url = import.meta.env.VITE_SUPABASE_URL
const key = import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY
export const isDemo = import.meta.env.DEV && new URLSearchParams(location.search).get('demo') === '1'
export const supabase = !isDemo && url && key ? createClient(url, key) : null
export const conflictMessage = '这条记录已在其他设备更新，请重新加载后再操作。'

interface Records {
  list(): Promise<Registration[]>
  save(draft: RegistrationDraft, original?: Registration, source?: Registration): Promise<Registration>
  remove(entry: Registration): Promise<void>
}

function remote(): Records {
  const client = supabase!
  const table = 'performance_registrations'

  return {
    async list() {
      const rows: Registration[] = []
      let lastId: string | undefined
      while (true) {
        const page = client.from(table).select('*').order('id').limit(200)
        const { data, error } = await (lastId ? page.gt('id', lastId) : page)
        if (error) throw new Error('读取登记失败，请重试。')
        if (!data.length) return rows
        rows.push(...data)
        lastId = data.at(-1)?.id
      }
    },
    async save(draft, original, source) {
      if (source) {
        const { data: id, error } = await client.rpc('convert_performance_intent', {
          intent_id: source.id, expected_version: source.version, draft,
        })
        if (error) throw new Error(error.code === 'P0002' ? conflictMessage : '转正式登记失败，请检查输入后重试。')
        // The conversion already committed. The caller refreshes separately.
        return { ...draft, id, version: 1, converted_at: null }
      }

      // Kind and ownership are set at creation. Updates only write editable fields.
      const { kind, ...changes } = draft
      const operation = original
        ? client.from(table).update(changes).eq('id', original.id).eq('version', original.version)
        : client.from(table).insert({
          ...changes,
          kind,
          // Retain compatibility with legacy, hidden NOT NULL columns.
          customer: draft.phone || draft.wechat,
          contact: draft.phone || draft.wechat,
        })
      const { data, error } = await operation.select().maybeSingle()
      if (error) throw new Error('保存登记失败，请检查输入后重试。')
      if (!data) throw new Error(conflictMessage)
      return data
    },
    async remove(entry) {
      const { data, error } = await client.from(table).delete()
        .eq('id', entry.id).eq('version', entry.version).select('id').maybeSingle()
      if (error) throw new Error('删除失败，请重试。')
      if (!data) throw new Error(conflictMessage)
    },
  }
}

function demo(): Records {
  const initial = {
    city: '成都', show_name: '城市回声巡演', show_time: '2026-12-19T19:30:00',
    sale_time: '2026-12-01T14:00:00', ticket_round: 2,
    phone: '13800002608', wechat: 'he_xiaoning', note: '', refund_cents: 0, version: 1, converted_at: null,
  }
  const person = (name: string, fee: number, profit: number, issued: boolean, ...requests: string[]) => ({
    id: crypto.randomUUID(), name, documentType: '身份证' as const, documentTypeName: '', documentNumber: '00000000000000000X',
    feeCents: fee * 100, profitCents: profit * 100, ticketRequests: requests, issued,
  })
  let rows: Registration[] = [
    { ...initial, id: crypto.randomUUID(), kind: 'formal', paid_cents: 80_000,
      attendees: [person('何小宁', 800, 120, false, '看台 680', '980'), person('陈小雨', 1100, 150, false, '内场')] },
    { ...initial, id: crypto.randomUUID(), kind: 'formal', phone: '', wechat: 'zhou_wx', paid_cents: 68_000,
      attendees: [person('周闻', 680, 80, true, '看台')] },
    { ...initial, id: crypto.randomUUID(), kind: 'formal', phone: '13600004201', paid_cents: 135_000,
      show_name: '冬日放映厅音乐会', city: '重庆', show_time: '2026-12-26T20:00:00',
      sale_time: null, ticket_round: null,
      attendees: [person('许悦', 680, 100, true, '内场'), person('林晓', 670, 100, false, '内场')] },
    { ...initial, id: crypto.randomUUID(), kind: 'intent', phone: '', wechat: 'li_music', paid_cents: 0,
      show_name: '南岸音乐节', show_time: null, sale_time: null, ticket_round: null,
      note: '公布开售时间后联系', attendees: [] },
  ]
  const checkVersion = (entry: Registration) => {
    if (!rows.some(row => row.id === entry.id && row.version === entry.version)) throw new Error(conflictMessage)
  }

  return {
    async list() { return structuredClone(rows) },
    async save(draft, original, source) {
      if (original) checkVersion(original)
      if (source) checkVersion(source)
      const record = { ...draft, id: original?.id ?? crypto.randomUUID(), version: (original?.version ?? 0) + 1,
        converted_at: original?.converted_at ?? null }
      if (source) rows = rows.map(row => row.id === source.id
        ? { ...row, version: row.version + 1, converted_at: new Date().toISOString() } : row)
      rows = [record, ...rows.filter(row => row.id !== record.id)]
      // Vue drafts may contain reactive objects. Persist only their serialized values.
      rows = JSON.parse(JSON.stringify(rows))
      return structuredClone(rows[0])
    },
    async remove(entry) {
      checkVersion(entry)
      rows = rows.filter(row => row.id !== entry.id)
    },
  }
}

export const records: Records | null = isDemo ? demo() : supabase ? remote() : null
