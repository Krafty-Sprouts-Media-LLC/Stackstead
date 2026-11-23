// v6's server lane (redesign/v6 laneHTML, .lane): a bar the width of a server's
// memory. The system's share first, then one block per app sized by its parts'
// memory, a stripe per part (databases darker, failing ones red, deploying ones
// moving), the app's name inside when it is wide enough, then what is free.
// App colours come from a hue per app name (the v6-hue classes in styles.css).
import type { CSSProperties } from 'react'
import { cn } from '@/lib/utils'
import { Go } from './link'

/** One part's stripe. `bytes` is its memory limit when it has one, else what it uses. */
export interface LanePart {
	name: string
	bytes: number
	data: boolean
	bad: boolean
	live: boolean
}

/** One app's block on a server. */
export interface LaneApp {
	id: string
	name: string
	href: string
	hue: number
	parts: LanePart[]
}

/** A stable hue (0 to 359) for an app's name, so its colour is the same on every screen. */
export function appHue(name: string): number {
	let h = 0
	for (const c of name) h = (h * 31 + (c.codePointAt(0) ?? 0)) % 3600
	return (h * 37) % 360
}

/** The CSS variable a hue class reads. */
export const hueStyle = (hue: number) => ({ '--h': hue }) as CSSProperties

/** A server's lane. */
export function Lane({
	totalBytes,
	systemBytes,
	apps,
}: {
	totalBytes: number
	systemBytes: number
	apps: LaneApp[]
}) {
	const pct = (b: number) => (totalBytes > 0 ? (b / totalBytes) * 100 : 0)
	return (
		<div className="relative flex h-9.5 gap-0.75 rounded-xl bg-sunken p-0.75">
			{systemBytes > 0 && (
				<span
					className="v6-lane-sys shrink-0 rounded-lg"
					style={{ width: `${pct(systemBytes)}%` }}
					title="The system and Stackstead's helper"
				/>
			)}
			{apps.map((a) => {
				const bytes = a.parts.reduce((t, p) => t + p.bytes, 0)
				const w = pct(bytes)
				return (
					<Go
						key={a.id}
						href={a.href}
						aria-label={a.name}
						title={`${a.name}: ${a.parts.map((p) => p.name).join(', ')}`}
						className="relative flex min-w-2 shrink gap-px overflow-hidden rounded-lg outline-none transition-transform hover:-translate-y-0.5 hover:shadow-pop focus-visible:-translate-y-0.5 focus-visible:shadow-pop"
						style={{ ...hueStyle(a.hue), flexBasis: `${w}%`, flexGrow: 0 }}
					>
						{a.parts.map((p) => (
							<i
								key={p.name}
								data-part
								data-kind={p.data ? 'data' : 'code'}
								data-bad={p.bad}
								className={cn('v6-lane-part block h-full', p.live && 'pulse-dot')}
								style={{ flex: Math.max(1, p.bytes) }}
							/>
						))}
						{w > 9 && (
							<span className="v6-lane-name pointer-events-none absolute top-1/2 left-1.75 -translate-y-1/2 text-tag font-semibold whitespace-nowrap">
								{a.name}
							</span>
						)}
					</Go>
				)
			})}
			<span className="flex-1" />
		</div>
	)
}
