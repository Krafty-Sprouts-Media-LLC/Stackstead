// What a deploy token may deploy: one part or one deploy group of one app (#2165). Every app is a row
// that opens to its parts; typing finds an app, a part or a group and opens what matches. The one
// chosen folds to a line with Change, so nothing scrolls inside anything else. An app as a whole is
// not a target, and neither is a production part of an app that builds on GitHub (#1800).
import { useEffect, useRef, useState } from 'react'
import type { Project } from '@/api/apps'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'

/** One thing a token may deploy. */
export interface Target {
	id: string
	name: string
	/** Its parts by name, for a deploy group. */
	group?: string[]
}

/** One copy of an app, with what may be deployed in it. */
export interface TargetApp {
	key: string
	app: string
	/** The copy, when the app has more than one. */
	copy?: string
	targets: Target[]
}

/** Every app's targets, by name; a copy with nothing to deploy is left out. */
export function targetApps(projects: Project[] | undefined): TargetApp[] {
	const out: TargetApp[] = []
	for (const p of projects ?? [])
		for (const e of p.environments) {
			if (p.buildWhere === 'github' && e.production) continue
			const parts = e.services.filter((s) => s.kind === 'app')
			const targets: Target[] = [
				...(e.groups ?? []).map((g) => ({
					id: g.id,
					name: g.name,
					group: parts.filter((s) => s.groupId === g.id).map((s) => s.name),
				})),
				...parts.map((s) => ({ id: s.id, name: s.name })),
			]
			if (targets.length)
				out.push({ key: e.id, app: p.name, copy: p.environments.length > 1 ? e.name : undefined, targets })
		}
	return out.sort((a, b) => a.app.localeCompare(b.app))
}

/** What is left of the apps for what was typed: every word must be in the app, its copy or the target. */
export function findTargets(apps: TargetApp[], typed: string): TargetApp[] {
	const words = typed.toLowerCase().split(/\s+/).filter(Boolean)
	if (!words.length) return apps
	return apps.flatMap((a) => {
		const app = `${a.app} ${a.copy ?? ''}`.toLowerCase()
		if (words.every((w) => app.includes(w))) return [a]
		const targets = a.targets.filter((t) => {
			const all = `${app} ${t.name} ${t.group ? 'group' : ''}`.toLowerCase()
			return words.every((w) => all.includes(w))
		})
		return targets.length ? [{ ...a, targets }] : []
	})
}

/** What a target is, in a line. */
const about = (t: Target) =>
	!t.group
		? 'One part'
		: t.group.length
			? `Together: ${t.group.join(', ')}`
			: 'A deploy group with no parts yet'

function TargetMark({ t }: { t: Target }) {
	return (
		<span
			aria-hidden
			className="grid size-6.5 shrink-0 place-items-center rounded-lg bg-brand-soft text-brand"
		>
			<Glyph name={t.group ? 'layers' : 'box'} size="sm" />
		</span>
	)
}

/** Finds and chooses the target. */
export function DeployTarget({
	projects,
	value,
	onChange,
}: {
	projects: Project[] | undefined
	value: string
	onChange: (id: string) => void
}) {
	const [q, setQ] = useState('')
	const [open, setOpen] = useState<string | null>(null)
	const change = useRef<HTMLButtonElement>(null)
	const chose = useRef(false)
	const apps = targetApps(projects)
	const at = apps.find((a) => a.targets.some((t) => t.id === value))
	const chosen = at?.targets.find((t) => t.id === value)
	// The list goes when something is chosen: the keyboard stays, on Change.
	useEffect(() => {
		if (chosen && chose.current) change.current?.focus()
		chose.current = false
	}, [chosen])

	if (at && chosen)
		return (
			<div
				data-v7="target-chosen"
				className="flex min-w-0 items-center gap-3.25 rounded-11 border border-brand-edge bg-brand-soft px-3 py-2.5"
			>
				<AppTile name={at.app} pick />
				<span className="min-w-0 flex-1 wrap-anywhere">
					<b className="block font-name">{chosen.group ? `${chosen.name} (deploy group)` : chosen.name}</b>
					<small className="block text-note text-ink-2">
						{[at.app, at.copy, chosen.group && about(chosen)].filter(Boolean).join(' · ')}
					</small>
				</span>
				<Button
					ref={change}
					type="button"
					size="sm"
					variant="outline"
					onClick={() => {
						setOpen(at.key)
						onChange('')
					}}
				>
					Change
				</Button>
			</div>
		)

	const shown = findTargets(apps, q)
	const typing = q.trim() !== ''
	if (apps.length === 0)
		return (
			<p className="text-ink-3">
				{projects ? 'Nothing here for a token to deploy yet.' : 'Looking at the apps…'}
			</p>
		)
	return (
		<div className="grid gap-2.5">
			<FindBox label="Find an app or a part" value={q} onChange={setQ} className="w-full" tall />
			<ul aria-label="What it may deploy" className="overflow-hidden rounded-11 border border-line">
				{shown.map((a) => {
					// What was typed opens the few it found, not a long list all at once.
					const on = open === a.key || (typing && shown.length <= 4)
					return (
						<li key={a.key} className="not-first:border-t not-first:border-line">
							<button
								type="button"
								aria-expanded={on}
								onClick={() => setOpen(open === a.key ? null : a.key)}
								className="flex min-h-13.25 w-full items-center gap-3.25 px-3 py-2 text-left hover:bg-fill"
							>
								<AppTile name={a.app} pick />
								<span className="min-w-0 flex-1 wrap-anywhere">
									<b className="font-name">{a.app}</b>
									{a.copy && <span className="text-ink-3"> · {a.copy}</span>}
								</span>
								<small className="shrink-0 text-note text-ink-3 tabular-nums">
									{a.targets.length} {a.targets.length === 1 ? 'choice' : 'choices'}
								</small>
								<Glyph name={on ? 'down' : 'right'} size="sm" className="shrink-0 text-ink-3" />
							</button>
							{on && (
								<ul className="grid gap-0.5 bg-sunken p-1.5">
									{a.targets.map((t) => (
										<li key={t.id}>
											<button
												type="button"
												aria-label={`${t.name}, ${t.group ? 'deploy group' : 'part'} of ${a.app}`}
												onClick={() => {
													chose.current = true
													onChange(t.id)
												}}
												className="group flex w-full items-center gap-2.75 rounded-9 px-2.5 py-2 text-left hover:bg-surface"
											>
												<TargetMark t={t} />
												<span className="min-w-0 flex-1 wrap-anywhere">
													<span className="block font-item-on group-hover:text-brand">{t.name}</span>
													<small className="block text-note text-ink-3">{about(t)}</small>
												</span>
											</button>
										</li>
									))}
								</ul>
							)}
						</li>
					)
				})}
			</ul>
			{shown.length === 0 && (
				<p role="status" className={cn('py-1 text-ink-3')}>
					Nothing matches. Try the app’s name, or a part’s.
				</p>
			)}
		</div>
	)
}
