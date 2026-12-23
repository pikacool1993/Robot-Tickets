import test from 'node:test'
import assert from 'node:assert/strict'
import { inspect, parse, adjust } from './index.ts'

test('a learned surcharge rule keeps the fee in note and out of base price', () => {
  const source = '演出 12.31号\n内场\n前10排1300 选区+100'
  const rules = [{ kind: 'section', prefix: '内场', seat: '' }, { kind: 'surcharge', prefix: '选区', seat: '' }]
  const result = inspect(source, rules)
  const row = result.rows.find((item) => item.line === 3)
  assert.ok(row)
  assert.equal(row.price, '1300')
  assert.equal(row.note, '选区+100')
  assert.equal(row.area, '内场')
  assert.equal(result.issues.some((issue) => issue.line === 3), false)
  assert.deepEqual(adjust([130000], [130000], 5000), [135000])
})

test('a learned surcharge rule preserves a per-line fee without treating it as price', () => {
  const source = '演出 12.31号\n1280内场大舞台\n第1排2000 中间加200'
  const rules = [
    { kind: 'heading', prefix: '内场大舞台', seat: '' },
    { kind: 'surcharge', prefix: '中间', seat: '' },
  ]
  const rows = parse(source, rules)
  assert.equal(rows.at(-1).price, '2000')
  assert.equal(rows.at(-1).note, '中间加200')
})
