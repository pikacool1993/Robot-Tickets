export type AiRow = {
  line: number; event: string; date: string; face: string; area: string;
  seat: string; price: string; stock: string; note: string; warning: string;
}

// Only normalize the transport contract; never infer prices from other numbers.
export function readResult(value: unknown, lineCount: number) {
  const input = value as { groups?: unknown }
  if (!Array.isArray(input?.groups) || input.groups.length > 300)
    throw Error('模型返回的数据结构不完整，请重试。')
  const groups: { line: number; rows: AiRow[] }[] = []
  for (const entry of input.groups) {
    if (!entry || typeof entry !== 'object') throw Error('模型返回了无效条目，请重试。')
    const group = entry as { line?: unknown; rows?: unknown }
    if (!Array.isArray(group.rows) || group.rows.length > 100)
      throw Error('模型返回的条目结构不完整，请重试。')
    const line = typeof group.line === 'number' && Number.isInteger(group.line) && group.line > 0 && group.line <= lineCount ? group.line : 0
    const rows = group.rows.map((entry: unknown): AiRow => {
      if (!entry || typeof entry !== 'object') throw Error('模型返回了无效报价，请重试。')
      const row = entry as Record<string, unknown>
      const field = (key: string) => {
        const value = row[key]
        if (value == null) return ''
        if (typeof value !== 'string' && typeof value !== 'number') throw Error('模型返回了无效字段，请重试。')
        return String(value).trim()
      }
      const rawPrice = field('price')
      const compactPrice = rawPrice.replace(/[￥¥元,，\s]/g, '')
      const valid = /^(?:无|\d{1,9}(?:\.\d{1,2})?(?:-\d{1,9}(?:\.\d{1,2})?)?)$/.test(compactPrice)
      const parts = compactPrice.split('-').map(Number)
      const ordered = parts.length !== 2 || parts[0] <= parts[1]
      return {
        line, event: field('event'), date: field('date'), face: field('face'),
        area: field('area'), seat: field('seat'), price: valid && ordered ? compactPrice : rawPrice,
        stock: field('stock'), note: field('note'),
        warning: [field('warning'), !valid || !ordered ? '价格待确认' : '', !line ? '原文行号待确认' : ''].filter(Boolean).join('；'),
      }
    })
    if (rows.length) groups.push({ line, rows })
  }
  if (!groups.length) throw Error('模型未返回报价条目，请重试。')
  return { groups }
}


const cors = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Headers': 'authorization, x-client-info, apikey, content-type',
  'Access-Control-Allow-Methods': 'POST, OPTIONS',
}
const reply = (body: unknown, status = 200) => new Response(JSON.stringify(body), {
  status, headers: { ...cors, 'Content-Type': 'application/json' },
})

const instructions = `你是演出供应商报价提取助手。阅读整份原文，理解活动、日期、票面档位、区域、座位、供应商成本、余票和附加费用的关系，输出 JSON。
票面与成本的默认判断：报价行以数字开头，写成“数字-数字”且没有明确区间语境时，优先把前一个数字解释为票面，把后一个数字解释为供应商成本。例如“380-600”表示票面380、成本600。票面数字不得拆成两个报价，也不得因为票面和成本数值相同而把它们合并。
真正的价格区间需要上下文明确表明两个数字是同一报价项目的价格端点。例如“看台300-400”表示看台价格区间300到400。不能仅凭连字符推断区间。上下文仍无法区分时保留候选并在 warning 中说明，不猜测。
结合整份原文解释分组标题和条目。分组标题只给后续条目提供上下文，本身不是报价。票面、区域和座位按原文及当前分组继承，不凭空添加“普通区”“未知”等默认描述，也不擅自改写票面。
日期和分组可从上下文继承。原文没有限制日期的条目默认适用该分组全部日期。日期和价格分别用斜杠列出且数量相等时，必须按原文顺序一一对应并拆成各日期条目。例如“1.16/17号”后面的“999-1750/1700”表示1.16号票面999、成本1750，1.17号票面999、成本1700；“2399前15排4000/3600”表示相同票面和座位在两天分别为4000和3600。price 字段每条只写对应日期的一个基础成本，不要把斜杠价格合成区间、多个报价或 note。若日期数和价格数不一致，保留可识别候选并在 warning 说明，不自行补齐或错位映射。
附加费用、选区费用保持原文写入 note，不计入基础 price。余票数量放 stock。不要输出 Some(...) 之类的包装。
输出结构为 {"groups":[{"line":原文中从1开始的报价行号,"rows":[{"event":"活动","date":"日期","face":"票面","area":"区域","seat":"座位","price":"基础成本金额，真正区间用短横线，明确无票用无","stock":"余票","note":"附加费用和说明原文","warning":"需人工确认的歧义，无则空字符串"}]}]}。
只输出该 JSON 对象，不输出解释或 Markdown。字段和类型保持上述结构，金额用十进制字符串。`

Deno.serve(async (request) => {
  if (request.method === 'OPTIONS') return new Response('ok', { headers: cors })
  if (request.method !== 'POST') return reply({ error: '仅支持 POST 请求。' }, 405)
  // Validate the signed-in user even if gateway JWT verification is disabled.
  const authorization = request.headers.get('Authorization') || ''
  const url = Deno.env.get('SUPABASE_URL')
  const anonKey = Deno.env.get('SUPABASE_ANON_KEY')
  if (!url || !anonKey) return reply({ error: '云端认证配置缺失。' }, 503)
  try {
    const user = await fetch(`${url}/auth/v1/user`, {
      headers: { Authorization: authorization, apikey: anonKey },
      signal: AbortSignal.timeout(10000),
    })
    if (!user.ok) return reply({ error: '登录已失效，请重新登录。' }, 401)
    const access = await fetch(`${url}/rest/v1/rpc/can_use_performance_registration`, {
      method: 'POST', headers: { Authorization: authorization, apikey: anonKey, 'Content-Type': 'application/json' },
      body: '{}', signal: AbortSignal.timeout(10000),
    })
    if (!access.ok || await access.json() !== true) return reply({ error: '当前账号没有报价权限。' }, 403)
  } catch {
    return reply({ error: '暂时无法验证登录状态，请稍后重试。' }, 503)
  }
  const apiKey = Deno.env.get('DEEPSEEK_API_KEY')
  if (!apiKey) return reply({ error: '请在 Supabase Secrets 中配置 DEEPSEEK_API_KEY。' }, 503)
  let source: string
  try {
    const body = await request.json()
    if (typeof body.source !== 'string' || !body.source.trim()) return reply({ error: '请先粘贴整份报价。' }, 400)
    source = body.source
  } catch {
    return reply({ error: '报价请求格式无效。' }, 400)
  }
  const lines = source.split(/\r?\n/)
  if (source.length > 12000 || lines.length > 300) return reply({ error: '报价较长，请分段解析（最多12000字、300行）。' }, 413)
  try {
    const upstream = await fetch('https://api.deepseek.com/chat/completions', {
      method: 'POST',
      headers: { Authorization: `Bearer ${apiKey}`, 'Content-Type': 'application/json' },
      signal: AbortSignal.timeout(90000),
      body: JSON.stringify({
        model: Deno.env.get('DEEPSEEK_MODEL') || 'deepseek-flash',
        thinking: { type: 'disabled' }, temperature: 0, max_tokens: 8192,
        response_format: { type: 'json_object' },
        messages: [
          { role: 'system', content: instructions },
          { role: 'user', content: JSON.stringify({ source, lines: lines.map((text, index) => ({ line: index + 1, text })) }) },
        ],
      }),
    })
    if (!upstream.ok) {
      const messages: Record<number, string> = {
        401: 'DeepSeek API Key 无效，请检查服务端密钥。',
        402: 'DeepSeek API 余额不足，请充值后重试。',
        429: 'DeepSeek 请求过于频繁，请稍后重试。',
      }
      return reply({ error: messages[upstream.status] || `DeepSeek 调用失败（${upstream.status}），请稍后重试。` }, 502)
    }
    const result = await upstream.json()
    const choice = result.choices?.[0]
    if (choice?.finish_reason === 'length') return reply({ error: 'AI返回内容被截断，请将报价分段解析。' }, 422)
    const content = choice?.message?.content
    if (typeof content !== 'string' || !content.trim()) return reply({ error: 'DeepSeek 返回空结果，请重试。' }, 502)
    let parsed: unknown
    try { parsed = JSON.parse(content) } catch { return reply({ error: 'DeepSeek 返回的 JSON 不完整，请重试。' }, 502) }
    try { return reply(readResult(parsed, lines.length)) } catch (error) {
      return reply({ error: error instanceof Error ? error.message : '模型结果格式无效。' }, 422)
    }
  } catch {
    return reply({ error: 'DeepSeek 请求超时或网络连接失败，请稍后重试。' }, 504)
  }
})
