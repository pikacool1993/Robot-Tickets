import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parse, splitSamples, suggest, evaluate } from './index.ts'
test('密集报价继承排数和区域，余票只属于前项', () => {
  const got = parse(
    '上海五月天大电影\n12.20号\nA1/2区\n1排28内6500余1 36内5900',
  )
  assert.deepEqual(
    got.map((r) => [r.line, r.area, r.seat, r.price, r.stock]),
    [
      [4, 'A1/2区', '1排28内', '6500', '1'],
      [4, 'A1/2区', '1排36内', '5900', ''],
    ],
  )
})
test('跨年日期和无票按原顺序映射', () =>
  assert.deepEqual(
    parse('昆明薛之谦 12.31/1.1号\n917-无/2100').map((r) => [
      r.date,
      r.face,
      r.price,
    ]),
    [
      ['12.31', '917', '无'],
      ['1.1', '917', '2100'],
    ],
  ))
test('区间、票面折价、附加费', () =>
  assert.deepEqual(
    parse('看台300-400\n680-650\n选区+100/200\n中间+200').map((r) => [
      r.face,
      r.price,
    ]),
    [
      ['', '300-400'],
      ['680', '650'],
    ],
  ))
test('缺分隔符不猜价', () => {
  for (const s of ['2380-无/1无/19500', '2排10内无/9000无/9200'])
    assert.ok(parse('演出 12.17/18/19/20号\n' + s)[0].warning)
})
test('活动分组和连续日期', () => {
  const rows = parse(
    '王牌对王牌录制\n1月13日14日\n日期随机\n审核一个4000\n章昊AHC见面会\n1月1日广州\n正规名额一个2600',
  )
  assert.equal(rows[0].date, '1.13/1.14')
  assert.equal(rows[1].event, '章昊AHC见面会')
  assert.equal(rows[1].date, '1.1')
})
test('学习标签并对未见过的金额生效', () => {
  const text = '演出\n专席1800'
  const expected = [{ ...parse(text)[0], seat: '专属席', warning: '' }]
  const rules = suggest(text, expected, [])
  assert.equal(evaluate([{ text, expected }], []).failed.length, 1)
  assert.equal(evaluate([{ text, expected }], rules).failed.length, 0)
  const row = parse('专席2400', rules)[0]
  assert.equal(row.price, '2400')
  assert.equal(row.seat, '专属席')
})
test('去重并统一换行', () =>
  assert.deepEqual(splitSamples('a\r\n=====\r\na\n=====\nb'), ['a', 'b']))
import { resolveRepair } from './index.ts'
test('多日同价展开，保留分区和票面', () => {
  const rows = parse('广州黄丽玲 12.26/27号\n1380 内场大/小舞台\n前10排2400')
  assert.deepEqual(
    rows.map((r) => [r.date, r.face, r.area, r.price, r.warning]),
    ['12.26', '12.27'].map((d) => [d, '1380', '内场大/小舞台', '2400', '']),
  )
})
test('1无不推断，必须人工补齐', () => {
  const [r] = parse('三亚周杰伦 12.18/19/20号\n2380-无/1无/19500')
  assert.equal(r.face, '2380')
  assert.deepEqual(r.repair.prices, ['无', '', '19500'])
  assert.deepEqual(resolveRepair(r), [])
  r.repair.prices[1] = '无'
  assert.equal(resolveRepair(r)[1].date, '12.19')
})
test('仅在拆分后日期吻合时建议修正', () => {
  const line = '2排10内无/9000无/9200'
  const [r] = parse('广州谢霆锋 12.17/18/19/20号\n1680 A1/2区\n' + line)
  assert.ok(r.warning)
  assert.equal(r.repair.manual, false)
  assert.deepEqual(
    resolveRepair(r).map((x) => x.price),
    ['无', '9000', '无', '9200'],
  )
  assert.ok(parse('演出 12.17/18/19号\n' + line)[0].repair.manual)

})
