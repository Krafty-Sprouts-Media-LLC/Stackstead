// The servers as v10 draws them, on Home and on the Servers page (redesign/v10 views.js servers8
// and map8, opened with ?now=1): a card for each with its size, its room and its meters, and the
// map of which app runs where. Every figure is the server's own; one that does not report says so.
import type { ReactNode } from 'react'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { ServerMark } from '@/components/icon-mark'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'

/** One server's card. */
export interface ServerCard {
	key: string
	name: string
	href?: string
	tone: DotTone
	/** The state in words. Read out beside the dot, and shown when `say` is set. */
	word?: string
	/** The word is shown: something about this server needs a look, or is under way. */
	say?: boolean
	/** "Control server · 4 GB", "8 apps · 16 GB · 4.2 GB room". */
	line: string
	/** Its meters, when it reports; else what it says instead. */
	load?: { cpu: number; mem: number; disk: number }
	instead?: ReactNode
	/** One more line: Stackstead's version and update, or an empty server's first app. */
	extra?: ReactNode
}

/** The cards (redesign/v10 .fleet8). */
export function ServerCards({ cards }: { cards: ServerCard[] }) {
	return (
		<div className="grid grid-cols-fleet border-t border-line">
			{cards.map((c) => (
				<article
					key={c.key}
					aria-label={c.name}
					data-match="server"
					className="min-w-0 px-5.5 py-4.75 shadow-cell-r @max-dash-m/page:px-4"
				>
					{c.href ? (
						<Go href={c.href} className="group flex items-center gap-2.25 font-name hover:text-brand">
							<CardName c={c} />
							<Glyph name="right" size="sm" className="ml-auto text-ink-3" />
						</Go>
					) : (
						<span className="flex items-center gap-2.25 font-name">
							<CardName c={c} />
						</span>
					)}
					<small className="mt-0.75 block text-note text-ink-3">{c.line}</small>
					{c.say && (
						<p
							className={cn(
								'mt-1 text-note font-badge-s',
								c.tone === 'err' ? 'text-err-ink' : c.tone === 'warn' ? 'text-warn-ink' : 'text-ink-2',
							)}
						>
							{c.word}
						</p>
					)}
					{c.load ? (
						(
							[
								['CPU', c.load.cpu],
								['Memory', c.load.mem],
								['Disk', c.load.disk],
							] as const
						).map(([label, v]) => <LoadLine key={label} of={c.name} name={label} pct={v} />)
					) : (
						<p className="mt-3.25 text-note text-ink-3">{c.instead}</p>
					)}
					{c.extra && <div className="mt-4.5 text-note text-ink-2">{c.extra}</div>}
				</article>
			))}
		</div>
	)
}

/** A share of a machine as a line: its name, the bar, the figure (redesign/v10 .load8). */
export function LoadLine({ of, name, pct }: { of: string; name: string; pct: number }) {
	return (
		<span
			data-match="load"
			className="mt-3.25 grid grid-cols-load items-center gap-2 text-fine text-ink-2 tabular-nums"
		>
			{name}
			{/* biome-ignore lint/a11y/useSemanticElements: a native <meter> cannot take v10's look in every browser; the role says the same. */}
			<span
				role="meter"
				aria-label={`${of} ${name}`}
				aria-valuenow={Math.round(pct)}
				aria-valuemin={0}
				aria-valuemax={100}
				className="h-1.5 rounded-6 bg-fill-2"
			>
				<i
					className={cn('block h-full rounded-6', pct >= 90 ? 'bg-err' : pct >= 80 ? 'bg-warn' : 'bg-brand')}
					style={{ width: `${Math.min(100, Math.max(0, pct))}%` }}
				/>
			</span>
			{Math.round(pct)}%
		</span>
	)
}

function CardName({ c }: { c: ServerCard }) {
	const word = c.word ?? (c.tone === 'ok' ? 'Online' : c.tone === 'err' ? 'Not reporting' : '')
	return (
		<>
			<ServerTile name={c.name} />
			<span className="truncate" title={c.name}>
				{c.name}
			</span>
			<Dot tone={c.tone} className="size-1.75" />
			{!c.say && <span className="sr-only">{word}</span>}
		</>
	)
}

/** A server's mark (redesign/v10 serverMark82): its icon on the brand's soft tile. */
export function ServerTile({ name }: { name?: string }) {
	return <ServerMark name={name} className="size-5.5 rounded-6" glyph="size-3.5" />
}

/** One server on the map, with the apps that run on it. */
export interface MapHost {
	id: string
	name: string
	href: string
	/** "4.2 GB room", or what it says when it does not report. */
	line: string
	apps: { key: string; name: string; href: string; tone: DotTone; word: string; parts: number }[]
}

const CELL =
	'relative flex min-w-0 items-center gap-2 rounded-11 border border-line-strong bg-surface p-2.75 text-more font-badge-s shadow-panel hover:border-brand hover:text-brand'

/** The map of what runs where (redesign/v10 .map8). addHref is where an empty server's first app is added, for those who may. */
export function ServerMap({ hosts, addHref }: { hosts: MapHost[]; addHref?: string }) {
	return (
		<div
			data-match="map"
			className="server-dots rounded-b-card border-t border-line px-5.5 py-4.5 @max-dash-m/page:px-4"
		>
			{hosts.map((s) => (
				<section
					key={s.id}
					aria-label={s.name}
					className="grid grid-cols-host items-center gap-8 py-2.5 @max-perf-s:grid-cols-1 @max-perf-s:gap-3.5"
				>
					<Go href={s.href} data-match="map-host" className={cn(CELL, 'flex-wrap bg-brand-soft text-brand')}>
						<ServerTile name={s.name} />
						<b className="min-w-0 flex-1 truncate font-name" title={s.name}>
							{s.name}
						</b>
						<small className="block w-full text-tag font-normal text-ink-2">{s.line}</small>
					</Go>
					<div data-match="map-apps" className="host-line relative grid grid-cols-hosted gap-2.25">
						{s.apps.length ? (
							s.apps.map((a) => (
								<Go key={a.key} href={a.href} data-match="map-app" className={cn(CELL, 'flex-wrap pr-6.25')}>
									<AppTile name={a.name} row />
									<b className="min-w-0 flex-1 truncate font-name" title={a.name}>
										{a.name}
									</b>
									<Dot tone={a.tone} className="absolute top-4.75 right-2.75 size-1.75" />
									<span className="sr-only">{a.word}</span>
									<small className="block w-full text-tag font-normal text-ink-2">
										{a.parts} {a.parts === 1 ? 'part' : 'parts'}
									</small>
								</Go>
							))
						) : addHref ? (
							<Go href={addHref} data-match="map-add" className={CELL}>
								<Glyph name="plus" size="sm" />
								Add an app
							</Go>
						) : (
							<span className="p-2 text-note text-ink-3">Nothing runs here yet.</span>
						)}
					</div>
				</section>
			))}
		</div>
	)
}
