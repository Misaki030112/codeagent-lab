import { strict as assert } from 'node:assert'
import { test } from 'node:test'

import {
  countPhoneDigits,
  countUncontacted,
  filterSummary,
  firstRow,
  normalizeName,
  pickSession,
  queueForSession,
  sortQueue,
  validateSessionDraft,
  validateWaitlistInput,
  visibleQueue,
  type ClassSession,
  type WaitlistEntry,
} from './waitlist.ts'

const entry = (over: Partial<WaitlistEntry> & { id: string }): WaitlistEntry => ({
  name: over.id,
  phone: '138 0000 0000',
  sessionId: 's-1330',
  joinedAt: '10:00',
  source: '现场',
  contactedAt: null,
  ...over,
})

const session = (over: Partial<ClassSession> & { id: string }): ClassSession => ({
  time: '13:30',
  end: '15:00',
  title: '拉坯进阶',
  coach: '阿岚',
  capacity: 8,
  guests: [],
  cancellations: [],
  vacancy: 8,
  ...over,
})

test('sortQueue orders by registration time then id', () => {
  const queue = sortQueue([
    entry({ id: 'w-3', joinedAt: '10:05' }),
    entry({ id: 'w-2', joinedAt: '09:42' }),
    entry({ id: 'w-1', joinedAt: '09:42' }),
  ])
  assert.deepEqual(queue.map((w) => w.id), ['w-1', 'w-2', 'w-3'])
})

test('sortQueue does not mutate its input', () => {
  const input = [entry({ id: 'b', joinedAt: '10:05' }), entry({ id: 'a', joinedAt: '09:42' })]
  sortQueue(input)
  assert.deepEqual(input.map((w) => w.id), ['b', 'a'])
})

test('queueForSession keeps only that session in queue order', () => {
  const all = [
    entry({ id: 'w-2', sessionId: 's-1330', joinedAt: '10:05' }),
    entry({ id: 'w-1', sessionId: 's-1330', joinedAt: '09:42' }),
    entry({ id: 'w-3', sessionId: 's-1000', joinedAt: '09:00' }),
  ]
  assert.deepEqual(queueForSession(all, 's-1330').map((w) => w.id), ['w-1', 'w-2'])
  assert.deepEqual(queueForSession(all, 's-1600'), [])
})

test('visibleQueue keeps the original numbers when filtering', () => {
  const queue = [
    entry({ id: 'w-1', joinedAt: '08:55', contactedAt: '09:30' }),
    entry({ id: 'w-2', joinedAt: '09:10' }),
    entry({ id: 'w-3', joinedAt: '09:47' }),
  ]
  assert.deepEqual(visibleQueue(queue, false).map((r) => [r.position, r.entry.id]), [
    [1, 'w-1'],
    [2, 'w-2'],
    [3, 'w-3'],
  ])
  assert.deepEqual(visibleQueue(queue, true).map((r) => [r.position, r.entry.id]), [
    [2, 'w-2'],
    [3, 'w-3'],
  ])
})

test('visibleQueue hides everything once all entries are contacted', () => {
  const queue = [
    entry({ id: 'w-1', contactedAt: '09:30' }),
    entry({ id: 'w-2', contactedAt: '10:00' }),
  ]
  assert.deepEqual(visibleQueue(queue, true), [])
  assert.equal(visibleQueue(queue, false).length, 2)
})

test('countUncontacted and filterSummary describe the queue', () => {
  assert.equal(countUncontacted([]), 0)
  assert.equal(countUncontacted([entry({ id: 'a' }), entry({ id: 'b', contactedAt: '09:00' })]), 1)

  assert.deepEqual(filterSummary([]), { uncontacted: 0, text: '这场暂无候补', tone: 'idle' })
  assert.deepEqual(
    filterSummary([entry({ id: 'a' }), entry({ id: 'b' })]),
    { uncontacted: 2, text: '还有 2 位没联系', tone: 'alert' },
  )
  assert.deepEqual(
    filterSummary([entry({ id: 'a', contactedAt: '09:00' })]),
    { uncontacted: 0, text: '这场都联系过了', tone: 'done' },
  )
})

test('firstRow follows the filter', () => {
  const queue = [
    entry({ id: 'w-1', contactedAt: '09:30' }),
    entry({ id: 'w-2' }),
  ]
  assert.equal(firstRow(queue, false)?.id, 'w-1')
  assert.equal(firstRow(queue, true)?.id, 'w-2')
  assert.equal(firstRow([], true), null)
  assert.equal(firstRow([entry({ id: 'w-1', contactedAt: '09:30' })], true), null)
})

test('pickSession keeps a valid choice and prefers an open session on first load', () => {
  const sessions = [
    session({ id: 's-1000', time: '10:00', vacancy: 0 }),
    session({ id: 's-1330', time: '13:30', vacancy: 1 }),
    session({ id: 's-1600', time: '16:00', vacancy: 2 }),
  ]
  assert.equal(pickSession(sessions, 's-1600'), 's-1600')
  assert.equal(pickSession(sessions, 'gone'), 's-1330')
  assert.equal(pickSession(sessions, null), 's-1330')
  assert.equal(pickSession([session({ id: 's-1000', vacancy: 0 })], null), 's-1000')
  assert.equal(pickSession([], null), null)
})

test('normalizeName trims and collapses whitespace', () => {
  assert.equal(normalizeName('  林   小满  '), '林 小满')
  assert.equal(normalizeName('   '), '')
})

test('countPhoneDigits counts digits in any script', () => {
  assert.equal(countPhoneDigits('138 0013 8842'), 11)
  assert.equal(countPhoneDigits('电话：138-0013'), 7)
  assert.equal(countPhoneDigits('abcdef'), 0)
})

test('validateWaitlistInput matches the server rules', () => {
  assert.equal(validateWaitlistInput('林小满', '138 0013 8842'), null)
  assert.equal(validateWaitlistInput('林小满', ''), null)
  assert.deepEqual(validateWaitlistInput('   ', ''), { field: 'name', message: '请先写个名字，再加进候补。' })
  assert.deepEqual(validateWaitlistInput('一'.repeat(21), ''), { field: 'name', message: '姓名最多 20 个字。' })
  assert.deepEqual(validateWaitlistInput('甲', '123'), {
    field: 'phone',
    message: '电话看着少了几位，再核对一下；不填也可以。',
  })
  assert.equal(validateWaitlistInput('甲', '1234567'), null)
})

test('validateSessionDraft checks the schedule form', () => {
  assert.equal(validateSessionDraft({ time: '13:30', end: '15:00', title: '拉坯进阶', coach: '', capacity: 8 }), null)
  assert.match(validateSessionDraft({ time: '', end: '15:00', title: '拉坯', coach: '', capacity: 8 }) ?? '', /开始和结束/)
  assert.match(validateSessionDraft({ time: '15:00', end: '13:30', title: '拉坯', coach: '', capacity: 8 }) ?? '', /晚于/)
  assert.match(validateSessionDraft({ time: '13:30', end: '15:00', title: ' ', coach: '', capacity: 8 }) ?? '', /课程名称/)
  assert.match(validateSessionDraft({ time: '13:30', end: '15:00', title: '拉坯', coach: '', capacity: 0 }) ?? '', /1 到 50/)
  assert.match(validateSessionDraft({ time: '13:30', end: '15:00', title: '拉坯', coach: '', capacity: 51 }) ?? '', /1 到 50/)
  assert.match(validateSessionDraft({ time: '13:30', end: '15:00', title: '拉坯', coach: '', capacity: Number.NaN }) ?? '', /1 到 50/)
})
