// What each app keeps on a server's disk (#2193): the largest in one line under the ring, and all of
// them in a side panel, each with its volumes and what its parts wrote outside them.
import { useState } from 'react'
import { CodeCopy } from '@/components/code-copy'
import { Go } from '@/components/link'
import { SidePanel } from '@/components/side-panel'
import { gb } from '@/lib/format'
import { grewWords } from '@/lib/grew'
import { AppTile } from '@/routes/apps/app-header'
import type { DiskApp } from '@/routes/servers/queries'

const NAMED = 3

/** Under this, a line would say 0.0 GB: it is left to the panel. */
const LEAST = 50 * 1024 ** 2

const nameOf = (a: DiskApp) => (a.env ? `${a.name} (${a.env})` : a.name)

export function DiskApps({ ws, server, apps }: { ws: string; server: string; apps: DiskApp[] }) {
	const [open, setOpen] = useState(false)
	if (apps.length === 0) return null
	const top = Math.max(1, apps[0].bytes)
	const shown = apps.filter((a) => a.bytes >= LEAST).slice(0, NAMED)
	return (
		<>
			<p>
				{shown.length > 0 && `Apps’ data: ${shown.map((a) => `${nameOf(a)} ${gb(a.bytes)}`).join(', ')}. `}
				<button
					type="button"
					className="font-medium text-brand hover:underline"
					onClick={() => setOpen(true)}
				>
					See each app
				</button>
			</p>
			<SidePanel icon="server" open={open} onOpenChange={setOpen} title={`What apps keep on ${server}`}>
				<ul aria-label="Apps by size" className="grid gap-5">
					{apps.map((a) => (
						<li key={`${a.slug ?? a.name}-${a.env ?? ''}`} className="grid gap-2">
							<div className="flex items-center gap-2.5">
								{a.slug && <AppTile name={a.name} small />}
								{a.slug ? (
									<Go
										href={`/${ws}/apps/${a.slug}${a.env ? `?env=${encodeURIComponent(a.env)}` : ''}`}
										className="min-w-0 flex-1 truncate font-semibold hover:text-brand"
									>
										{nameOf(a)}
									</Go>
								) : (
									<b className="min-w-0 flex-1 font-semibold">{a.name}</b>
								)}
								{grewWords(a.grew) && (
									<span className="text-note whitespace-nowrap text-ink-3 tabular-nums">
										{grewWords(a.grew)}
									</span>
								)}
								<b className="font-semibold tabular-nums">{gb(a.bytes)}</b>
							</div>
							{a.id && <CodeCopy text={a.id} quiet className="-mt-1.5" />}
							<div aria-hidden className="h-1.5 overflow-hidden rounded-pill bg-fill-2">
								<div
									className="h-full rounded-pill bg-brand"
									style={{ width: `${(a.bytes / top) * 100}%` }}
								/>
							</div>
							{a.items.length > 0 && (
								<ul className="grid gap-1 text-note text-ink-2">
									{a.items.map((x) => (
										<li key={`${x.part}-${x.what}`} className="flex justify-between gap-3">
											<span className="min-w-0 break-words">
												{x.part && <span className="text-ink">{x.part}</span>}
												{x.part && ' · '}
												{x.what !== x.name && x.what}
												{/* The server's own name for it, under what it is (#2493). */}
												{x.name && <CodeCopy text={x.name} quiet className="flex" />}
											</span>
											<span className="shrink-0 text-right tabular-nums">
												{gb(x.bytes)}
												{grewWords(x.grew) && (
													<small className="block text-fine text-ink-3">{grewWords(x.grew)}</small>
												)}
											</span>
										</li>
									))}
								</ul>
							)}
							{a.gone && a.items.length > 0 && (
								<p className="text-note text-ink-3">
									Kept when the app was deleted or moved. Remove it from Review, which also says what still
									holds one back.
								</p>
							)}
						</li>
					))}
				</ul>
			</SidePanel>
		</>
	)
}
