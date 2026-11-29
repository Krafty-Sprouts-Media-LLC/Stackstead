// An app whose server visitors cannot reach says "Running, but visitors
// cannot reach it" (#455), from the server's open "unreachable" outage.
import { describe, expect, it } from 'vitest'
import type { Alert } from '@/api/alerts'
import { appState } from '@/routes/apps/AppsPage'
import { type Trouble, unreachableServers } from '@/routes/apps/trouble'

const alert = (over: Partial<Alert>): Alert => ({
	id: 'a1',
	kind: 'unreachable',
	subjectKind: 'server',
	subjectId: 'sv1',
	serviceId: null,
	name: 'ss1',
	severity: 'outage',
	state: 'open',
	openedAt: '2026-11-24T12:00:00Z',
	resolvedAt: null,
	snoozedUntil: null,
	snoozedTillResolved: false,
	title: 'ss1 does not answer from outside on ports 80 and 443',
	what: '',
	matters: '',
	todo: '',
	detail: '',
	link: '',
	...over,
})

describe('an app on a server visitors cannot reach', () => {
	it('knows the servers from their open outage only', () => {
		expect([...unreachableServers([alert({})])]).toEqual(['sv1'])
		// Tell me today: nothing on it has an address yet, so no app is affected.
		expect(unreachableServers([alert({ severity: 'action' })]).size).toBe(0)
		expect(unreachableServers([alert({ state: 'resolved' })]).size).toBe(0)
		expect(unreachableServers([alert({ kind: 'server-silent' })]).size).toBe(0)
	})

	it('says an app never deployed is not deployed yet, never Running (#1018)', () => {
		const parts = [
			{ id: 'app', status: 'new' },
			{ id: 'nginx', status: 'new' },
		]
		expect(appState(parts, new Map(), true)).toEqual({ tone: 'off', word: 'Not deployed yet' })
	})

	it('says a never-deployed app with trouble is a failed first deploy (#1026)', () => {
		const parts = [
			{ id: 'app', status: 'new' },
			{ id: 'nginx', status: 'new' },
		]
		const trouble = new Map<string, Trouble>([['app', { tone: 'warn', why: 'x' }]])
		expect(appState(parts, trouble, true)).toEqual({ tone: 'err', word: 'First deploy failed' })
	})

	it('says Running, but visitors cannot reach it', () => {
		const parts = [{ id: 'web', status: 'running' }]
		expect(appState(parts, new Map(), true)).toEqual({
			tone: 'warn',
			word: 'Running, but visitors cannot reach it',
		})
		expect(appState(parts, new Map(), false)).toEqual({ tone: 'ok', word: 'Running' })
		// A part in trouble says more, and keeps its word.
		expect(appState(parts, new Map([['web', { tone: 'err', why: 'x' }]]), true).word).toBe(
			'Running, 1 part needs you',
		)
	})
})
