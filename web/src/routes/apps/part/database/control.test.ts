// #1034: a database's Memory & CPU, Stop/Start and Protect lines.
import { describe, expect, it, vi } from 'vitest'
import type { Service } from '@/api/apps'
import { type ControlDeps, dangerLines, sizeLines } from '@/routes/apps/part/database/Control'

const db = (over: Partial<Service> = {}, settings: Partial<Service['settings']> = {}): Service =>
	({
		id: 'd1',
		name: 'orders-db',
		image: 'postgres',
		tag: '18',
		kind: 'database',
		settings: { replicas: 1, health: { kind: 'stays-up', timeout: '5s' }, ...settings },
		liveSettings: { replicas: 1, health: { kind: 'stays-up', timeout: '5s' } },
		protected: true,
		...over,
	}) as Service

const deps = (over: Partial<ControlDeps> = {}): ControlDeps => ({
	ws: 'w1',
	app: 'Shop',
	admin: true,
	owner: true,
	refresh: vi.fn(async () => {}),
	askStop: vi.fn(),
	send: vi.fn(async () => ({})),
	...over,
})

describe('sizeLines', () => {
	it('picks memory and CPU and saves each at once', async () => {
		const d = deps()
		const [mem, cpu] = sizeLines(db({}, { memoryBytes: 640 * 1024 ** 2, cpu: 1 }), d)
		expect(mem.label).toBe('Memory')
		expect(mem.value).toBe(640)
		expect(mem.opts?.some(([v]) => v === 640)).toBe(true)
		expect(cpu.label).toBe('CPU limit')
		expect(cpu.value).toBe(1)
		await mem.save?.(1024)
		expect(d.send).toHaveBeenCalledWith('/api/v1/workspaces/w1/databases/d1/size', 'PUT', {
			memoryBytes: 1024 * 1024 ** 2,
		})
		expect(d.refresh).toHaveBeenCalled()
	})
	it('offers nothing under the floor the server gives, and 256 MB until it does', () => {
		const [pg] = sizeLines(db({ minMemoryBytes: 256 * 1024 ** 2 }), deps())
		expect(pg.opts?.map(([v]) => v)).not.toContain(128)
		expect(pg.opts?.map(([v]) => v)).toContain(256)
		const [rd] = sizeLines(db({ minMemoryBytes: 64 * 1024 ** 2 }), deps())
		expect(rd.opts?.map(([v]) => v)).toContain(128)
		const [other] = sizeLines(db({ image: 'mysql', tag: '8' }), deps())
		expect(other.opts?.map(([v]) => v)).not.toContain(128)
	})
	it('is read-only below admins', () => {
		const [mem] = sizeLines(db(), deps({ admin: false, owner: false }))
		expect(mem.readonly).toBeTruthy()
	})
})

describe('dangerLines', () => {
	it('protects by default, owners only, and asks before Stop', () => {
		const d = deps({ owner: false })
		const [protect, stop] = dangerLines(db({ protected: undefined }), d)
		expect(protect.label).toBe('Protect from deletion')
		expect(protect.value).toBe(true)
		expect(protect.readonly).toBeTruthy()
		expect(stop.label).toBe('Stop orders-db')
		stop.run?.()
		expect(d.askStop).toHaveBeenCalled()
	})
	it('offers Start while stopped, and nothing before its first start', async () => {
		const d = deps()
		const [, start] = dangerLines(db({}, { paused: true }), d)
		expect(start.label).toBe('Start orders-db')
		expect(start.cta).toBe('Start')
		start.run?.()
		await vi.waitFor(() =>
			expect(d.send).toHaveBeenCalledWith('/api/v1/workspaces/w1/databases/d1/start', 'POST'),
		)
		expect(dangerLines(db({ liveSettings: null }), d)).toHaveLength(1)
	})
	it('turns Protect off through the server', async () => {
		const d = deps()
		const [protect] = dangerLines(db(), d)
		await protect.save?.(false)
		expect(d.send).toHaveBeenCalledWith('/api/v1/workspaces/w1/databases/d1/protect', 'PUT', { on: false })
	})
})
