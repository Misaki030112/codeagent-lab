/**
 * Wheel-throwing class desk — HTTP client for the Go API in go/waitlist.go.
 */

import type { ClassCancellation, ClassGuest, ClassSession, WaitlistEntry, WheelClassSnapshot } from './waitlist.ts'

export interface WaitlistAddResponse {
  entry: WaitlistEntry
  queue: WaitlistEntry[]
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(path, {
    headers: { 'content-type': 'application/json' },
    ...init,
  })
  let payload: unknown
  try {
    payload = await response.json()
  } catch {
    payload = null
  }
  if (!response.ok) {
    const message = isRecord(payload) && typeof payload.error === 'string'
      ? payload.error
      : '操作没有成功，请再试一次。'
    throw new Error(message)
  }
  if (!isRecord(payload)) {
    throw new Error('服务器返回的内容看不懂，请刷新看看。')
  }
  return payload as T
}

function send(path: string, method: string, body?: unknown): Promise<any> {
  return request(path, {
    method,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
}

export function fetchSnapshot(): Promise<WheelClassSnapshot> {
  return request<WheelClassSnapshot>('/api/wheel-class')
}

export function addWaitlist(input: {
  sessionId: string
  name: string
  phone: string
  source?: string
}): Promise<WaitlistAddResponse> {
  return send('/api/waitlist', 'POST', input)
}

export function removeWaitlist(id: string): Promise<{ removed: WaitlistEntry }> {
  return send(`/api/waitlist/${encodeURIComponent(id)}`, 'DELETE')
}

export function restoreWaitlist(entry: WaitlistEntry): Promise<{ entry: WaitlistEntry }> {
  return send('/api/waitlist/restore', 'POST', { entry })
}

export function setContacted(id: string, contacted: boolean): Promise<{ entry: WaitlistEntry }> {
  return send(`/api/waitlist/${encodeURIComponent(id)}/contact`, 'POST', { contacted })
}

export function seatWaitlist(id: string): Promise<{ entry: WaitlistEntry; session: ClassSession }> {
  return send(`/api/waitlist/${encodeURIComponent(id)}/seat`, 'POST')
}

export function createSession(input: {
  time: string
  end: string
  title: string
  coach: string
  capacity: number
}): Promise<{ session: ClassSession }> {
  return send('/api/wheel-class/sessions', 'POST', input)
}

export function registerGuest(sessionId: string, name: string): Promise<{
  guest: ClassGuest
  session: ClassSession
}> {
  return send(`/api/wheel-class/sessions/${encodeURIComponent(sessionId)}/guests`, 'POST', { name })
}

export function cancelGuest(sessionId: string, guestId: string): Promise<{
  cancellation: ClassCancellation
  session: ClassSession
}> {
  return send(`/api/wheel-class/sessions/${encodeURIComponent(sessionId)}/cancellations`, 'POST', {
    guestId,
  })
}
