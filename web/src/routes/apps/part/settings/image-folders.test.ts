// A part's image folders (#227): one line per folder with Keep it / Don't
// keep, the volume a kept folder is in, and the deploy's question until it
// is answered; an answer saves the whole list with the folder's choice.
import { describe, expect, it, vi } from 'vitest'
import type { ServiceSettings } from '@/api/apps'
import { askWords, imageFolderLines } from '@/routes/apps/part/settings/ImageFolders'
import type { Line } from '@/routes/settings/engine'

const A = 'a'.repeat(64)
const base = { health: { timeout: '30s' }, stopGrace: '10s', replicas: 1 } as unknown as ServiceSettings

describe('image folder lines', () => {
	it('says where a kept folder lives and asks the deploy question', async () => {
		const stage = vi.fn(async () => undefined)
		const v: ServiceSettings = {
			...base,
			volumes: [{ name: A, path: '/var/lib/postgresql/data', image: true, adopted: true }],
			imageFolders: [
				{ path: '/var/lib/postgresql/data', keep: true },
				{
					path: '/data',
					keep: true,
					ask: [
						{
							name: A,
							size: 1.8 * 2 ** 30,
							guess: 'PostgreSQL data',
							changed: '2026-10-03T12:00:00Z',
							own: true,
						},
					],
				},
				{ path: '/srv', inside: true, keep: true },
			],
		}
		const lines = imageFolderLines('postgres', v, undefined, (l: Line) => l, stage)
		expect(lines.map((l) => l.label)).toEqual([
			'The image keeps /var/lib/postgresql/data',
			'Which volume holds /data?',
			'The image keeps /data',
			'The image keeps /srv',
		])
		expect(lines[0].hint).toBe('In aaaaaaaaaaaa…, the data that was already there. One copy at a time.')
		expect(lines[1].opts?.map((o) => o[1])).toEqual([
			'Not answered yet',
			askWords(v.imageFolders?.[1].ask?.[0] as never),
			'Start empty',
		])
		expect(askWords(v.imageFolders?.[1].ask?.[0] as never)).toMatch(
			/^aaaaaaaaaaaa… \(PostgreSQL data, 1\.8 GB, last changed (\d+ Oct|Oct \d+)( 2026)?\): held back as its data$/,
		)
		await lines[2].save?.('drop')
		expect(stage).toHaveBeenCalledWith({
			settings: {
				imageFolders: [v.imageFolders?.[0], { ...v.imageFolders?.[1], keep: false }, v.imageFolders?.[2]],
			},
		})
	})
})
