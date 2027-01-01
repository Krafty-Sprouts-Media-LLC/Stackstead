// An app's own alerts (#2530; the drawing redesign/app-alerts): what is open now with its fix, what
// ended in the last 90 days by day, part and kind, and what keeps coming back. Its parts', its
// addresses', its check-ins', its limits' and its server's, for the copy shown. Pressing one tells its
// story; the address names it (?alert=), so a message leads here also after it ended.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useState } from 'react'
import { type Alert, appAlertsQuery } from '@/api/alerts'
import type { Environment, Project } from '@/api/apps'
import { AskButton } from '@/assistant/Dock'
import { Glyph } from '@/components/glyph'
import { PanelNote } from '@/components/page-head'
import { Panel, SymbolTile } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { agoTiny, day, dayKey } from '@/lib/format'
import { cn } from '@/lib/utils'
import { OpenProblem } from '@/routes/alerts/AlertsPage'
import { AlertStory, EndedRow, isBad, kindIcon, kindName, lastedShort } from '@/routes/alerts/ended'
import { MutedRules } from '@/routes/alerts/muted'
import { useCurrentWorkspace } from '@/workspace'

const DAY = 86_400_000
const DAYS = 90
/** How many that ended show before Show older. */
const FIRST = 7

/** A list to choose from above the alerts that ended. */
export const PICK =
	'h-9 min-w-0 rounded-lg bg-surface px-2.75 text-more text-ink shadow-edge transition-edge outline-none focus:shadow-focus'

/** The last 90 days, a bar on each with an alert; pressing one keeps that day. */
function Days({ list, chosen, onPick }: { list: Alert[]; chosen: string; onPick: (d: string) => void }) {
	const by = new Map<string, Alert[]>()
	for (const a of list) by.set(dayKey(a.openedAt), [...(by.get(dayKey(a.openedAt)) ?? []), a])
	const days = Array.from({ length: DAYS }, (_, i) =>
		new Date(Date.now() - (DAYS - 1 - i) * DAY).toISOString(),
	)
	return (
		<>
			{/* biome-ignore lint/a11y/useSemanticElements: a fieldset is a form's; this is a row of days. */}
			<div
				role="group"
				aria-label="Alerts by day, last 90 days"
				data-match="ended-days"
				className="mx-5.5 mt-1.5 flex h-11 items-end gap-0.5 @max-dash-m/page:mx-4 max-page:gap-px"
			>
				{days.map((d) => {
					const here = by.get(dayKey(d))
					if (!here) return <i key={d} className="h-1.25 min-w-0 flex-1 rounded-3 bg-line" />
					const words = `${day(d)}, ${here.length} ${here.length === 1 ? 'alert' : 'alerts'}`
					return (
						<button
							key={d}
							type="button"
							aria-pressed={chosen === dayKey(d)}
							aria-label={words}
							data-tip={words}
							onClick={() => onPick(dayKey(d))}
							style={{ height: `${Math.min(4, here.length) * 15 + 40}%` }}
							className={cn(
								'min-w-0 flex-1 rounded-3 hover:opacity-75 aria-pressed:ring-2 aria-pressed:ring-brand',
								here.some(isBad) ? 'bg-err' : 'bg-warn',
							)}
						/>
					)
				})}
			</div>
			<div
				data-match="ended-ends"
				className="mx-5.5 mt-1.25 flex justify-between text-fine text-ink-3 @max-dash-m/page:mx-4"
			>
				<span>{day(days[0])}</span>
				<span>Today</span>
			</div>
		</>
	)
}

/** The page under the app's heading, for the copy shown. */
export function AppAlerts({ p, env }: { p: Project; env?: Environment }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const openQ = useQuery(appAlertsQuery(w.id, p.id, env?.id ?? '', 'open'))
	const endedQ = useQuery(appAlertsQuery(w.id, p.id, env?.id ?? '', 'resolved'))
	const asked = useRouterState({ select: (s) => (s.location.search as { alert?: string }).alert })
	const [part, setPart] = useState('')
	const [kind, setKind] = useState('')
	const [onDay, setOnDay] = useState('')
	const [all, setAll] = useState(false)
	const open = openQ.data ?? []
	const ended = endedQ.data ?? []
	const show = (id?: string) =>
		navigate({
			to: '.',
			search: ((s: Record<string, unknown>) => ({ ...s, alert: id })) as never,
			replace: true,
			resetScroll: false,
		})
	const nameOf = (a: Alert) => env?.services.find((s) => s.id === a.serviceId)?.name ?? a.name
	const names = [...new Set(ended.map(nameOf))].sort()
	const kinds = [...new Set(ended.map((a) => a.kind))]
	const list = ended.filter(
		(a) =>
			(!part || nameOf(a) === part) && (!kind || a.kind === kind) && (!onDay || dayKey(a.openedAt) === onDay),
	)
	const shown = all ? list : list.slice(0, FIRST)
	const narrowed = !!(part || kind || onDay)
	const reset = () => {
		setPart('')
		setKind('')
		setOnDay('')
	}
	const month = ended.filter((a) => Date.now() - Date.parse(a.openedAt) < 30 * DAY)
	// The same trouble of the same thing, twice or more in 30 days; the one open now counts.
	const groups = new Map<string, Alert[]>()
	for (const a of [...open, ...month]) {
		const k = `${a.kind}|${a.subjectId}`
		groups.set(k, [...(groups.get(k) ?? []), a])
	}
	const back = [...groups.values()].filter((g) => g.length > 1).sort((a, b) => b.length - a.length)
	const longest = month.reduce<Alert | undefined>((m, a) => {
		const long = (x: Alert) => Date.parse(x.resolvedAt ?? x.openedAt) - Date.parse(x.openedAt)
		return !m || long(a) > long(m) ? a : m
	}, undefined)
	// A link to one that is open marks it in the list (OpenProblem); one that ended opens its story.
	const story = asked && openQ.data && !open.some((a) => a.id === asked) ? asked : undefined
	return (
		<div className="grid min-w-0 grid-cols-pair items-start gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1 max-page:gap-3.75">
			<div className="grid min-w-0 gap-5 max-page:gap-3.75">
				<Panel title="Open now" count={openQ.data && open.length} match="cases">
					{openQ.isPending ? (
						<PanelNote status>Looking at what is open…</PanelNote>
					) : openQ.isError ? (
						<Unread what="What is open" message={openQ.error.message} retry={() => openQ.refetch()} />
					) : open.length > 0 ? (
						open.map((a) => <OpenProblem key={a.id} a={a} app={p.name} times={a.times} />)
					) : (
						<div data-match="clear" className="flex items-start gap-3 px-5.5 pt-1 pb-5 @max-dash-m/page:px-4">
							<Glyph name="okc" className="mt-0.5 shrink-0 text-ok-ink" />
							<div>
								<b className="font-name">Nothing is wrong now.</b>
								{endedQ.data && (
									<p className="mt-0.5 text-ink-2">
										{ended[0]
											? `The last one ended ${agoTiny(ended[0].resolvedAt ?? ended[0].openedAt)}: ${ended[0].title}.`
											: `${p.name} has had no alerts in 90 days.`}
									</p>
								)}
							</div>
						</div>
					)}
				</Panel>
				<Panel
					title="Ended"
					count={endedQ.data && ended.length}
					match="ended"
					action={<span className="text-note text-ink-3">Last 90 days</span>}
				>
					{endedQ.isPending ? (
						<PanelNote status>Looking at what ended…</PanelNote>
					) : endedQ.isError ? (
						<Unread what="What ended" message={endedQ.error.message} retry={() => endedQ.refetch()} />
					) : ended.length === 0 ? (
						<PanelNote>Nothing ended in the last 90 days.</PanelNote>
					) : (
						<>
							<Days list={ended} chosen={onDay} onPick={(d) => setOnDay((x) => (x === d ? '' : d))} />
							<div
								data-match="ended-pick"
								className="flex flex-wrap items-center gap-2 px-5.5 py-3.5 @max-dash-m/page:px-4"
							>
								<select
									aria-label="Part"
									value={part}
									onChange={(e) => setPart(e.target.value)}
									className={PICK}
								>
									<option value="">Every part</option>
									{names.map((n) => (
										<option key={n} value={n}>
											{n}
										</option>
									))}
								</select>
								<select
									aria-label="Kind"
									value={kind}
									onChange={(e) => setKind(e.target.value)}
									className={PICK}
								>
									<option value="">Every kind</option>
									{kinds.map((k) => (
										<option key={k} value={k}>
											{kindName(k)}
										</option>
									))}
								</select>
								{onDay && <span className="text-note text-ink-2">{day(`${onDay}T12:00:00`)}</span>}
								{narrowed && (
									<Button size="sm" variant="ghost" onClick={reset}>
										Show all
									</Button>
								)}
							</div>
							{shown.map((a) => (
								<EndedRow key={a.id} a={a} onOpen={show} />
							))}
							{list.length === 0 && <PanelNote>None like that in 90 days.</PanelNote>}
							{list.length > shown.length && (
								<footer className="border-t border-line px-5.5 py-3 @max-dash-m/page:px-4">
									<Button size="sm" variant="outline" onClick={() => setAll(true)}>
										Show {list.length - shown.length} older
									</Button>
								</footer>
							)}
						</>
					)}
				</Panel>
			</div>
			<div className="grid min-w-0 gap-5 max-page:gap-3.75">
				<Panel title="Keeps coming back" match="again">
					{back.map((g) => (
						<button
							key={`${g[0].kind}|${g[0].subjectId}`}
							type="button"
							data-match="again-row"
							onClick={() => {
								setPart(nameOf(g[0]))
								setKind(g[0].kind)
								setOnDay('')
								setAll(true)
							}}
							className="flex w-full min-w-0 items-center gap-3 border-t border-line px-5.5 py-3 text-left hover:bg-fill @max-dash-m/page:px-4"
						>
							<SymbolTile name={kindIcon(g[0].kind)} tone={g.some(isBad) ? 'err' : 'warn'} small />
							<span className="grid min-w-0 flex-1">
								<b className="text-ui font-name">{kindName(g[0].kind)}</b>
								<small className="text-note wrap-anywhere text-ink-3">
									{nameOf(g[0])} · {g[0].state === 'open' ? 'open now' : `last ${agoTiny(g[0].openedAt)}`}
								</small>
							</span>
							<span className="shrink-0 text-note text-ink-2 tabular-nums">{g.length} times</span>
						</button>
					))}
					{back.length === 0 && (
						<PanelNote>{endedQ.data ? 'Nothing came back in 30 days.' : 'Not known yet.'}</PanelNote>
					)}
					{back[0] && (
						// The button is not there while the assistant is off: then its line is not either.
						<footer className="border-t border-line px-5.5 py-3 empty:hidden @max-dash-m/page:px-4">
							<AskButton
								label="Ask why it comes back"
								question={`This came ${back[0].length} times in 30 days. Why does it keep coming back, and what ends it for good?`}
								subject={{
									label: nameOf(back[0][0]),
									context: { kind: 'investigate', alertId: back[0][0].id },
								}}
							/>
						</footer>
					)}
				</Panel>
				<MutedRules project={p.id} env={env?.id} />
				{endedQ.data && openQ.data && (
					<Panel title="Last 30 days" match="month">
						<dl className="m-0 px-5.5 pb-3.5 text-ui @max-dash-m/page:px-4">
							{[
								[
									'Alerts',
									month.length + open.filter((a) => Date.now() - Date.parse(a.openedAt) < 30 * DAY).length,
								],
								['Longest', longest ? lastedShort(longest.openedAt, longest.resolvedAt) : 'None'],
							].map(([k, v]) => (
								<div
									key={k}
									data-match="month-row"
									className="flex justify-between border-t border-line py-2.25"
								>
									<dt className="text-ink-2">{k}</dt>
									<dd className="m-0 font-name tabular-nums">{v}</dd>
								</div>
							))}
						</dl>
					</Panel>
				)}
			</div>
			{story && <AlertStory id={story} known={ended} onOpen={show} onClose={() => show(undefined)} />}
		</div>
	)
}

/** A list that could not be read: never said to be empty. */
function Unread({ what, message, retry }: { what: string; message: string; retry: () => void }) {
	return (
		<PanelNote>
			<p className="mb-3 text-ink-2">
				{what} could not be read. {message}
			</p>
			<Button size="sm" variant="outline" onClick={retry}>
				Try again
			</Button>
		</PanelNote>
	)
}
