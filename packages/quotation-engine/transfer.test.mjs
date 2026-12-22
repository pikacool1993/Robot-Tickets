import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  readPack,
  rulePack,
  parse,
  customerText,
  adjust,
  cents,
} from './index.ts'
test('规则包只携带扩展模板，拒绝错误版本、重复和非法模板', () => {
  const rule = { prefix: '专席', seat: '专属席', source: '成本1800' }
  const pack = rulePack('1', [rule])
  assert.ok(!JSON.stringify(pack).includes('成本'))
  assert.equal(
    parse('专席3500', readPack(JSON.stringify(pack)).rules)[0].seat,
    '专属席',
  )
  assert.throws(() => readPack(JSON.stringify({ ...pack, engine: '0.1' })))
  assert.throws(() => rulePack('2', [rule, rule]))
  assert.throws(() => rulePack('3', [{ ...rule, prefix: '1排' }]))
})
test('区间累加后减至成本，手动亏本不再下调', () => {
  const cost = [cents('300.01'), cents('400.01')]
  const up = adjust(cost, adjust(cost, cost, 5000), 10000)
  assert.deepEqual(up, [45001, 55001])
  assert.deepEqual(adjust(cost, up, -20000), cost)
  assert.deepEqual(adjust([10000], [9000], -5000), [9000])
})
test('共享金额分日改价，保留无票、排号、数量、换行和附加费', () => {
  const text =
    '广州 12.26/27号\r\n1380 内场大/小舞台\r\n前10排2400\r\n第1排无/3400 余1\r\n选区+100/200'
  const p = []
  parse(text, [], p)
  assert.equal(
    customerText(text, p, ['2450', '2500', '无', '3500']),
    text.replace('2400', '2450/2500').replace('3400', '3500'),
  )
  assert.equal(
    customerText(text, p, ['2450', '2450', '无', '3500']),
    text.replace('2400', '2450').replace('3400', '3500'),
  )
  assert.throws(() => customerText(text, p, ['2450']))
})
test('分组标题从答案学习，跨票面、跨舞台生效，原格式不变', async () => {
  const { suggest, inspect, evaluate } = await import('./index.ts')
  const text =
    '深圳 12.31号\n1280 内场大舞台\n第1排3500\n1280 内场小舞台\n第1排3500'
  const expected = [3, 5].map((line, i) => ({
    line,
    event: '深圳 12.31号',
    date: '12.31',
    face: '1280',
    area: i ? '内场小舞台' : '内场大舞台',
    seat: '第1排',
    price: '3500',
    warning: '',
    stock: '',
  }))
  const rules = readPack(
    JSON.stringify(rulePack('1', suggest(text, expected, []))),
  ).rules
  assert.equal(rules.length, 2)
  assert.equal(evaluate([{ text, expected }], rules).failed.length, 0)
  const audit = inspect(text.replaceAll('1280', '980'), rules)
  assert.equal(audit.rows[1].face, '980')
  assert.equal(
    audit.preview,
    text.replaceAll('1280', '980').replaceAll('3500', '3600'),
  )
  assert.equal(parse(text, rules.slice(0, 1)).at(-1).face, '')
})
test('用户定义任意固定票档标题，有无空格均继承，规则包保留说明和示例', () => {
  const rule = {
    kind: 'heading',
    prefix: '极致玩家',
    seat: '',
    description: '数字作为票面，固定文字作为区域',
    example: '1580极致玩家\n1排5内3800',
  }
  const pack = readPack(JSON.stringify(rulePack('1', [rule])))
  assert.deepEqual(pack.rules, [rule])
  for (const heading of ['1580极致玩家', '1580 极致玩家']) {
    const text =
      heading +
      '\n1排5内3800 10内3600 15内3400\n2排5内3600 10内3400\n3排5内3400 10内3100'
    const rows = parse(text, pack.rules)
    assert.equal(rows.length, 7)
    assert.ok(
      rows.every(
        (r) => r.face === '1580' && r.area === '极致玩家' && !r.warning,
      ),
    )
    assert.equal(rows.at(-1).seat, '3排10内')
  }
})
test('日期数量与价格数量异常可补齐映射或排除原文行', () => {
  const text = '郑州徐良\n12.31号\n680-1900\n1.1/2/3号\n1580-2700/2300\n1580前10排3800'
  const positions=[]
  parse(text,[],positions)
  const issue=positions.find(p=>p.line===5)
  const corrected=positions.map(p=>p.line===5?{...p,count:3}:p.first>issue.first?{...p,first:p.first+2}:p)
  const correctedText=customerText(text,corrected,['1900','2700','2300','无','3800','3800','3800'])
  assert.match(correctedText,/1580-2700\/2300\/无/)
  const excluded=positions.filter(p=>p.line!==5).map(p=>p.first>issue.first?{...p,first:p.first-1}:p)
  const excludedText=customerText(text,excluded,['1900','3800','3800','3800'],[5])
  assert.ok(!excludedText.includes('1580-2700/2300'))
  assert.match(excludedText,/1580前10排3800/)
})
