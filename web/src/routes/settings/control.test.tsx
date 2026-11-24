import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { isIPAddress } from '@/v6/settings/ControlSettings'

afterEach(() => localStorage.clear())

function api(control: object | (() => Reply), extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { ...ME, user: { ...ME.user, instanceAdmin: true } } },
		'GET /api/v1/admin/control': typeof control === 'function' ? (control as () => Reply) : { body: control },
		// The Updates panel on the same page (updates.test.tsx covers it).
		'GET /api/v1/admin/updates': {
			body: { running: 'v0.3.0', channel: 'final', sourceSet: false, days: [], progress: { step: '' } },
		},
		...extra,
	})
}

const SSLIP = {
	primary: '49-12-188-31.sslip.io',
	hosts: ['49-12-188-31.sslip.io'],
	publicUrl: 'https://49-12-188-31.sslip.io',
	tls: 'auto',
}

describe('control server', () => {
	it('shows the address and how HTTPS works', async () => {
		api(SSLIP)
		renderAt('/w/w1/settings/control/address')
		expect(await screen.findByText('https://49-12-188-31.sslip.io')).toBeInTheDocument()
		expect(screen.getByText('Automatic')).toBeInTheDocument()
		expect(screen.queryByRole('button', { name: /Go back/ })).not.toBeInTheDocument()
	})

	it("shows the server's reason when DNS does not point here, with Try again", async () => {
		const msg =
			'panel.example.com points to 203.0.113.9, not this server (49.12.188.31). Add an A record for panel.example.com pointing to 49.12.188.31, then try again.'
		const calls = api(SSLIP, {
			'POST /api/v1/admin/control/address': {
				status: 422,
				body: { error: { code: 'invalid', message: msg } },
			},
		})
		renderAt('/w/w1/settings/control/address')
		await userEvent.type(await screen.findByLabelText('Your own domain'), 'https://Panel.Example.com/')
		await userEvent.click(screen.getByRole('button', { name: 'Check DNS and switch' }))
		const alert = await screen.findByRole('alert')
		expect(within(alert).getByText(msg)).toBeInTheDocument()
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ host: 'panel.example.com' })
		await userEvent.click(within(alert).getByRole('button', { name: 'Try again' }))
		expect(calls.filter((c) => c.method === 'POST').length).toBe(2)
	})

	it('switches, and lists the old address as redirecting', async () => {
		let switched = false
		api(
			() => ({
				body: switched
					? {
							primary: 'panel.example.com',
							hosts: ['panel.example.com', '49-12-188-31.sslip.io'],
							publicUrl: 'https://panel.example.com',
							tls: 'auto',
						}
					: SSLIP,
			}),
			{
				'POST /api/v1/admin/control/address': () => {
					switched = true
					return { body: { primary: 'panel.example.com', publicUrl: 'https://panel.example.com' } }
				},
			},
		)
		renderAt('/w/w1/settings/control/address')
		await userEvent.type(await screen.findByLabelText('Your own domain'), 'panel.example.com')
		await userEvent.click(screen.getByRole('button', { name: 'Check DNS and switch' }))
		expect(await screen.findByRole('link', { name: 'Open https://panel.example.com' })).toBeInTheDocument()
		expect(await screen.findByText('49-12-188-31.sslip.io')).toBeInTheDocument()
		expect(screen.getByRole('button', { name: 'Go back to 49-12-188-31.sslip.io' })).toBeInTheDocument()
	})
})

describe('isIPAddress', () => {
	it('recognises addresses made from the IP', () => {
		expect(isIPAddress('49-12-188-31.sslip.io')).toBe(true)
		expect(isIPAddress('panel.example.com')).toBe(false)
	})
})
