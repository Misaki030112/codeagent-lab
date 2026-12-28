/**
 * 陶艺课登记 · 候补清单 — front-desk page.
 *
 * Renders today's wheel-throwing sessions, their rosters and the per-session
 * waitlist. Every change goes through the Go API; the cached snapshot is only
 * updated from API responses so the page never drifts from the server.
 */

import {
  DESK_SOURCE,
  NO_PHONE,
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
  type SessionDraft,
  type WaitlistEntry,
  type WheelClassSnapshot,
} from './waitlist.ts'
import {
  addWaitlist,
  cancelGuest,
  createSession,
  fetchSnapshot,
  registerGuest,
  removeWaitlist,
  restoreWaitlist,
  seatWaitlist,
  setContacted,
} from './api.ts'

/* ---------- DOM helpers ---------- */

const $ = <T extends Element = HTMLElement>(selector: string, root: ParentNode = document): T | null =>
  root.querySelector<T>(selector)
const $$ = <T extends Element = HTMLElement>(selector: string, root: ParentNode = document): T[] =>
  [...root.querySelectorAll<T>(selector)]

function esc(value: unknown): string {
  return String(value ?? '').replace(/[&<>"']/g, (char) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  }[char] as string))
}

/* ---------- state ---------- */

interface ConfirmContext {
  kind: 'remove-waitlist' | 'cancel-guest'
  entry?: WaitlistEntry
  sessionId: string
  guestId?: string
  name: string
  position?: number
  phone?: string
  restoreFocus: Element | null
}

const state = {
  data: null as WheelClassSnapshot | null,
  selected: null as string | null,
  error: null as string | null,
  refreshing: false,
  formBusy: false,
  sessionFormBusy: false,
  sessionFormOpen: false,
  pending: new Set<string>(),
  confirm: null as ConfirmContext | null,
  lastUndo: null as WaitlistEntry | null,
  lastAddedId: null as string | null,
  onlyUncontacted: false,
}

let toastTimer: ReturnType<typeof setTimeout> | undefined
let refreshTimer: ReturnType<typeof setInterval> | undefined

function sessionById(id: string | null): ClassSession | null {
  return state.data?.sessions.find((s) => s.id === id) ?? null
}

function entryById(id: string): WaitlistEntry | null {
  return state.data?.waitlist.find((w) => w.id === id) ?? null
}

function selectedSession(): ClassSession | null {
  if (!state.data) return null
  return sessionById(state.selected) ?? state.data.sessions[0] ?? null
}

function queueOf(session: ClassSession): WaitlistEntry[] {
  return queueForSession(state.data?.waitlist ?? [], session.id)
}

function positionOf(entry: WaitlistEntry): number {
  const session = sessionById(entry.sessionId)
  if (!session) return 0
  return queueOf(session).findIndex((w) => w.id === entry.id) + 1
}

function replaceSession(session: ClassSession) {
  if (!state.data) return
  const index = state.data.sessions.findIndex((s) => s.id === session.id)
  if (index >= 0) state.data.sessions[index] = session
}

function setLive(message: string) {
  const live = $('#live')
  if (live) live.textContent = message
}

/* ---------- load ---------- */

async function load({ refresh = false }: { refresh?: boolean } = {}) {
  if (!refresh && !state.data) renderLoading()
  state.refreshing = refresh
  updateRefresh()
  try {
    const data = await fetchSnapshot()
    state.data = data
    state.error = null
    state.selected = pickSession(data.sessions, state.selected)
    const draft = currentDraft()
    const focusKey = refresh ? captureFocus() : null
    renderPage(draft)
    if (focusKey) restoreFocus(focusKey)
  } catch (error) {
    const message = error instanceof Error ? error.message : '操作没有成功，请再试一次。'
    if (state.data) {
      toast(message)
    } else {
      state.error = message
      renderFatal()
    }
  } finally {
    state.refreshing = false
    updateRefresh()
  }
}

function currentDraft(): { name: string; phone: string } | null {
  const name = $<HTMLInputElement>('#add-name')
  if (!name) return null
  return { name: name.value, phone: $<HTMLInputElement>('#add-phone')?.value ?? '' }
}

/** Stable key for the focused control so a background refresh can put focus back. */
function captureFocus(): string | null {
  const active = document.activeElement as HTMLElement | null
  if (!active || active === document.body) return null
  if (active.dataset.focusKey) return `[data-focus-key="${active.dataset.focusKey}"]`
  if (active.id) return `#${active.id}`
  return null
}

function restoreFocus(key: string) {
  const target = $<HTMLElement>(key)
  if (target && !(target as HTMLButtonElement).disabled) target.focus()
}

function updateRefresh() {
  const button = $<HTMLButtonElement>('#refresh')
  if (!button) return
  button.disabled = state.refreshing
  button.textContent = state.refreshing ? '刷新中…' : '刷新'
}

/* ---------- render: page ---------- */

function renderLoading() {
  $('#sessions')!.innerHTML = '<div class="skeleton" aria-hidden="true"><div></div><div></div><div></div></div>'
  $('#wl-tabs')!.innerHTML = ''
  $('#wl-form-slot')!.innerHTML = ''
  $('#wl-filter')!.innerHTML = ''
  $('#wl-list')!.innerHTML = '<div class="skeleton" aria-hidden="true"><div></div><div></div></div>'
  $('#wl-status')!.hidden = true
  $('#wl-foot')!.textContent = ''
  $('#meta-sync')!.innerHTML = '<span class="sync-dot" aria-hidden="true"></span>读取中…'
  $('#sessions')!.setAttribute('aria-busy', 'true')
}

function renderFatal() {
  $('#sessions')!.innerHTML = ''
  $('#wl-tabs')!.innerHTML = ''
  $('#wl-form-slot')!.innerHTML = ''
  $('#wl-filter')!.innerHTML = ''
  $('#wl-status')!.hidden = true
  $('#wl-foot')!.textContent = ''
  $('#day-stats')!.textContent = ''
  $('#wl-list')!.innerHTML = `
    <div class="load-error">
      <strong>候补清单没读出来</strong>
      <p>${esc(state.error || '连接出了点问题。')}</p>
      <button type="button" class="btn" id="retry">重试</button>
    </div>`
  $('#retry')!.addEventListener('click', () => load())
  $('#meta-sync')!.innerHTML =
    '<span class="sync-dot is-off" aria-hidden="true"></span>未同步'
  $('#sessions')!.removeAttribute('aria-busy')
  setLive('候补清单读取失败，可以重试。')
}

function renderPage(draft: { name: string; phone: string } | null = null) {
  const data = state.data
  if (!data) return
  $('#meta-date')!.textContent = data.date
  $('#meta-sync')!.innerHTML = `<span class="sync-dot" aria-hidden="true"></span>已同步 ${esc(data.now)}`
  $('#sessions')!.removeAttribute('aria-busy')
  renderSessions()
  renderSessionForm()
  renderTabs()
  mountForm()
  mountFilter()
  renderStatus()
  renderQueue()
  updateFilter()
  renderFoot()
  renderDayStats()
  syncSelection()
  if (draft) {
    const name = $<HTMLInputElement>('#add-name')
    const phone = $<HTMLInputElement>('#add-phone')
    if (name) name.value = draft.name || ''
    if (phone) phone.value = draft.phone || ''
  }
}

function renderData() {
  renderSessions()
  renderTabs()
  renderStatus()
  renderQueue()
  updateFilter()
  renderFoot()
  renderDayStats()
  syncSelection()
}

function renderDayStats() {
  const target = $('#day-stats')
  if (!target || !state.data) return
  const sessions = state.data.sessions
  const seats = sessions.reduce((total, s) => total + s.capacity, 0)
  const guests = sessions.reduce((total, s) => total + s.guests.length, 0)
  const waiting = state.data.waitlist.length
  if (sessions.length === 0) {
    target.textContent = '今天还没有排课'
    return
  }
  target.textContent = `今天 ${sessions.length} 场 · 已登记 ${guests}/${seats} 人 · 候补 ${waiting} 人在等`
}

/* ---------- render: sessions ---------- */

function renderSessions() {
  const sessions = state.data?.sessions ?? []
  const box = $('#sessions')!
  if (sessions.length === 0) {
    box.innerHTML = `
      <div class="empty">
        <strong>今天还没有排课</strong>
        <p>点上面的「新增场次」把今天的课排上，排好就能看候补。</p>
      </div>`
    return
  }
  box.innerHTML = sessions.map(sessionCard).join('')
}

function sessionCard(session: ClassSession): string {
  const filled = session.guests.length
  const vacancy = session.vacancy
  const waiting = state.data!.waitlist.filter((w) => w.sessionId === session.id).length
  const dots = Array.from({ length: session.capacity }, (_, i) =>
    `<span class="dot${i < filled ? ' is-filled' : ''}"></span>`).join('')
  const badge = vacancy > 0
    ? `<span class="badge badge-open">空 ${vacancy} 位</span>`
    : '<span class="badge badge-full">满员</span>'
  const waitBadge = `<span class="wl-count${waiting ? '' : ' is-empty'}">候补 ${waiting}</span>`
  const guests = session.guests.map((guest) => `
    <li class="guest">
      <span>${esc(guest.name)}</span>
      <button type="button" class="guest-cancel" data-act="cancel-guest"
        data-session="${esc(session.id)}" data-guest="${esc(guest.id)}"
        data-focus-key="cancel:${esc(guest.id)}"
        aria-label="${esc(guest.name)} 退约，空出位置">退约</button>
    </li>`).join('')
  const cancelled = session.cancellations.map((item) =>
    `<li class="guest is-cancelled"><span>${esc(item.name)}</span><small>${esc(item.at)} 退约</small></li>`).join('')
  const rosterEmpty = filled === 0 && session.cancellations.length === 0
    ? '<li class="guest is-hint">还没人登记</li>'
    : ''

  return `
    <article class="session" data-card="${esc(session.id)}">
      <button type="button" class="session-btn" data-session="${esc(session.id)}"
        data-focus-key="session:${esc(session.id)}" aria-pressed="false">
        <span class="session-time">${esc(session.time)}<small>到 ${esc(session.end)}</small></span>
        <span class="session-body">
          <span class="session-name">${esc(session.title)}</span>
          <span class="session-coach">${session.coach ? `教练 ${esc(session.coach)}` : '未指定教练'}</span>
        </span>
        <span class="session-facts">
          <span class="dots" aria-hidden="true">${dots}</span>
          <span class="seat-label">${filled}/${session.capacity}</span>
          ${badge}
          ${waitBadge}
        </span>
      </button>
      <div class="roster" data-session="${esc(session.id)}" hidden>
        <div class="roster-head">
          <h3>已登记 ${filled} / ${session.capacity} 人</h3>
          <span class="roster-note${vacancy > 0 ? ' is-open' : ''}">${vacancy > 0 ? `还有 ${vacancy} 个位置，可直接登记` : '已满，新客人排进候补'}</span>
        </div>
        <ul class="guests" aria-label="${esc(session.time)} 场已登记名单">${guests}${cancelled}${rosterEmpty}</ul>
      </div>
    </article>`
}

/* ---------- render: session form ---------- */

function renderSessionForm() {
  const slot = $('#session-form-slot')!
  const toggle = $<HTMLButtonElement>('#session-toggle')
  if (toggle) {
    toggle.setAttribute('aria-expanded', String(state.sessionFormOpen))
    toggle.textContent = state.sessionFormOpen ? '收起' : '＋ 新增场次'
  }
  if (!state.sessionFormOpen) {
    slot.innerHTML = ''
    return
  }
  if ($('#session-time')) return
  slot.innerHTML = `
    <div class="session-form">
      <h3>新增场次</h3>
      <div class="session-form-row three">
        <div class="field">
          <label for="session-time">开始</label>
          <input id="session-time" type="time" step="300">
        </div>
        <div class="field">
          <label for="session-end">结束</label>
          <input id="session-end" type="time" step="300">
        </div>
        <div class="field">
          <label for="session-capacity">人数</label>
          <input id="session-capacity" type="number" min="1" max="50" inputmode="numeric" value="8">
        </div>
      </div>
      <div class="session-form-row">
        <div class="field">
          <label for="session-title">课程</label>
          <input id="session-title" type="text" maxlength="40" autocomplete="off" placeholder="拉坯入门">
        </div>
        <div class="field">
          <label for="session-coach">教练（可不填）</label>
          <input id="session-coach" type="text" maxlength="20" autocomplete="off" placeholder="阿岚">
        </div>
      </div>
      <p class="form-error" id="session-error" role="alert" hidden></p>
      <div class="session-form-actions">
        <button type="button" class="btn btn-quiet" id="session-cancel">收起</button>
        <button type="button" class="btn" id="session-submit">排进今天</button>
      </div>
    </div>`
  $('#session-submit')!.addEventListener('click', submitSession)
  $('#session-cancel')!.addEventListener('click', () => {
    state.sessionFormOpen = false
    renderSessionForm()
    $('#session-toggle')?.focus()
  })
  for (const input of $$<HTMLInputElement>('#session-form-slot input')) {
    input.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && !event.isComposing) {
        event.preventDefault()
        submitSession()
      }
    })
    input.addEventListener('input', clearSessionError)
  }
}

function sessionError(message: string, field: Element | null = null) {
  const box = $('#session-error')
  if (box) {
    box.textContent = message
    box.hidden = false
  }
  if (field instanceof HTMLElement) field.focus()
  setLive(message)
}

function clearSessionError() {
  const box = $('#session-error')
  if (box) {
    box.hidden = true
    box.textContent = ''
  }
}

function readSessionDraft(): SessionDraft {
  const time = $<HTMLInputElement>('#session-time')?.value ?? ''
  const end = $<HTMLInputElement>('#session-end')?.value ?? ''
  const title = $<HTMLInputElement>('#session-title')?.value ?? ''
  const coach = $<HTMLInputElement>('#session-coach')?.value ?? ''
  const capacity = Number($<HTMLInputElement>('#session-capacity')?.value ?? '')
  return {
    time: time.slice(0, 5),
    end: end.slice(0, 5),
    title: normalizeName(title),
    coach: normalizeName(coach),
    capacity: Number.isFinite(capacity) ? capacity : NaN,
  }
}

async function submitSession() {
  if (state.sessionFormBusy || !state.data) return
  const draft = readSessionDraft()
  const problem = validateSessionDraft(draft)
  if (problem) {
    sessionError(problem, $('#session-time'))
    return
  }
  clearSessionError()
  state.sessionFormBusy = true
  const button = $<HTMLButtonElement>('#session-submit')
  if (button) {
    button.disabled = true
    button.textContent = '排课中…'
  }
  try {
    const { session } = await createSession(draft)
    state.data.sessions.push(session)
    state.data.sessions.sort((a, b) => a.time.localeCompare(b.time))
    state.selected = session.id
    state.sessionFormOpen = false
    renderData()
    renderSessionForm()
    toast(`已排上 ${session.time} ${session.title}`)
    setLive(`已排上 ${session.time} 场，${session.title}`)
    const card = $(`[data-focus-key="session:${session.id}"]`)
    card?.focus()
  } catch (error) {
    sessionError(error instanceof Error ? error.message : '排课没有成功，请再试一次。')
  } finally {
    state.sessionFormBusy = false
    const still = $<HTMLButtonElement>('#session-submit')
    if (still) {
      still.disabled = false
      still.textContent = '排进今天'
    }
  }
}

/* ---------- render: tabs, status, foot ---------- */

function renderTabs() {
  const sessions = state.data?.sessions ?? []
  $('#wl-tabs')!.innerHTML = sessions.map((session) => {
    const count = state.data!.waitlist.filter((w) => w.sessionId === session.id).length
    return `<button type="button" class="wl-tab" data-session="${esc(session.id)}"
      data-focus-key="tab:${esc(session.id)}" aria-pressed="false"
      aria-label="${esc(session.time)} 场，候补 ${count} 人">${esc(session.time)}<span class="count">${count}</span></button>`
  }).join('')
}

function renderStatus() {
  const session = selectedSession()
  const box = $('#wl-status')!
  if (!session) {
    box.hidden = true
    return
  }
  const queue = queueOf(session)
  let text: string
  if (session.vacancy > 0 && queue.length) {
    text = `空出 ${session.vacancy} 位 · 按顺序先联系第 1 位 ${queue[0].name}`
  } else if (session.vacancy > 0) {
    text = `还有 ${session.vacancy} 个位置 · 客人可以直接登记，不用候补`
  } else if (queue.length) {
    text = `已满员 · ${queue.length} 位在等，有人退约再按顺序联系`
  } else {
    text = '已满员 · 暂无候补'
  }
  box.textContent = `${session.time} 场 · ${text}`
  box.hidden = false
  box.classList.toggle('is-full', session.vacancy === 0)
}

function renderFoot() {
  const data = state.data
  if (!data) return
  $('#wl-foot')!.textContent =
    `开头是谁先登记，谁就排前面；改不了先后。移错了在底部提示里撤销；只看未联系时号码不变。最后同步 ${data.now}。`
}

/* ---------- render: add form ---------- */

function mountForm() {
  const slot = $('#wl-form-slot')
  if (!slot) return
  slot.innerHTML = `
    <div class="wl-form">
      <h3>现场加个名字</h3>
      <div class="wl-form-row">
        <div class="field">
          <label for="add-name">姓名</label>
          <input id="add-name" type="text" maxlength="20" autocomplete="off" placeholder="客人的称呼" aria-describedby="form-error">
        </div>
        <div class="field">
          <label for="add-phone">电话（可不填）</label>
          <input id="add-phone" type="tel" inputmode="tel" autocomplete="off" placeholder="能打通的号码" aria-describedby="form-error">
        </div>
      </div>
      <p class="form-error" id="form-error" role="alert" hidden></p>
      <div class="wl-form-actions">
        <button type="button" class="btn" id="add-submit">加到 <span id="add-session-label">${esc(selectedSession()?.time ?? '')}</span> 候补</button>
        <button type="button" class="btn btn-quiet" id="register-submit" hidden>直接登记到 <span id="register-session-label">${esc(selectedSession()?.time ?? '')}</span></button>
      </div>
      <p class="form-hint" id="form-hint"></p>
    </div>`

  $('#add-submit')!.addEventListener('click', submitAdd)
  $('#register-submit')!.addEventListener('click', submitRegister)
  for (const input of [$<HTMLInputElement>('#add-name')!, $<HTMLInputElement>('#add-phone')!]) {
    input.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && !event.isComposing) {
        event.preventDefault()
        submitAdd()
      }
    })
    input.addEventListener('input', clearFormError)
  }
}

function formError(message: string, field: Element | null = null) {
  const box = $('#form-error')
  if (!box) return
  box.textContent = message
  box.hidden = false
  if (field) {
    field.setAttribute('aria-invalid', 'true')
    if (field instanceof HTMLElement) field.focus()
  }
  setLive(message)
}

function clearFormError() {
  const box = $('#form-error')
  if (box) {
    box.hidden = true
    box.textContent = ''
  }
  $('#add-name')?.removeAttribute('aria-invalid')
  $('#add-phone')?.removeAttribute('aria-invalid')
}

function setAddBusy(busy: boolean) {
  state.formBusy = busy
  const button = $<HTMLButtonElement>('#add-submit')
  const register = $<HTMLButtonElement>('#register-submit')
  const session = selectedSession()
  if (button) {
    button.disabled = busy || !session
    if (busy) {
      button.textContent = '加入中…'
    } else if (session) {
      button.innerHTML = `加到 <span id="add-session-label">${esc(session.time)}</span> 候补`
    } else {
      button.textContent = '先排一场课'
    }
  }
  if (register) register.disabled = busy || !session || session.vacancy <= 0
}

async function submitAdd() {
  if (state.formBusy || !state.data) return
  const nameInput = $<HTMLInputElement>('#add-name')
  const phoneInput = $<HTMLInputElement>('#add-phone')
  const session = selectedSession()
  if (!nameInput || !phoneInput || !session) return
  const problem = validateWaitlistInput(nameInput.value, phoneInput.value)
  if (problem) {
    formError(problem.message, problem.field === 'phone' ? phoneInput : nameInput)
    return
  }
  clearFormError()
  setAddBusy(true)
  try {
    const result = await addWaitlist({
      sessionId: session.id,
      name: normalizeName(nameInput.value),
      phone: phoneInput.value.trim(),
      source: DESK_SOURCE,
    })
    state.data.waitlist.push(result.entry)
    state.data.waitlist = sortQueue(state.data.waitlist)
    state.lastAddedId = result.entry.id
    nameInput.value = ''
    phoneInput.value = ''
    renderData()
    const queue = queueOf(session)
    const position = queue.findIndex((w) => w.id === result.entry.id) + 1
    toast(`已把 ${result.entry.name} 加到 ${session.time} 场候补第 ${position} 位`)
    setLive(`已加入 ${session.time} 场候补，第 ${position} 位`)
    nameInput.focus()
    clearAddedHighlight(result.entry.id)
  } catch (error) {
    formError(error instanceof Error ? error.message : '没有加上，请再试一次。', nameInput)
  } finally {
    setAddBusy(false)
  }
}

async function submitRegister() {
  if (state.formBusy || !state.data) return
  const nameInput = $<HTMLInputElement>('#add-name')
  const session = selectedSession()
  if (!nameInput || !session) return
  const name = normalizeName(nameInput.value)
  if (!name) {
    formError('请先写个名字，再直接登记。', nameInput)
    return
  }
  clearFormError()
  setAddBusy(true)
  try {
    const result = await registerGuest(session.id, name)
    replaceSession(result.session)
    nameInput.value = ''
    renderData()
    toast(`已把 ${result.guest.name} 登记到 ${session.time} 场`)
    setLive(`${result.guest.name} 已登记到 ${session.time} 场`)
    nameInput.focus()
  } catch (error) {
    formError(error instanceof Error ? error.message : '登记没有成功，请再试一次。', nameInput)
  } finally {
    setAddBusy(false)
  }
}

/* ---------- render: contact filter ---------- */

function mountFilter() {
  const slot = $('#wl-filter')
  if (!slot) return
  slot.innerHTML = `
    <label class="filter">
      <span class="switch">
        <input type="checkbox" id="only-uncontacted" role="switch" aria-label="只看未联系">
        <span class="filter-track" aria-hidden="true"></span>
      </span>
      <span class="filter-label">只看未联系</span>
    </label>
    <span class="filter-count" id="uncontacted-count" role="status"></span>`
  $('#only-uncontacted')!.addEventListener('change', (event) => {
    state.onlyUncontacted = (event.target as HTMLInputElement).checked
    renderQueue()
    updateFilter()
    const session = selectedSession()
    if (!session) return
    const summary = filterSummary(queueOf(session))
    setLive(state.onlyUncontacted
      ? `只看未联系，${session.time} 场还有 ${summary.uncontacted} 位没联系`
      : `已回到 ${session.time} 场完整候补名单`)
  })
}

function updateFilter() {
  const session = selectedSession()
  const input = $<HTMLInputElement>('#only-uncontacted')
  const count = $('#uncontacted-count')
  if (!input || !count) return
  if (!session) {
    input.checked = false
    input.disabled = true
    count.textContent = ''
    count.classList.remove('is-alert', 'is-done')
    return
  }
  const summary = filterSummary(queueOf(session))
  input.checked = state.onlyUncontacted
  input.disabled = queueOf(session).length === 0
  if (count.textContent !== summary.text) count.textContent = summary.text
  count.classList.toggle('is-alert', summary.tone === 'alert')
  count.classList.toggle('is-done', summary.tone === 'done')
}

/* ---------- render: queue ---------- */

function renderQueue() {
  const session = selectedSession()
  const list = $('#wl-list')
  if (!list) return
  if (!session) {
    list.innerHTML = ''
    return
  }
  const queue = queueOf(session)
  if (queue.length === 0) {
    list.innerHTML = `
      <div class="empty">
        <strong>${esc(session.time)} 场还没有人候补</strong>
        <p>${session.vacancy > 0 ? '这场还有位置，客人可以直接登记；有人问起再来加名字。' : '满员后有人等位，就从上面加名字。'}</p>
      </div>`
    return
  }
  const rows = visibleQueue(queue, state.onlyUncontacted)
  if (rows.length === 0) {
    list.innerHTML = `
      <div class="empty">
        <strong>${esc(session.time)} 场都联系过了</strong>
        <p>没有漏打的电话；关掉「只看未联系」就能看完整名单。</p>
      </div>`
    return
  }
  // Numbers come from the full queue, so filtered rows keep their place.
  list.innerHTML = `<ol class="queue" aria-label="${esc(session.time)} 场候补顺序${
    state.onlyUncontacted ? '，只显示未联系' : ''
  }">${
    rows.map(({ entry, position }) => queueRow(entry, position, session)).join('')
  }</ol>`
}

function queueRow(entry: WaitlistEntry, position: number, session: ClassSession): string {
  const busy = state.pending.has(entry.id)
  const isNext = position === 1 && session.vacancy > 0
  const contacted = Boolean(entry.contactedAt)
  const chips: string[] = []
  if (isNext) chips.push('<span class="chip chip-flag">可以联系了</span>')
  if (position === 1 && session.vacancy === 0) chips.push('<span class="chip chip-wait">等空位</span>')
  if (contacted) chips.push(`<span class="chip chip-contacted">已联系 ${esc(entry.contactedAt)}</span>`)

  const actions: string[] = []
  if (isNext) {
    actions.push(`<button type="button" class="btn" data-act="seat" data-id="${esc(entry.id)}"
      data-focus-key="act:seat:${esc(entry.id)}"${busy ? ' disabled' : ''}>留位给 TA</button>`)
  }
  actions.push(`<button type="button" class="btn btn-quiet" data-act="contact" data-id="${esc(entry.id)}"
    data-focus-key="act:contact:${esc(entry.id)}" aria-pressed="${contacted}"${busy ? ' disabled' : ''}>${contacted ? '取消已联系' : '标记已联系'}</button>`)
  actions.push(`<button type="button" class="btn btn-remove" data-act="remove" data-id="${esc(entry.id)}"
    data-focus-key="act:remove:${esc(entry.id)}"
    aria-label="移出候补：第 ${position} 位 ${esc(entry.name)}"${busy ? ' disabled' : ''}>移出</button>`)

  const classes = ['wl-row']
  if (isNext) classes.push('is-next')
  if (busy) classes.push('is-busy')
  if (state.lastAddedId === entry.id) classes.push('is-new')

  return `
    <li class="${classes.join(' ')}">
      <span class="wl-pos" aria-hidden="true">${position}</span>
      <div class="wl-main">
        <p class="wl-name"><span class="visually-hidden">候补第 ${position} 位，</span>${esc(entry.name)}${chips.join('')}</p>
        <p class="wl-meta">
          <span class="wl-phone">${esc(entry.phone)}</span>
          <span class="wl-sep" aria-hidden="true">·</span>
          <span>今天 ${esc(entry.joinedAt)} 登记${entry.source ? `（${esc(entry.source)}）` : ''}</span>
        </p>
      </div>
      <div class="wl-actions">${actions.join('')}</div>
    </li>`
}

/* ---------- selection ---------- */

function syncSelection() {
  const session = selectedSession()
  for (const button of $$('[data-session]')) {
    if (button.classList.contains('guest-cancel')) continue
    const pressed = button.dataset.session === state.selected
    button.setAttribute('aria-pressed', String(pressed))
    if (button.classList.contains('session-btn')) {
      const card = button.closest('.session')
      card?.classList.toggle('is-selected', pressed)
      card?.querySelector('.roster')?.toggleAttribute('hidden', !pressed)
    }
  }
  const label = $('#add-session-label')
  if (label && session) label.textContent = session.time
  const registerLabel = $('#register-session-label')
  if (registerLabel && session) registerLabel.textContent = session.time
  const register = $<HTMLButtonElement>('#register-submit')
  if (register) {
    register.hidden = !session || session.vacancy <= 0
    register.disabled = !session || session.vacancy <= 0
  }
  const hint = $('#form-hint')
  if (hint) {
    if (!session) hint.textContent = '今天还没排课，先在上面点「新增场次」排一场，才能加候补。'
    else if (session.vacancy > 0) hint.textContent = `这场还有 ${session.vacancy} 个位置，客人可以直接登记；加了也会排进候补，等满员时再用。`
    else hint.textContent = '这场已满员，新加的客人排在队尾，有人退约从第 1 位开始联系。'
  }
  const addButton = $<HTMLButtonElement>('#add-submit')
  if (addButton && !state.formBusy) {
    addButton.disabled = !session
    if (session) addButton.innerHTML = `加到 <span id="add-session-label">${esc(session.time)}</span> 候补`
    else addButton.textContent = '先排一场课'
  }
}

function selectSession(id: string, { focusTarget = null }: { focusTarget?: HTMLElement | null } = {}) {
  if (!state.data || !sessionById(id)) return
  const changed = state.selected !== id
  state.selected = id
  state.lastAddedId = null
  syncSelection()
  renderStatus()
  renderQueue()
  updateFilter()
  renderFoot()
  const session = selectedSession()
  if (!session) return
  setLive(state.onlyUncontacted
    ? `${session.time} 场候补，只看未联系，还有 ${filterSummary(queueOf(session)).uncontacted} 位没联系`
    : `${session.time} 场候补，共 ${queueOf(session).length} 人`)
  if (focusTarget) focusTarget.focus()
  if (changed && window.matchMedia('(max-width: 1000px)').matches) {
    const panel = $('.wl')
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    panel?.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' })
  }
}

/* ---------- actions: waitlist ---------- */

async function toggleContact(id: string) {
  const entry = entryById(id)
  if (!entry || state.pending.has(id)) return
  state.pending.add(id)
  renderQueue()
  try {
    const result = await setContacted(id, !entry.contactedAt)
    entry.contactedAt = result.entry.contactedAt
    toast(result.entry.contactedAt
      ? `已记下：${entry.name} 已联系（${result.entry.contactedAt}）`
      : `已取消 ${entry.name} 的联系标记`)
    setLive(result.entry.contactedAt ? `${entry.name} 标记为已联系` : `${entry.name} 取消联系标记`)
  } catch (error) {
    toast(error instanceof Error ? error.message : '没有记下来，请再试一次。')
  } finally {
    state.pending.delete(id)
    renderQueue()
    updateFilter()
    if (!focusAction('contact', id)) focusQueueStart(entry.sessionId)
  }
}

async function seatEntry(id: string) {
  const entry = entryById(id)
  if (!entry || state.pending.has(id) || !state.data) return
  const session = sessionById(entry.sessionId)
  if (!session) return
  state.pending.add(id)
  renderQueue()
  try {
    const result = await seatWaitlist(id)
    replaceSession(result.session)
    state.data.waitlist = state.data.waitlist.filter((w) => w.id !== id)
    state.pending.delete(id)
    state.lastAddedId = null
    renderData()
    toast(`已为 ${entry.name} 留出 ${session.time} 场的位置，记得联系 TA`)
    setLive(`${entry.name} 已留位，${session.time} 场还剩 ${result.session.vacancy} 个位置`)
    focusQueueStart(session.id)
  } catch (error) {
    toast(error instanceof Error ? error.message : '没有留上，请再试一次。')
    state.pending.delete(id)
    renderQueue()
    updateFilter()
    focusAction('seat', id)
  }
}

function askRemove(id: string) {
  const entry = entryById(id)
  if (!entry) return
  const session = sessionById(entry.sessionId)
  if (!session) return
  const position = positionOf(entry)
  state.confirm = {
    kind: 'remove-waitlist',
    entry,
    sessionId: session.id,
    name: entry.name,
    position,
    phone: entry.phone,
    restoreFocus: document.activeElement,
  }
  const phone = entry.phone && entry.phone !== NO_PHONE ? `，电话 ${esc(entry.phone)}` : ''
  $('#confirm-title')!.textContent = `把「${entry.name}」移出候补？`
  $('#confirm-text')!.innerHTML =
    `TA 排在 <strong>${esc(session.time)} 场第 ${position} 位</strong>${phone}。移出后这一场就没有 TA 的位置了，本页还能撤销一次。`
  openConfirm('移出候补')
  setLive(`确认是否把 ${entry.name} 移出候补`)
}

function askCancelGuest(sessionId: string, guestId: string) {
  const session = sessionById(sessionId)
  const guest = session?.guests.find((g) => g.id === guestId)
  if (!session || !guest) return
  state.confirm = {
    kind: 'cancel-guest',
    sessionId,
    guestId,
    name: guest.name,
    restoreFocus: document.activeElement,
  }
  $('#confirm-title')!.textContent = `把「${guest.name}」记为退约？`
  $('#confirm-text')!.innerHTML =
    `记为退约后，<strong>${esc(session.time)} 场会空出 1 个位置</strong>，候补第 1 位就可以联系了。名单里会留下退约记录，这一步不能在本页撤回。`
  openConfirm('记为退约')
  setLive(`确认是否把 ${guest.name} 记为退约`)
}

function openConfirm(confirmLabel: string) {
  const scrim = $('#scrim')!
  $('#confirm-remove')!.textContent = confirmLabel
  scrim.hidden = false
  $('#confirm-cancel')!.focus()
}

function closeConfirm({ restore = true }: { restore?: boolean } = {}) {
  const scrim = $('#scrim')
  if (!scrim || scrim.hidden) return
  scrim.hidden = true
  const context = state.confirm
  state.confirm = null
  if (restore && context?.restoreFocus?.isConnected) {
    (context.restoreFocus as HTMLElement).focus()
  }
}

async function confirmDialogAction() {
  const context = state.confirm
  if (!context) return
  if (context.kind === 'cancel-guest') {
    await confirmCancelGuest(context)
  } else {
    await confirmRemove(context)
  }
}

async function confirmRemove(context: ConfirmContext) {
  const button = $<HTMLButtonElement>('#confirm-remove')!
  const session = sessionById(context.sessionId)
  button.disabled = true
  button.textContent = '移出中…'
  try {
    const entry = context.entry!
    await removeWaitlist(entry.id)
    state.data!.waitlist = state.data!.waitlist.filter((w) => w.id !== entry.id)
    state.lastAddedId = null
    closeConfirm({ restore: false })
    state.lastUndo = entry
    renderData()
    toast(`已把 ${entry.name} 移出 ${session ? session.time : ''} 场候补`, { undo: true })
    setLive(`已移出 ${entry.name}，9 秒内可以撤销`)
    focusQueueStart(context.sessionId)
  } catch (error) {
    closeConfirm({ restore: false })
    toast(error instanceof Error ? error.message : '没有移出成功，请再试一次。')
    renderData()
  } finally {
    button.disabled = false
    button.textContent = '移出候补'
  }
}

async function confirmCancelGuest(context: ConfirmContext) {
  const button = $<HTMLButtonElement>('#confirm-remove')!
  button.disabled = true
  button.textContent = '记录中…'
  try {
    const result = await cancelGuest(context.sessionId, context.guestId!)
    replaceSession(result.session)
    closeConfirm({ restore: false })
    renderData()
    toast(`已记下 ${result.cancellation.name} 退约，${result.session.time} 场空出 ${result.session.vacancy} 位`)
    setLive(`${result.cancellation.name} 已记为退约，${result.session.time} 场空出位置`)
    focusQueueStart(context.sessionId)
  } catch (error) {
    closeConfirm({ restore: false })
    toast(error instanceof Error ? error.message : '没有记下退约，请再试一次。')
    renderData()
  } finally {
    button.disabled = false
    button.textContent = '记为退约'
  }
}

async function undoRemove() {
  const entry = state.lastUndo
  if (!entry) return
  state.lastUndo = null
  try {
    const result = await restoreWaitlist(entry)
    state.data!.waitlist.push(result.entry)
    state.data!.waitlist = sortQueue(state.data!.waitlist)
    state.lastAddedId = result.entry.id
    renderData()
    const session = sessionById(result.entry.sessionId)
    toast(`已把 ${result.entry.name} 放回 ${session ? session.time : ''} 场候补`)
    setLive(`${result.entry.name} 已回到候补队里`)
    if (!focusAction('remove', result.entry.id)) focusQueueStart(result.entry.sessionId)
    clearAddedHighlight(result.entry.id)
  } catch (error) {
    toast(error instanceof Error ? error.message : '没能放回去，请重新添加。')
  }
}

function clearAddedHighlight(id: string) {
  setTimeout(() => {
    if (state.lastAddedId === id) state.lastAddedId = null
  }, 700)
}

function focusAction(action: string, id: string): boolean {
  const target = $(`[data-act="${action}"][data-id="${id}"]`) as HTMLButtonElement | null
  if (target && !target.disabled) {
    target.focus()
    return true
  }
  return false
}

function focusQueueStart(sessionId: string) {
  if (sessionId !== state.selected) return
  const session = selectedSession()
  if (!session) return
  const queue = queueOf(session)
  const first = firstRow(queue, state.onlyUncontacted)
  if (first) {
    const row = $(`[data-act="contact"][data-id="${first.id}"]`) as HTMLButtonElement | null
    if (row && !row.disabled) {
      row.focus()
      return
    }
  }
  if (state.onlyUncontacted) {
    const toggle = $<HTMLInputElement>('#only-uncontacted')
    if (toggle && !toggle.disabled) {
      toggle.focus()
      return
    }
  }
  $<HTMLInputElement>('#add-name')?.focus()
}

/* ---------- toast ---------- */

function toast(message: string, { undo = false }: { undo?: boolean } = {}) {
  const wrap = $('#toast-wrap')
  if (!wrap) return
  clearTimeout(toastTimer)
  wrap.innerHTML = `<div class="toast" role="status"><span>${esc(message)}</span>${
    undo ? '<button type="button" class="toast-undo" data-act="undo">撤销</button>' : ''
  }</div>`
  toastTimer = setTimeout(() => {
    wrap.innerHTML = ''
  }, undo ? 9000 : 4500)
}

/* ---------- background refresh ---------- */

function canAutoRefresh(): boolean {
  if (!state.data || state.refreshing || state.formBusy || state.sessionFormBusy) return false
  if (state.pending.size > 0 || state.confirm) return false
  const scrim = $('#scrim')
  if (scrim && !scrim.hidden) return false
  const active = document.activeElement as HTMLElement | null
  if (active && active.closest && active.closest('.wl-form, .session-form')) return false
  return true
}

function startAutoRefresh() {
  clearInterval(refreshTimer)
  refreshTimer = setInterval(() => {
    if (document.visibilityState === 'visible' && canAutoRefresh()) {
      void load({ refresh: true })
    }
  }, 60000)
}

/* ---------- events ---------- */

document.addEventListener('click', (event) => {
  const target = event.target as HTMLElement
  const action = target.closest<HTMLElement>('[data-act]')
  if (action) {
    const act = action.dataset.act
    if (act === 'seat') void seatEntry(action.dataset.id!)
    else if (act === 'contact') void toggleContact(action.dataset.id!)
    else if (act === 'remove') askRemove(action.dataset.id!)
    else if (act === 'undo') void undoRemove()
    else if (act === 'cancel-guest') {
      askCancelGuest(action.dataset.session!, action.dataset.guest!)
    }
    return
  }
  const sessionButton = target.closest<HTMLElement>('[data-session]')
  if (sessionButton && !sessionButton.classList.contains('guest-cancel')) {
    selectSession(sessionButton.dataset.session!, { focusTarget: sessionButton })
  }
})

$('#refresh')!.addEventListener('click', () => void load({ refresh: true }))

$('#session-toggle')!.addEventListener('click', () => {
  state.sessionFormOpen = !state.sessionFormOpen
  renderSessionForm()
  if (state.sessionFormOpen) $('#session-time')?.focus()
})

$('#confirm-cancel')!.addEventListener('click', () => closeConfirm())
$('#confirm-remove')!.addEventListener('click', () => void confirmDialogAction())

$('#scrim')!.addEventListener('click', (event) => {
  if ((event.target as HTMLElement).id === 'scrim') closeConfirm()
})

document.addEventListener('keydown', (event) => {
  const scrim = $('#scrim')
  if (!scrim || scrim.hidden) return
  if (event.key === 'Escape') {
    event.preventDefault()
    closeConfirm()
    return
  }
  if (event.key !== 'Tab') return
  const focusables = [$<HTMLButtonElement>('#confirm-cancel'), $<HTMLButtonElement>('#confirm-remove')]
    .filter((el): el is HTMLButtonElement => Boolean(el && !el.disabled))
  if (focusables.length === 0) return
  const index = focusables.indexOf(document.activeElement as HTMLButtonElement)
  event.preventDefault()
  const next = event.shiftKey
    ? focusables[(index <= 0 ? focusables.length : index) - 1]
    : focusables[(index + 1) % focusables.length]
  next.focus()
})

document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'visible' && canAutoRefresh()) {
    void load({ refresh: true })
  }
})

void load()
startAutoRefresh()
