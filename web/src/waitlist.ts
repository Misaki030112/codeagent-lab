/**
 * Wheel-throwing class desk — waitlist rules and API shapes.
 *
 * Pure helpers shared by the front-desk page and its tests. The JSON shapes
 * mirror the Go API in go/waitlist.go.
 */

export interface ClassGuest {
  id: string
  name: string
}

export interface ClassCancellation {
  name: string
  at: string
}

export interface ClassSession {
  id: string
  time: string
  end: string
  title: string
  coach: string
  capacity: number
  guests: ClassGuest[]
  cancellations: ClassCancellation[]
  vacancy: number
}

export interface WaitlistEntry {
  id: string
  name: string
  phone: string
  sessionId: string
  joinedAt: string
  source: string
  contactedAt: string | null
}

export interface WheelClassSnapshot {
  date: string
  now: string
  sessions: ClassSession[]
  waitlist: WaitlistEntry[]
}

export interface QueueItem {
  entry: WaitlistEntry
  position: number
}

/** Phone placeholder the desk shows when a guest left no number. */
export const NO_PHONE = '未留电话'

/** Shortest phone the desk accepts once non-digits are ignored. */
export const MIN_PHONE_DIGITS = 7

/** Eyebrow option shown on the add form. */
export const DESK_SOURCE = '现场'

/** Orders a session's waitlist by registration time, then by id. */
export function sortQueue(entries: readonly WaitlistEntry[]): WaitlistEntry[] {
  return [...entries].sort(
    (a, b) => a.joinedAt.localeCompare(b.joinedAt) || a.id.localeCompare(b.id),
  )
}

/** Everything waiting for one session, in queue order. */
export function queueForSession(
  waitlist: readonly WaitlistEntry[],
  sessionId: string,
): WaitlistEntry[] {
  return sortQueue(waitlist.filter((w) => w.sessionId === sessionId))
}

/**
 * Rows to show for the contact filter. Each row keeps the position it has in
 * the full queue, so filtered lists show the original numbers.
 */
export function visibleQueue(
  queue: readonly WaitlistEntry[],
  onlyUncontacted: boolean,
): QueueItem[] {
  const items: QueueItem[] = []
  queue.forEach((entry, index) => {
    if (!onlyUncontacted || !entry.contactedAt) {
      items.push({ entry, position: index + 1 })
    }
  })
  return items
}

/** How many people in the queue have not been called yet. */
export function countUncontacted(queue: readonly WaitlistEntry[]): number {
  return queue.filter((entry) => !entry.contactedAt).length
}

export interface FilterSummary {
  uncontacted: number
  text: string
  tone: 'idle' | 'alert' | 'done'
}

/** Text and tone for the count beside the "只看未联系" switch. */
export function filterSummary(queue: readonly WaitlistEntry[]): FilterSummary {
  const uncontacted = countUncontacted(queue)
  if (queue.length === 0) {
    return { uncontacted: 0, text: '这场暂无候补', tone: 'idle' }
  }
  if (uncontacted === 0) {
    return { uncontacted: 0, text: '这场都联系过了', tone: 'done' }
  }
  return { uncontacted, text: `还有 ${uncontacted} 位没联系`, tone: 'alert' }
}

/** First row a desk worker should land on after an action. */
export function firstRow(queue: readonly WaitlistEntry[], onlyUncontacted: boolean): WaitlistEntry | null {
  const rows = visibleQueue(queue, onlyUncontacted)
  return rows.length > 0 ? rows[0].entry : null
}

/** Picks the session to show after loading: keep the old one when it exists,
 * otherwise prefer a session with an open seat. */
export function pickSession(sessions: readonly ClassSession[], preferred: string | null): string | null {
  if (preferred && sessions.some((s) => s.id === preferred)) {
    return preferred
  }
  const open = sessions.find((s) => s.vacancy > 0)
  if (open) return open.id
  return sessions.length > 0 ? sessions[0].id : null
}

/** Collapses inner whitespace and trims, matching the server's cleanText. */
export function normalizeName(value: string): string {
  return value.trim().replace(/\s+/g, ' ')
}

/** Counts phone digits, accepting digits in any script like the server does. */
export function countPhoneDigits(value: string): number {
  return Array.from(value).filter((char) => /\p{Nd}/u.test(char)).length
}

export interface InputProblem {
  field: 'name' | 'phone'
  message: string
}

/** Client-side checks so wrong input is caught before calling the API. */
export function validateWaitlistInput(name: string, phone: string): InputProblem | null {
  const cleanName = normalizeName(name)
  if (!cleanName) return { field: 'name', message: '请先写个名字，再加进候补。' }
  if (cleanName.length > 20) return { field: 'name', message: '姓名最多 20 个字。' }
  const cleanPhone = phone.trim()
  if (cleanPhone && countPhoneDigits(cleanPhone) < MIN_PHONE_DIGITS) {
    return { field: 'phone', message: '电话看着少了几位，再核对一下；不填也可以。' }
  }
  return null
}

/** Validation for the "新增场次" form before it reaches the API. */
export interface SessionDraft {
  time: string
  end: string
  title: string
  coach: string
  capacity: number
}

export function validateSessionDraft(draft: SessionDraft): string | null {
  if (!draft.time || !draft.end) return '请把开始和结束时间都选上。'
  if (draft.end <= draft.time) return '结束时间要晚于开始时间。'
  if (!draft.title.trim()) return '请填写课程名称。'
  if (!Number.isInteger(draft.capacity) || draft.capacity < 1 || draft.capacity > 50) {
    return '人数请填 1 到 50 之间。'
  }
  return null
}
