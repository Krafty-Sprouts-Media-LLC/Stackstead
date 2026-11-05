// API client: JSON in and out, cookies included, errors as ApiError.
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api } from './client'

function reply(status: number, body: unknown) {
	return vi
		.fn()
		.mockResolvedValue(
			new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }),
		)
}

afterEach(() => vi.unstubAllGlobals())

describe('api', () => {
	it('throws ApiError with message from error body', async () => {
		vi.stubGlobal(
			'fetch',
			reply(401, {
				error: { code: 'bad_login', message: "That email and password don't match.", detail: 'x' },
			}),
		)
		const err = await api('/api/v1/auth/login', { method: 'POST', body: {} }).catch((e) => e)
		expect(err).toBeInstanceOf(ApiError)
		expect(err).toMatchObject({
			status: 401,
			code: 'bad_login',
			message: "That email and password don't match.",
			detail: 'x',
		})
	})

	it('sends JSON with cookies and returns the parsed body', async () => {
		const f = reply(200, { needed: true })
		vi.stubGlobal('fetch', f)
		const out = await api<{ needed: boolean }>('/api/v1/setup', { method: 'POST', body: { a: 1 } })
		expect(out).toEqual({ needed: true })
		const [, init] = f.mock.calls[0]
		expect(init.credentials).toBe('include')
		expect(init.body).toBe('{"a":1}')
		expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
	})

	it('explains a failure that is not JSON in plain words', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn().mockResolvedValue(new Response('<html>Bad gateway</html>', { status: 502 })),
		)
		const err = (await api('/api/v1/me').catch((e: unknown) => e)) as ApiError
		expect(err).toMatchObject({ status: 502, code: 'unexpected_response' })
		expect(err.message).toMatch(/control server/)
	})

	it('explains a network failure', async () => {
		vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
		const err = (await api('/api/v1/me').catch((e: unknown) => e)) as ApiError
		expect(err).toMatchObject({ status: 0, code: 'network' })
	})
})
