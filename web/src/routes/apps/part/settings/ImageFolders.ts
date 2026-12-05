// The folders a part's image keeps (#227, design 0018, part 1): one line per
// folder no part volume covers, "The image keeps /data", with Keep it (the
// default: a volume of its own, reused by every deploy) or Don't keep (it
// starts empty in each new copy). When a deploy stopped to ask which volume
// holds a folder's data, the question is a line of its own until answered.
import type { ImageFolder, ServiceSettings } from '@/api/apps'
import { day, shortVolume, size } from '@/lib/format'
import type { Line } from '@/routes/settings/engine'

type Stage = (body: { settings?: Partial<ServiceSettings> }) => Promise<unknown>

/** The words for one volume a deploy's question offers. */
export function askWords(a: NonNullable<ImageFolder['ask']>[number]): string {
	const what = [
		a.guess,
		a.guess === 'Empty' ? '' : size(a.size),
		a.changed ? `last changed ${day(a.changed)}` : '',
	]
		.filter(Boolean)
		.join(', ')
	return `${shortVolume(a.name)} (${what})${a.own ? ': held back as its data' : ''}`
}

/** The image-folder lines of a part's settings. */
export function imageFolderLines(
	name: string,
	v: ServiceSettings,
	live: ServiceSettings | null | undefined,
	staged: (l: Line) => Line,
	stage: Stage,
): Line[] {
	const folders = v.imageFolders ?? []
	const set = (path: string, change: Partial<ImageFolder>) =>
		stage({ settings: { imageFolders: folders.map((f) => (f.path === path ? { ...f, ...change } : f)) } })
	const lines: Line[] = []
	for (const f of folders) {
		const k = `folder:${f.path}`
		if (f.inside) {
			const inner = (v.volumes ?? []).find((x) => x.path.startsWith(`${f.path.replace(/\/$/, '')}/`))
			lines.push({
				k,
				label: `The image keeps ${f.path}`,
				type: 'info',
				mono: true,
				text: inner ? `${inner.name} is mounted inside it` : 'A volume is mounted inside it',
				tip: 'Its own folder holds only that mount point, so it starts empty in each new copy. The volume inside it is kept.',
			})
			continue
		}
		if ((f.ask ?? []).length > 0) {
			lines.push(
				staged({
					k: `${k}:use`,
					label: `Which volume holds ${f.path}?`,
					type: 'pick',
					value: f.use ?? '',
					opts: [
						['', 'Not answered yet'],
						...(f.ask ?? []).map((a): [string, string] => [a.name, askWords(a)]),
						['empty', 'Start empty'],
					],
					hint: f.use ? undefined : 'The last deploy stopped to ask. Answer, then deploy again.',
					tip: `${name} ran on this server before, so its data for this folder may be in one of these volumes. Nothing was made or removed. The one you choose is used as it is; nothing is copied.`,
					// Sent as '' when cleared: absent, the saved answer would stay.
					save: (x) => set(f.path, { use: String(x) }),
				}),
			)
		}
		const vol = (v.volumes ?? []).find((x) => x.image && x.path === f.path)
		const was = live?.imageFolders?.find((x) => x.path === f.path)
		lines.push(
			staged({
				k,
				label: `The image keeps ${f.path}`,
				type: 'pick',
				value: f.keep ? 'keep' : 'drop',
				def: was ? (was.keep ? 'keep' : 'drop') : undefined,
				opts: [
					['keep', 'Keep it'],
					['drop', 'Don’t keep'],
				],
				hint: f.keep
					? `${vol ? `In ${shortVolume(vol.name)}${vol.adopted ? ', the data that was already there' : ''}. ` : ''}One copy at a time.`
					: 'Starts empty in each new copy.',
				tip: f.keep
					? 'It gets a volume of its own, reused by every deploy, and backed up with the others. Every copy would write the same folder, so the part runs one copy at a time.'
					: 'Each new copy starts with it empty, and its volume is removed with the old copy.',
				save: (x) => set(f.path, { keep: x === 'keep' }),
			}),
		)
	}
	return lines
}
