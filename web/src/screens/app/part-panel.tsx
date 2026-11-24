// v6's part in place (redesign/v6 partDetail): the part opened under the map,
// with its state, what it uses now, its address inside the app to copy, and
// links to its own pages (today's service or database sections until those
// become tabs of the app).
import { CopyIcon, XIcon } from 'lucide-react'
import { toast } from 'sonner'
import type { MapPart } from '@/api/app-map'
import { Dot } from '@/components/dot'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { partState, partUse } from '@/screens/app/parts-map'

const LINK = cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-ink-2')

/** The open part. */
export function PartPanel({
	app,
	ws,
	part,
	onClose,
	developer = true,
}: {
	ws: string
	/** The app the part is in: an app part's links are the app's tabs, with the part chosen. */
	app: string
	part: MapPart
	onClose: () => void
	/** Logs and settings need a developer; viewers get the pages they may open. */
	developer?: boolean
}) {
	const st = partState(part)
	const base = `/${ws}/databases/${part.id}`
	const tab = (t: string) => `/${ws}/apps/${app}/${t}?part=${encodeURIComponent(part.name)}`
	const all: [string, string, boolean][] =
		part.kind === 'database'
			? [
					['Open', base, true],
					['Backups', `${base}/backups`, true],
					['Settings', `${base}/settings`, developer],
				]
			: [
					['Deployments', tab('deployments'), true],
					['Logs', tab('logs'), developer],
					['Metrics', tab('metrics'), true],
					['Settings', tab('settings'), developer],
				]
	const links = all.filter((l) => l[2])
	const address = part.port ? `${part.name}:${part.port}` : ''
	const memPct = part.limitBytes ? (part.memBytes / part.limitBytes) * 100 : null
	return (
		<section aria-label={part.name} className="mt-3.5 rounded-2xl px-5 py-4.5 ring-1 ring-line">
			<div className="flex flex-wrap items-center gap-2.5">
				<b className="text-base font-semibold">{part.name}</b>
				<span className="inline-flex items-center gap-1.5 text-ui font-medium">
					<Dot tone={st.tone} />
					{st.word}
				</span>
				<span className="flex-1" />
				{links.map(([name, href]) => (
					<Go key={name} href={href} className={LINK}>
						{name}
					</Go>
				))}
				<button
					type="button"
					onClick={onClose}
					aria-label="Close"
					className={cn(buttonVariants({ variant: 'ghost', size: 'icon-sm' }))}
				>
					<XIcon aria-hidden="true" />
				</button>
			</div>
			<div className="mt-3.5 grid gap-5 sm:grid-cols-3">
				<div>
					<p className="text-note text-ink-3">CPU</p>
					<p className="text-lg font-semibold tabular-nums">
						{part.cpuPct == null ? '—' : `${Math.round(part.cpuPct)}%`}
					</p>
				</div>
				<div>
					<p className="text-note text-ink-3">Memory</p>
					<p className="text-lg font-semibold tabular-nums">{partUse(part).split(',')[0]}</p>
					{memPct != null && <Meter pct={memPct} label={`${part.name} memory`} className="mt-1" />}
				</div>
				<div>
					<p className="text-note text-ink-3">Reached from the internet</p>
					<p className="text-ui">{part.public ? part.domains.join(', ') : 'No, only by the app’s parts'}</p>
				</div>
			</div>
			{address && (
				<div className="mt-3.5 flex flex-wrap items-center gap-2 text-note">
					<span className="text-ink-3">From the app’s parts</span>
					<button
						type="button"
						className="inline-flex items-center gap-1.5 rounded-md bg-sunken px-2 py-0.5 font-mono text-ink hover:bg-fill-2"
						onClick={() => {
							void navigator.clipboard?.writeText(address)
							toast.success('Address copied', { description: address })
						}}
					>
						{address}
						<CopyIcon className="size-3.5 text-ink-3" aria-hidden="true" />
					</button>
				</div>
			)}
		</section>
	)
}
