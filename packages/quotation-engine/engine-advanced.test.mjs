import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parse, inspect, fragments, resolveRepair } from './index.ts'
test('单项名额不继承上行票面', () => {
  const rows = parse(
    '天津张智霖 12.19号\n680-650\n包厢-650\n入场 1500\n嘉宾名额900',
  )
  assert.deepEqual(
    rows.map((r) => [r.face, r.seat, r.price]),
    [
      ['680', '', '650'],
      ['', '包厢', '650'],
      ['', '入场', '1500'],
      ['', '嘉宾名额', '900'],
    ],
  )
})
test('显式票面更新，座位单行票面留空', () => {
  const rows = parse(
    '厦门谭咏麟 12.19/20号\n380-500/450\n780-850/无\n看台前5排1500/无\n看台第1排1800/1600\n内场前5排无/1600',
  )
  assert.deepEqual(
    rows.slice(4).map((r) => r.face),
    ['', '', '', '', '', ''],
  )
})
test('保留站立区域和括号备注', () => {
  const a = parse('香港张艺兴 1.1号\n1991站立 A1/2区\n20内5500 30内4500')
  assert.deepEqual(
    a.map((r) => [r.face, r.area, r.seat]),
    [
      ['1991', 'A1/2区', '站立20内'],
      ['1991', 'A1/2区', '站立30内'],
    ],
  )
  const b = parse('无名之辈\n一排3500（备选前三）')
  assert.equal(b[0].note, '备选前三')
})
test('上半场不重复，单成本多日期分别继承', () => {
  const rows = parse('声生不息\n上半场\n上半场随机4500\n随机区前五4800')
  assert.deepEqual(
    rows.map((r) => [r.area, r.seat]),
    [
      ['上半场', '随机'],
      ['上半场', '随机区前五'],
    ],
  )
  const same = parse('黄丽玲 12.26/27号\n1380 内场大/小舞台\n前10排2400')
  assert.equal(same.length, 2)
  assert.deepEqual(
    same.map((r) => r.date),
    ['12.26', '12.27'],
  )
})
test('来源位置仅高亮成本且零加价可往返', () => {
  const text = '上海五月天\n12.20号\nA1区\n1排28内6500余1 36内5900'
  const q = inspect(text)
  assert.equal(q.issues.length, 0)
  assert.equal(q.zero, text)
  assert.match(q.preview, /28内6600余1 36内6000/)
  const p = []
  const rows = parse('看台300-400', [], p)
  assert.match('看台300-400'.slice(p[0].start, p[0].end), /300-400/)
  assert.equal(
    fragments('看台300-400', 1, p, rows).some((x) => x.kind === 'cost'),
    true,
  )
})
test('人工答案修正可安全预览，未补异常不生成', () => {
  const text = '三亚周杰伦 12.18/19/20号\n2380-无/1无/19500'
  const parsed = parse(text)
  assert.equal(resolveRepair(parsed[0]).length, 0)
  const expected = ['无', '无', '19500'].map((price, i) => ({
    ...parsed[0],
    date: ['12.18', '12.19', '12.20'][i],
    price,
    warning: '',
    repair: undefined,
  }))
  const q = inspect(text, [], expected)
  assert.equal(q.preview.includes('2380-无/无/19600'), true)
})
test('上一票档未明示时等待确认，不改写原文座位描述', () => {
  const text = '绍兴徐良\n12.20号\n1280-1650\n正对前3排1750'
  const q = inspect(text)
  assert.equal(q.preview, '')
  assert.match(q.issues[0].reason, /1280/)
  for (const face of ['', '1280']) {
    const rows = parse(text)
    rows[1].face = face
    assert.equal(
      inspect(text, [], rows).preview,
      '绍兴徐良\n12.20号\n1280-1750\n正对前3排1850',
    )
  }
})
test('模拟调价保留余票、分隔符、附加费与换行', () => {
  const q = inspect(
    '普通场\r\n看台300-400\r\n680-650\r\n选区+100/200\r\n一排3500（备选前三）\r\n',
  )
  assert.equal(
    q.preview,
    '普通场\r\n看台400-500\r\n680-750\r\n选区+100/200\r\n一排3600（备选前三）\r\n',
  )
})
test('行内日期匹配跨年演出，借用后续区域标题，不改变原文格式', () => {
  const q = inspect(
    '广州 12.31/1.1/2号\n31号1/2区前8排14内3800\n1号3/4区前5排16内2600\n1.1/2号\n1080 内场1/2区\n前7排2100/2000\n1080 内场3/4区 小舞台\n前7排2100/2000',
  )
  assert.deepEqual(
    q.rows.slice(0, 2).map((r) => [r.date, r.face, r.area]),
    [
      ['12.31', '1080', '内场1/2区'],
      ['1.1', '1080', '内场3/4区小舞台'],
    ],
  )
  assert.match(q.preview, /31号1\/2区前8排14内3900/)
  assert.equal(q.rows.length, 6)
})
test('多票面不猜，不跨演出补全', () => {
  const q = parse(
    '甲 12.31号\n31号1/2区前8排3800\n1080 内场1/2区\n1280 内场1/2区\n乙 12.31号\n31号1/2区前8排3800',
  )
  assert.ok(q[0].warning)
  assert.equal(q[1].face, '')
  assert.equal(q[1].warning, '')
})
test('随机分区保留组合编号与选区费', () => {
  const q = inspect(
    '高阳 12.24号\n内场随机\nF1/4/5 2000\n看台\nP前5排2000\n看台随机\nC/D/L/K 2000\n选区+100',
  )
  assert.deepEqual(
    q.rows.map((r) => [r.area, r.seat]),
    [
      ['内场 F1/4/5', '随机'],
      ['看台 P', '前5排'],
      ['看台 C/D/L/K', '随机'],
    ],
  )
  assert.match(q.preview, /C\/D\/L\/K 2100\n选区\+100$/)
})
