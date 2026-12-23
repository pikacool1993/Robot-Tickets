export const version = '0.4.4'
export type Row = {
  line: number
  event: string
  date: string
  face: string
  area: string
  seat: string
  price: string
  note?: string
  stock: string
  repair?: { dates: string[]; prices: string[]; manual: boolean }
  warning: string
}
export type RuleKind =
  | 'section'
  | 'heading'
  | 'inline-date'
  | 'multi-date'
  | 'range'
  | 'stock-suffix'
  | 'surcharge'
  | 'combined-area'
export type Rule = {
  prefix: string
  seat: string
  kind?: RuleKind
  description?: string
  example?: string
}
export const RULE_KIND_LABELS: Record<RuleKind, string> = {
  section: '固定区域标题',
  heading: '分组标题 + 后续条目继承',
  'inline-date': '行内日期 + 区域 + 座位 + 价格',
  'multi-date': '多日期价格一一映射',
  range: '区间价格两端同时调价',
  'stock-suffix': '价格后缀余票数量',
  surcharge: '附加费用不参与调价',
  'combined-area': '区域组合整体保留',
}
export function ruleKindLabel(kind?: RuleKind) {
  return RULE_KIND_LABELS[kind || 'heading']
}

const headingPattern = /^(\d{3,5})\s*([\u4e00-\u9fff]{2,20}舞台)$/
export function ruleKey(r: Rule) {
  return (r.kind || 'label') + ':' + r.prefix
}
export const RULE_KIND_EXAMPLES: Record<RuleKind, string> = {
  section: '贵宾席',
  heading:
    '1280 内场大舞台\n第1排3500 → 票面1280，区域内场大舞台，座位第1排，成本3500',
  'inline-date': '31号1/2区前15排6内3600 → 12.31 / 1/2区 / 前15排6内 / 3600',
  'multi-date': '380-1300/无/无 → 12.31=1300，1.1=无，1.2=无',
  range: '看台300-400 → +100后为看台400-500',
  'stock-suffix': '1排28内6500余1 → 成本6500，余票1，不给余票加价',
  surcharge: '前10排1300 选区+100 → 基础价1300，备注选区+100，附加费不参与调价',
  'combined-area': 'F1/4/5 2000 → 区域F1/4/5作为整体，成本2000',
}
export function ruleKindExample(kind?: RuleKind) {
  return RULE_KIND_EXAMPLES[kind || 'heading']
}
export function describeRule(r: Rule) {
  if (r.kind === 'section') return `${r.prefix} → 后续条目沿用此区域`
  return r.kind === 'heading'
    ? `[票面] ${r.prefix} → 后续条目继承票面和区域`
    : `${r.prefix}[金额] → ${r.seat}`
}

export const splitSamples = (text: string) => [
  ...new Set(
    text
      .replace(/\r\n?/g, '\n')
      .split(/^={5,}[ \t]*$/m)
      .map((s) => s.trim())
      .filter(Boolean),
  ),
]

// Dates are text: a supplier rarely specifies the year.
function datesOf(s: string) {
  s = s.replace(/日(?=\d{1,2}日)/g, '/')
  const match = s.match(
    /(?<!\d)(\d{1,2})[月.](\d{1,2}(?:\/(?:\d{1,2}\.)?\d{1,2})*)(?:日|号)?(?!\d)/,
  )
  if (!match) return s.match(/^\d{1,2}号/)?.slice(0, 1) ?? []
  let month = match[1]
  return match[2].split('/').map((part) => {
    const fields = part.split('.')
    if (fields.length === 2) month = fields[0]
    return month + '.' + fields.at(-1)
  })
}
const zoneHeader =
  /^(\d{3,5})\s*(内场|看台)\s*([A-Z\d]+(?:\/[A-Z\d]+)*区)\s*([大小]舞台)?$/i
function matchHeader(line: string, rules: Rule[]) {
  const value = line.match(/^(\d{3,5})\s*(.+)$/)
  if (value && rules.some((r) => r.kind === 'heading' && value[2] === r.prefix))
    return { face: value[1], area: value[2] }
  if (rules.some((r) => r.kind === 'section' && line === r.prefix))
    return { face: '', area: line }
}
export type Position = {
  line: number
  start: number
  end: number
  first: number
  count: number
}
export function parse(
  text: string,
  rules: Rule[] = [],
  positions?: Position[],
): Row[] {
  const rows: Row[] = []
  const zones = new Map<string, Map<string, string>>()
  const pending: { row: Row; key: string }[] = []
  let eventDates: string[] = []
  let random = false
  // Resolve short zone labels only after all headings in this event have been seen.
  function finishEvent() {
    for (const { row, key } of pending) {
      const matches = zones.get(key)
      if (!matches) continue
      if (matches.size !== 1) {
        row.warning = '该区域对应多个票面或舞台，请明确标注'
        continue
      }
      const [full, amount] = Array.from(matches.entries())[0]
      row.face = amount
      row.area = full.split('|')[0]
    }
    zones.clear()
    pending.length = 0
    eventDates = []
    random = false
  }
  let event = '',
    dates: string[] = [],
    face = '',
    area = '',
    standing = '',
    section = ''
  for (const [i, raw] of text.split(/\r?\n/).entries()) {
    let s = raw.trim()
    if (!s) continue
    let note = ''
    const surchargeRule = rules.find(
      (rule) => rule.kind === 'surcharge' && rule.prefix && s.includes(rule.prefix),
    )
    if (surchargeRule) {
      const start = s.indexOf(surchargeRule.prefix)
      const tail = s.slice(start)
      if (/(?:加|\+)\s*\d/.test(tail)) {
        note = tail
        s = s.slice(0, start).trim()
      }
    }
    function locate(start: number, length: number, count: number) {
      positions?.push({
        line: i + 1,
        start,
        end: start + length,
        first: rows.length,
        count,
      })
    }
    const add = (item: Partial<Row>) =>
      rows.push({
        line: i + 1,
        event,
        date: dates.join('/'),
        face,
        area,
        seat: '',
        price: '',
        stock: '',
        ...(note ? { note } : {}),
        warning: '',
        ...item,
      })
    if (/^=+$/.test(s)) {
      finishEvent()
      event = standing = face = area = section = ''
      dates = []
      continue
    }
    if (
      /^(?:主创|出席艺人|演员|嘉宾[:：]|主演|【|下单提供|参考价格|同程|无机酒|需从|可出席)/.test(
        s,
      )
    )
      continue
    if (/(?:加|\+)\s*\d/.test(s)) continue // unknown surcharge syntax stays in the source
    const header = matchHeader(s, rules)
    if (header) {
      face = header.face
      area = header.area
      section = standing = ''
      random = false
      continue
    }
    const sharedCount = section === '日期随机' ? 1 : Math.max(dates.length, 1)
    function shared(item: Partial<Row>) {
      if (dates.length < 2 || section === '日期随机') add(item)
      else dates.forEach((date) => add({ ...item, date }))
    }
    const learned = rules.find(
      (r) =>
        !r.kind &&
        s.startsWith(r.prefix) &&
        /^\d+$/.test(s.slice(r.prefix.length)),
    )
    if (learned) {
      locate(
        raw.indexOf(s) + learned.prefix.length,
        s.length - learned.prefix.length,
        sharedCount,
      )
      shared({
        area: [section, area].filter(Boolean).join(' '),
        seat: learned.seat,
        price: s.slice(learned.prefix.length),
      })
      continue
    }
    const inline = s.match(
      /^(\d{1,2})号\s*(?:(\d{3,5})[- ]+)?([A-Z\d]+(?:\/[A-Z\d]+)*区)(.*?)(\d+|无)$/i,
    )
    if (inline) {
      const [, day, explicit, key, seat, price] = inline
      const matches = eventDates.filter(
        (d) => Number(d.split('.').at(-1)?.replace('号', '')) === Number(day),
      )
      locate(raw.indexOf(s) + s.length - price.length, price.length, 1)
      add({
        date: matches.length === 1 ? matches[0] : day + '号',
        face: explicit || '',
        area: key,
        seat: seat.trim(),
        price,
        warning: matches.length === 1 ? '' : '行内日期无法唯一匹配',
      })
      if (!explicit) pending.push({ row: rows[rows.length - 1], key })
      continue
    }
    const date = datesOf(s)
    if (
      (!event && !/^(?:.+?\d{2,}(?:余\d+)?|.+?无)(?:\/张|元)?$/.test(s)) ||
      date.length ||
      /(?:见面会|发布会|录制|》)$/.test(s)
    ) {
      if (
        !event ||
        (!/^\d+月\d+日.{2,3}$/.test(s) &&
          /[\u4e00-\u9fa5A-Za-z]/.test(s.replace(/[月日号]/g, '')))
      ) {
        finishEvent()
        event = s
        dates = []
      }
      if (date.length) dates = date
      if (!eventDates.length) eventDates = dates
      random = false
      standing = face = area = section = ''
      continue
    }
    if (
      /^(?:.*首映礼?|.*路演.*|普通场|跨年场|日期随机|上半场|下半场)$/.test(s)
    ) {
      section = s
      standing = face = area = ''
      continue
    }
    if (/^(上|下)半场/.test(s)) section = s.slice(0, 3)
    const zone = s.match(zoneHeader)
    if (zone) {
      face = zone[1]
      area = zone[2] + zone[3] + (zone[4] || '')
      standing = section = ''
      random = false
      const options = zones.get(zone[3]) ?? new Map<string, string>()
      options.set(area + '|' + face, face)
      zones.set(zone[3], options)
      continue
    }
    const sectionTitle = s.match(/^(内场|看台)(随机)?$/)
    if (sectionTitle) {
      section = sectionTitle[1]
      random = !!sectionTitle[2]
      area = face = standing = ''
      continue
    }
    if (section === '内场' || section === '看台') {
      const block = s.match(
        /^([A-Z]\d*(?:\/[A-Z]?\d+|\/[A-Z]\d*)*)\s*((?:前|第)?\d+排(?:\d+内)?|随机)?\s*(\d+|无)$/i,
      )
      if (block && (block[2] || /\s/.test(s))) {
        const price = block[3]
        locate(
          raw.indexOf(s) + s.length - price.length,
          price.length,
          sharedCount,
        )
        shared({
          area: section + ' ' + block[1],
          seat: block[2] || (random ? '随机' : ''),
          price,
        })
        continue
      }
    }
    const heading = s.match(headingPattern)
    if (heading) {
      // Even an unknown stage heading ends the previous group.
      face = area = standing = section = ''
      random = false
      if (rules.some((r) => r.kind === 'heading' && r.prefix === heading[2])) {
        face = heading[1]
        area = heading[2]
        continue
      }
    }
    const group = s.match(
      /^(?:(\d{3,5})(?:站立)?\s+)?([A-Z\d/]+区|内场大\/小舞台)$/i,
    )
    if (group || /^\d{3,5}$/.test(s)) {
      standing = s.includes('站立') ? '站立' : ''
      face = group ? group[1] || '' : s
      area = group?.[2] || ''

      continue
    }
    const range = s.match(/^((?:看台|内场)\s*)(\d+)-(\d+)$/)
    if (range) {
      locate(
        raw.indexOf(s) + range[1].length,
        range[2].length + 1 + range[3].length,
        sharedCount,
      )
      shared({
        area: section,
        seat: range[1].trim(),
        price: range[2] + '-' + range[3],
        warning: +range[2] > +range[3] ? '区间倒置' : '',
      })
      continue
    }
    note = [note, s.match(/[（(]([^()（）]*)[）)]$/)?.[1] || '']
      .filter(Boolean)
      .join(' ')
    const clean = s.replace(/[（(][^()（）]*[）)]$/, '').trim()
    const parts = clean.split(/\s+(?=\d+(?:排|内))/)
    let inherited = ''
    let cursor = 0
    for (const part of parts) {
      const offset = raw.indexOf(part, cursor)
      cursor = offset + part.length
      const stock = part.match(/余\s*(\d+)$/)?.[1] || ''
      const body = part.replace(/余\s*\d+$/, '').trim()
      const m = body.match(/^(.*?)([无\d]+(?:\/[无\d]+)*)\s*(?:\/张|元)?$/)
      if (!m || !m[1]) {
        if (/\d|无/.test(body))
          add({ seat: part, warning: '格式异常，请对照原文' })
        continue
      }
      const values = m[2].split('/')
      const amountAt = raw.indexOf(m[2], offset + m[1].length)
      locate(
        amountAt,
        m[2].length,
        values.length === 1
          ? sharedCount
          : values.length === dates.length
            ? values.length
            : 1,
      )
      let desc = m[1].trim().replace(/💰/g, '').trim()
      const ticket = desc.match(/^(\d{3,5})(?!\d)/)
      if (ticket) {
        face = area = standing = ''
        desc = desc.slice(ticket[1].length)
      }
      desc = desc.replace(/^[-—]/, '').replace(/[-—]$/, '').trim()
      inherited = desc.match(/^\d+排/)?.[0] || inherited
      if (inherited && !desc.includes('排')) desc = inherited + desc
      if (section && desc.startsWith(section)) desc = desc.slice(section.length)
      desc = standing + desc
      const standalone =
        /^(?:包厢|嘉宾名额|媒体名额|内部名额|入场|正规名额)/.test(desc)
      const rowFace = ticket?.[1] || (standalone ? '' : face)
      const valid = (v: string) => /^(?:无|\d+)$/.test(v)
      if (!values.every(valid)) {
        const split = values.flatMap((v) =>
          /^[1-9]\d{2,}无$/.test(v) ? [v.slice(0, -1), '无'] : [v],
        )
        if (positions) positions[positions.length - 1].count = 1
        const base = {
          face: rowFace,
          seat: desc,
          stock,
          area: [section, area].filter(Boolean).join(' '),
        }
        if (split.length === dates.length && split.every(valid)) {
          add({
            ...base,
            warning: '疑似缺少分隔符，请核对拆分结果',
            repair: { dates, prices: split, manual: false },
          })
        } else if (values.length === dates.length) {
          add({
            ...base,
            warning: `${values.filter((v) => !valid(v)).join('、')} 含义不明，请人工填写`,
            repair: {
              dates,
              prices: values.map((v) => (valid(v) ? v : '')),
              manual: true,
            },
          })
        } else add({ ...base, warning: '格式异常，请对照原文' })
        continue
      }
      if (values.length > 1 && values.length !== dates.length) {
        add({
          face: rowFace,
          seat: desc,
          price: values.join('/'),
          warning: '价格数与日期不符',
        })
        continue
      }
      const warning =
        !ticket &&
        !/排|内|随机|名额|入场|审核|免审|接开机|等|VIP|前[一二三四五六七八九十]|看台|区|包厢|主席台|主厅|席|正规|第一/.test(
          desc,
        )
          ? '请确认是否为报价'
          : ''
      if (values.length === 1) {
        shared({
          face: rowFace,
          seat: desc,
          area: [section, area].filter(Boolean).join(' '),
          price: values[0],
          stock,
          warning,
        })
        continue
      }
      values.forEach((price, j) =>
        add({
          date: dates[j],
          area: [section, area].filter(Boolean).join(' '),
          face: rowFace,
          seat: desc,
          price,
          stock,
          warning,
        }),
      )
    }
  }
  finishEvent()
  return rows
}

// Only propose literal templates supported by confirmed rows.
export function suggest(text: string, expected: Row[], rules: Rule[]) {
  const original = parse(text, rules)
  const lines = text.split(/\r?\n/)
  const candidates: Rule[] = []
  for (const [i, line] of lines.entries()) {
    const h = line.trim().match(headingPattern)
    if (
      !h ||
      expected.some((r) => r.line === i + 1) ||
      [...rules, ...candidates].some(
        (r) => r.kind === 'heading' && r.prefix === h[2],
      )
    )
      continue
    const next = expected.find((r) => r.line > i + 1)
    if (!next || next.face !== h[1] || next.area !== h[2] || next.warning)
      continue
    const rule: Rule = { kind: 'heading', prefix: h[2], seat: '' }
    const result = parse(text, [rule, ...rules])
    if (
      !result.some((r) => r.line === i + 1) &&
      equal(
        result.filter((r) => r.line === next.line),
        expected.filter((r) => r.line === next.line),
      )
    )
      candidates.push(rule)
  }
  for (const row of expected) {
    const match = lines[row.line - 1]?.trim().match(/^([^\d+]+?)(\d+)$/)
    if (
      !match ||
      match[2] !== row.price ||
      !row.seat ||
      row.warning ||
      /加|余/.test(match[1])
    )
      continue
    const prefix = match[1]
    if (
      original.some(
        (r) => r.line === row.line && r.seat === row.seat && !r.warning,
      )
    )
      continue
    const rule = { prefix, seat: row.seat }
    const result = parse(text, [rule, ...rules]).filter(
      (r) => r.line === row.line,
    )
    if (
      equal(result, [row]) &&
      !candidates.some((c) => !c.kind && c.prefix === prefix)
    )
      candidates.push(rule)
  }
  return candidates
}
export function resolveRepair(row: Row): Row[] {
  const { repair, ...base } = row
  if (
    !repair ||
    !repair.prices.every((v) => /^(无|\d+(?:\.\d{1,2})?)$/.test(v))
  )
    return []
  return repair.dates.map((date, i) => ({
    ...base,
    date,
    price: repair.prices[i],
    warning: '',
  }))
}
export const equal = (a: Row[], b: Row[]) =>
  a.length === b.length &&
  a.every((row, i) =>
    (
      [...new Set([...Object.keys(row), ...Object.keys(b[i])])] as (keyof Row)[]
    ).every((k) =>
      k === 'repair'
        ? JSON.stringify(row[k]) === JSON.stringify(b[i][k])
        : (row[k] ?? '') === (b[i][k] ?? ''),
    ),
  )
export type Sample = {
  text: string
  expected?: Row[]
  before?: Row[]
  saved?: string
}
export function evaluate(samples: Sample[], rules: Rule[]) {
  const checked = samples.filter((s) => s.expected)
  const failed = checked.filter(
    (s) => !equal(parse(s.text, rules), s.expected!),
  )
  return { total: checked.length, failed: failed.map((s) => s.text) }
}

export const labels = {
  event: '活动',
  date: '日期',
  face: '票面',
  area: '分组 / 区域',
  seat: '座位',
  price: '成本',
  stock: '余票',
  note: '备注',
  warning: '提示',
}
export function differences(actual: Row[], expected: Row[]) {
  const changes: {
    line: number
    field: string
    actual: string
    expected: string
  }[] = []
  for (const line of new Set([...actual, ...expected].map((r) => r.line))) {
    const a = actual.filter((r) => r.line === line),
      b = expected.filter((r) => r.line === line)
    const describe = (r?: Row) =>
      r ? [r.date, r.face, r.seat, r.price].filter(Boolean).join(' · ') : '缺失'
    for (let i = 0; i < Math.max(a.length, b.length); i++) {
      if (!a[i] || !b[i]) {
        changes.push({
          line,
          field: '条目',
          actual: describe(a[i]),
          expected: describe(b[i]),
        })
        continue
      }
      for (const k of Object.keys(labels) as (keyof typeof labels)[]) {
        const left = a[i][k] || '',
          right = b[i][k] || ''
        if (left !== right)
          changes.push({
            line,
            field: labels[k],
            actual: left,
            expected: right,
          })
      }
    }
  }
  return changes
}

export function inspect(text: string, rules: Rule[] = [], expected?: Row[]) {
  const positions: Position[] = []
  const rows = parse(text, rules, positions),
    answers = expected || rows
  const lines = text.split(/\r?\n/)
  const issues: { line: number; reason: string }[] = []
  const inferredFaces = new Set<number>()
  const replacements: { pos: Position; value: string }[] = []
  const flag = (line: number, reason: string) => issues.push({ line, reason })
  if (!rows.length) flag(1, '未定位到报价')
  for (const [i, str] of lines.entries()) {
    const n = i + 1,
      raw = str.trim(),
      spans = positions.filter((p) => p.line === n),
      actual = rows.filter((r) => r.line === n),
      target = answers.filter((r) => r.line === n)
    if (!actual.length && /^(?:上|下)半场/.test(raw) && /\d{3,}/.test(raw))
      flag(n, '半场价格未提取')
    const previous = lines[i - 1]?.trim().match(/^(\d{3,5})-\d+$/)?.[1]
    if (
      previous &&
      actual.some((r) => !r.face && !r.area && /^正对/.test(r.seat))
    ) {
      if (!expected) flag(n, `请确认是否沿用上一档票面 ${previous}`)
      else if (target.every((r) => !r.face || r.face === previous))
        inferredFaces.add(n)
    }
    const protectedLine = /(?:加|\+)\s*\d/.test(raw)
    if (!spans.length) {
      if (actual.length || target.length) flag(n, '无法定位原文价格')
      else if (
        /\d{3,}/.test(raw.replace(/(?:加|\+)\s*\d+(?:\/\d+)*/g, '')) &&
        !zoneHeader.test(raw) &&
        !matchHeader(raw, rules) &&
        !/^(?:\d{3,5}(?:站立)?\s*)?(?:[A-Z\d/]+区|内场大\/小舞台)?$/.test(raw)
      )
        flag(n, '疑似遗漏报价')
      continue
    }
    if (
      protectedLine &&
      !actual.some((row) => /(?:加|\+)\s*\d/.test(row.note || ''))
    )
      flag(n, '附加费被识别为基础报价')
    if (target.some((r) => r.warning || r.repair)) {
      flag(n, target.find((r) => r.warning)?.warning || '需要确认')
      continue
    }
    const expanded = actual.flatMap((r) =>
      r.repair ? r.repair.dates.map((date) => ({ ...r, date })) : r,
    )
    if (
      target.length !== expanded.length ||
      target.some((r, j) => r.date !== expanded[j].date)
    ) {
      flag(n, '条目数或日期与原文不符')
      continue
    }
    if (target.some((r, j) => r.stock !== expanded[j].stock))
      flag(n, '余票与原文不符')
    if (target.some((r, j) => (r.note || '') !== (expanded[j].note || '')))
      flag(n, '备注与原文不符')
    if (
      target.some(
        (r, j) =>
          (!inferredFaces.has(n) && r.face !== expanded[j].face) ||
          r.event !== expanded[j].event ||
          r.area !== expanded[j].area ||
          r.seat !== expanded[j].seat,
      )
    )
      flag(n, '票面、分组或座位与解析值不同')
    let offset = 0
    for (const pos of spans) {
      const first = rows[pos.first],
        amounts = target
          .slice(offset, offset + (first.repair?.dates.length || pos.count))
          .map((r) => r.price)
      offset += amounts.length
      const token = str.slice(pos.start, pos.end)
      if (
        !first.repair &&
        amounts.some((v, k) => v !== rows[pos.first + k].price)
      )
        flag(n, '成本与原文不符')
      if (
        amounts.some(
          (v) => !/^(无|\d+(?:\.\d{1,2})?(?:-\d+(?:\.\d{1,2})?)?)$/.test(v),
        )
      )
        flag(n, '金额格式异常')
      if (!token.includes('/') && new Set(amounts).size === 1) amounts.splice(1)
      const value = amounts
        .map((v) =>
          v.replace(/\d+(?:\.\d+)?/g, (m) =>
            String((Math.round(Number(m) * 100) + 10000) / 100),
          ),
        )
        .join('/')
      replacements.push({ pos, value })
    }
  }
  const render = (delta: 0 | 100) => {
    const out = text.split(/(\r?\n)/)
    for (const { pos: p, value } of [...replacements].reverse()) {
      const i = (p.line - 1) * 2
      out[i] =
        out[i].slice(0, p.start) +
        (delta ? value : lines[p.line - 1].slice(p.start, p.end)) +
        out[i].slice(p.end)
    }
    return out.join('')
  }
  const zero = render(0),
    preview = render(100)
  if (zero !== text) flag(1, '零加价无法还原原文')
  if (!issues.length) {
    const roundtrip = parse(preview, rules)
    const intended = answers.map((r) => ({
      ...r,
      price: r.price.replace(/\d+(?:\.\d+)?/g, (m) =>
        String(Number((Number(m) + 100).toFixed(2))),
      ),
    }))
    for (const diff of differences(roundtrip, intended))
      if (diff.field !== '票面' || !inferredFaces.has(diff.line))
        flag(diff.line, '反向验证失败 · ' + diff.field)
  }
  return {
    rows,
    positions,
    issues,
    zero,
    preview: issues.length ? '' : preview,
  }
}

export function fragments(
  str: string,
  line: number,
  positions: Position[],
  rows: Row[],
) {
  const parts: { text: string; kind: string }[] = []
  const spans = positions.filter((p) => p.line === line)
  const meta = (text: string) => {
    for (const m of text.matchAll(
      /(?:[A-Z0-9]+(?:[\/-][A-Z0-9]+)*区|内场大\/小舞台)|(?:前|第)?[一二三四五六七八九十\d]+(?:排|内)|\d{3,5}|[\s\S]/gu,
    )) {
      const v = m[0]
      const kind =
        v.endsWith('区') || v.includes('舞台')
          ? 'area'
          : /排|内$/.test(v)
            ? 'seat'
            : /^\d{3,5}$/.test(v) &&
                rows.some((r) => r.face === v) &&
                text.startsWith(v)
              ? 'face'
              : 'plain'
      parts.push({ text: v, kind })
    }
  }
  let last = 0
  for (const p of spans) {
    meta(str.slice(last, p.start))
    parts.push({
      text: str.slice(p.start, p.end),
      kind: rows[p.first].warning ? 'bad' : 'cost',
    })
    last = p.end
  }
  meta(str.slice(last))
  return parts
}

export type Pack = {
  format: 'quotation-rules/1'
  engine: string
  release: string
  rules: Rule[]
}
export function rulePack(release: string, rules: Rule[]): Pack {
  return readPack(
    JSON.stringify({
      format: 'quotation-rules/1',
      engine: version,
      release,
      rules,
    }),
  )
}
export function readPack(json: string): Pack {
  const invalid = () => {
    throw Error('规则包格式、版本或模板无效，请从规则中心重新导出。')
  }
  if (json.length > 500000) return invalid()
  let pack: Pack
  try {
    pack = JSON.parse(json)
  } catch {
    return invalid()
  }
  if (
    pack?.format !== 'quotation-rules/1' ||
    (pack.engine !== version &&
      pack.engine !== '0.4.3' &&
      pack.engine !== '0.4.2' &&
      pack.engine !== '0.4.1' &&
      pack.engine !== '0.4.0') ||
    typeof pack.release !== 'string' ||
    !/^\d{1,20}$/.test(pack.release) ||
    !Array.isArray(pack.rules) ||
    pack.rules.length > 1000
  )
    return invalid()
  const seen = new Set<string>()
  const rules = pack.rules.map((r) => {
    if (
      typeof r?.prefix !== 'string' ||
      typeof r.seat !== 'string' ||
      (r.kind === undefined
        ? !r.seat.trim()
        : r.kind === 'heading'
          ? r.seat !== ''
          : !(r.kind in RULE_KIND_LABELS) || r.seat !== '') ||
      (r.description !== undefined &&
        (typeof r.description !== 'string' || r.description.length > 2000)) ||
      (r.example !== undefined &&
        (typeof r.example !== 'string' || r.example.length > 4000)) ||
      !r.prefix.trim() ||
      r.prefix.length > 80 ||
      r.seat.length > 100 ||
      (r.kind === 'section'
        ? !/^[^\r\n+加余]+[^\d\r\n+加余]$/.test(r.prefix)
        : /[\d+加余\r\n]/.test(r.prefix)) ||
      /[\r\n]/.test(r.seat) ||
      seen.has(ruleKey(r))
    )
      return invalid()
    seen.add(ruleKey(r))
    if (r.kind)
      return {
        kind: r.kind,
        prefix: r.prefix,
        seat: '',
        ...(r.description ? { description: r.description } : {}),
        ...(r.example ? { example: r.example } : {}),
      }
    return { prefix: r.prefix, seat: r.seat }
  })
  return { format: pack.format, engine: version, release: pack.release, rules }
}

// Monetary amounts stay in integer cents, including both ends of a range.
export function cents(text: string) {
  if (!/^\d{1,9}(?:\.\d{1,2})?$/.test(text)) return NaN
  return Math.round(Number(text) * 100)
}
export function adjust(cost: number[], current: number[], delta: number) {
  if (delta >= 0) return current.map((v) => v + delta)
  const room = Math.max(0, Math.min(...cost.map((v, i) => current[i] - v)))
  return current.map((v) => v - Math.min(room, -delta))
}
export function customerText(
  text: string,
  positions: Position[],
  prices: string[],
  excludedLines: number[] = [],
) {
  const lines = text.split(/(\r?\n)/)
  const excluded = new Set(excludedLines)
  for (const n of excluded) lines[(n - 1) * 2] = ''
  const covered = new Set<number>()
  for (const p of [...positions].reverse()) {
    if (excluded.has(p.line)) continue
    const i = (p.line - 1) * 2,
      raw = lines[i].slice(p.start, p.end)
    const items = prices.slice(p.first, p.first + p.count)
    if (
      items.length !== p.count ||
      items.some(
        (v) => !/^(?:无|\d+(?:\.\d{1,2})?(?:-\d+(?:\.\d{1,2})?)?)$/.test(v),
      )
    )
      throw Error('请先核对价格')
    items.forEach((_, k) => covered.add(p.first + k))
    const value =
      !raw.includes('/') && new Set(items).size === 1
        ? items[0]
        : items.join('/')
    lines[i] = lines[i].slice(0, p.start) + value + lines[i].slice(p.end)
  }
  const expectedCount = positions
    .filter((p) => !excluded.has(p.line))
    .reduce((n, p) => n + p.count, 0)
  if (covered.size !== expectedCount || covered.size !== prices.length)
    throw Error('报价条目与原文不匹配')
  return lines.join('')
}
