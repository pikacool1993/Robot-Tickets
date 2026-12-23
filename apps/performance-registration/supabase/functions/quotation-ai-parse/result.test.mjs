import test from 'node:test'
import assert from 'node:assert/strict'

// Import the same single-file function deployed through the dashboard, without serving HTTP.
globalThis.Deno = { serve() {} }
const { readResult } = await import('./index.ts')
const row = (overrides = {}) => ({
  event: '厦门艾志恒', date: '12.31', face: '380', area: '', seat: '',
  price: '600', stock: '', note: '', warning: '', ...overrides,
})

test('keeps face/cost separate and preserves surcharges without changing amounts', () => {
  const value = readResult({ groups: [
    { line: 2, rows: [row()] },
    { line: 8, rows: [row({ face: '980', area: '内场', seat: '前10排', price: '￥1,300元', note: '选区+100' })] },
  ] }, 11)
  assert.equal(value.groups[0].rows[0].face, '380')
  assert.equal(value.groups[0].rows[0].price, '600')
  assert.equal(value.groups[1].rows[0].price, '1300')
  assert.equal(value.groups[1].rows[0].note, '选区+100')
})

test('keeps ambiguous prices and warnings instead of guessing or discarding', () => {
  const result = readResult({ groups: [{ line: 2, rows: [row({ price: '1300 选区+100', warning: '需确认基础价' })] }] }, 11)
  assert.equal(result.groups[0].rows[0].price, '1300 选区+100')
  assert.match(result.groups[0].rows[0].warning, /价格待确认/)
  assert.match(result.groups[0].rows[0].warning, /需确认基础价/)
})

test('keeps real ranges, numeric fields, and missing fields in transport', () => {
  const result = readResult({ groups: [{ line: 2, rows: [row({ price: '300 - 400' }), { price: 600 }] }] }, 11)
  assert.equal(result.groups[0].rows[0].price, '300-400')
  assert.equal(result.groups[0].rows[1].price, '600')
  assert.equal(result.groups[0].rows[1].face, '')
})

test('keeps ordered per-date slash prices as separate single-price rows', () => {
  const value = readResult({ groups: [
    { line: 2, rows: [row({ date: '1.16', face: '999', price: '1750' }), row({ date: '1.17', face: '999', price: '1700' })] },
    { line: 5, rows: [row({ date: '1.16', face: '2399', seat: '前15排', price: '4000' }), row({ date: '1.17', face: '2399', seat: '前15排', price: '3600' })] },
  ] }, 8)
  assert.deepEqual(value.groups[0].rows.map((item) => [item.date, item.price]), [['1.16', '1750'], ['1.17', '1700']])
  assert.deepEqual(value.groups[1].rows.map((item) => [item.date, item.price]), [['1.16', '4000'], ['1.17', '3600']])
})

test('marks invalid source line and reversed range without losing the row', () => {
  const result = readResult({ groups: [{ line: 999, rows: [row({ price: '600-380' })] }] }, 11)
  assert.equal(result.groups[0].line, 0)
  assert.match(result.groups[0].rows[0].warning, /行号待确认/)
  assert.match(result.groups[0].rows[0].warning, /价格待确认/)
})

test('rejects incomplete or empty responses explicitly', () => {
  assert.throws(() => readResult({ groups: [] }, 11), /未返回报价/)
  assert.throws(() => readResult({ rows: [] }, 11), /数据结构不完整/)
})
