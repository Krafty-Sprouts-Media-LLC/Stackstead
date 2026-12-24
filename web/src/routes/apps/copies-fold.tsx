// Copies and previews, folded under an app's Overview (redesign/v10 overview.js fold81, the
// drawing's .e7o lines): Add a copy, one line for each copy that runs another version than
// production (V7's line, overview-blocks.tsx CopiesLines), and one for each pull request from
// outside that waits for an owner or admin, with a way to the Environments page, where every copy
// and preview is, with its rules. It stays open or shut as the person left it while figures
// refresh, and opens by itself while something waits.
import { useQuery } from '@tanstack/react-query'
import type { Project } from '@/api/apps'
import { previewListQuery } from '@/api/previews'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { CopiesLines } from '@/routes/apps/overview-blocks'

/** The fold. `open` is kept by the page, so a refresh never shuts it. */
export function CopiesFold({
	ws,
	p,
	base,
	live,
	open,
	onOpen,
	onAdd,
}: {
	ws: string
	p: Project
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
	/** Each copy's live commit, by environment id. */
	live: Record<string, string | undefined>
	/** Open or shut as the person left it; null until they choose, when it opens while something waits. */
	open: boolean | null
	onOpen: (open: boolean) => void
	/** Add a copy, for those who may (owners and admins). */
	onAdd?: () => void
}) {
	const previews = useQuery(previewListQuery(ws, p.id))
	const waiting = (previews.data ?? []).filter((x) => x.state === 'waiting_approval')
	const copies = p.environments.filter((e) => e.pullRequest == null).length
	const open2 = open ?? waiting.length > 0
	return (
		<details
			data-match="copies"
			open={open2}
			onToggle={(e) => onOpen((e.target as HTMLDetailsElement).open)}
			className="group min-w-0 rounded-card max-page:rounded-13 border border-line bg-surface px-5.5 py-3.5 shadow-panel @max-dash-m/page:px-4"
		>
			<summary className="flex cursor-pointer list-none items-center gap-2 font-semibold marker:hidden group-open:mb-4">
				<Glyph name="right" size="sm" className="text-ink-3 transition-transform group-open:rotate-90" />
				Copies and previews
				<span className="text-note font-normal text-ink-3 tabular-nums">
					{copies} {copies === 1 ? 'copy' : 'copies'}
					{previews.data &&
						`, ${previews.data.length} ${previews.data.length === 1 ? 'preview' : 'previews'}`}
				</span>
			</summary>
			<div className="grid gap-2">
				<div className="flex flex-wrap items-center gap-3">
					{onAdd && (
						<Button variant="outline" size="sm" onClick={onAdd}>
							<Glyph name="plus" size="sm" data-icon="inline-start" />
							Add a copy
						</Button>
					)}
					<Jump href={`${base}/environments`} className="ml-auto">
						Every copy and preview
					</Jump>
				</div>
				<CopiesLines envs={p.environments} live={live} base={base} />
				{waiting.map((pv) => (
					<section
						key={pv.id}
						aria-label={`Pull request ${pv.number} waits`}
						className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-12 bg-warn-soft px-4 py-2.5"
					>
						<Glyph name="warn" size="sm" className="shrink-0 text-warn-ink" />
						<p className="min-w-0 flex-1">
							<b className="font-semibold">
								Pull request #{pv.number} from outside waits for an owner or admin
							</b>
							<span className="text-ink-2">
								{' · '}“{pv.title}” by {pv.author}
							</span>
						</p>
						<Go
							href={`${base}/environments`}
							className="inline-flex h-7 items-center rounded-8 px-2.5 text-ui font-medium hover:bg-surface"
						>
							Look
						</Go>
					</section>
				))}
			</div>
		</details>
	)
}
