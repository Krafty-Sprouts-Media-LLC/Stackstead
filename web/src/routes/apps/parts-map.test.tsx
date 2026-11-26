import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { MapPart } from '@/api/app-map'
import { PartsMap } from '@/routes/apps/parts-map'

const part = (over: Partial<MapPart>): MapPart => ({
	id: 'p',
	name: 'web',
	kind: 'app',
	role: 'web',
	replicas: 1,
	status: 'running',
	port: 3000,
	public: false,
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
	...over,
})

describe('PartsMap', () => {
	it('flags an exception and draws an outside part without a state dot', () => {
		const parts = [
			part({ id: 'w', name: 'web', public: true, reaches: ['c'], exception: 'Keeps its own proxy' }),
			part({ id: 'c', name: 'cache', kind: 'app', role: 'cache' }),
			part({
				id: 'o',
				name: 'Files',
				kind: 'outside',
				role: 'files',
				status: 'outside',
				outside: true,
				where: 'Cloudflare R2, off the server',
			}),
		]
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		expect(screen.getByRole('img', { name: 'Exception: Keeps its own proxy' })).toBeTruthy()
		expect(screen.getAllByRole('button', { name: 'Files, Outside the server' }).length).toBeGreaterThan(0)
		expect(screen.getAllByRole('button', { name: 'cache, Running' }).length).toBeGreaterThan(0)
	})

	it('puts a proxy in front of the app, between the internet and the code', () => {
		const parts = [
			part({ id: 'x', name: 'proxy', role: 'proxy', public: true, reaches: ['w'] }),
			part({ id: 'w', name: 'web', public: false }),
		]
		render(<PartsMap parts={parts} selected={null} onSelect={() => {}} />)
		expect(screen.getAllByText('In front of the app').length).toBeGreaterThan(0)
		expect(screen.getAllByRole('button', { name: 'proxy, Running' }).length).toBeGreaterThan(0)
	})
})
