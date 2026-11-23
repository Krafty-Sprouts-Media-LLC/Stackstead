// The head of one server's page, the same on each of its tabs: its name and
// state, its state in a sentence, its facts in a line, Show install command
// while it waits for its helper, and the tabs Overview, Builds and Settings.
import { ServerIcon, TerminalSquareIcon } from 'lucide-react'
import type { Server } from '@/api/types'
import { buttonVariants } from '@/components/ui/button'
import { ago, when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { StateWord } from '../state'
import { Tabs } from '../tabs'
import { CONN, size, usage, version } from './parts'

/** A server's tabs. */
export type ServerTab = 'overview' | 'builds' | 'settings'

/** The header and tabs. onInstall opens the install command. */
export function ServerHead({ s, tab, onInstall }: { s: Server; tab: ServerTab; onInstall: () => void }) {
	const w = useCurrentWorkspace()
	const u = usage(s)
	const [tone, word] = CONN[s.status]
	const full = u && u.disk >= 80
	const st = full ? { tone: 'warn' as const, word: 'Needs attention' } : { tone, word }
	const sentence = full
		? `${s.statusSentence} The disk is ${u.disk}% full; you get an alert at 90%.`
		: s.statusSentence
	const base = `/w/${w.id}/servers/${s.id}`
	return (
		<>
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="flex min-w-0 items-start gap-3.5">
					<span
						className="grid size-11.5 shrink-0 place-items-center rounded-xl bg-sunken text-ink-2"
						aria-hidden="true"
					>
						<ServerIcon className="size-5" />
					</span>
					<div className="min-w-0">
						<div className="flex flex-wrap items-center gap-2.5">
							<h1 className="min-w-0 text-title font-semibold tracking-tight break-all">{s.name}</h1>
							<StateWord tone={st.tone} className="text-ui">
								{st.word}
							</StateWord>
						</div>
						<p className="mt-1 text-ink-2">{sentence}</p>
						<p className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-note text-ink-3">
							{s.hostname && <span className="font-mono break-all">{s.hostname}</span>}
							{s.os && <span>{`${s.os} ${s.osVersion}, ${s.arch}`}</span>}
							{size(s) && <span>{size(s)}</span>}
							{s.agentVersion && (
								<span>
									Helper {version(s.agentVersion)}, {ago(s.lastSeenAt)}
								</span>
							)}
							<span>Added {when(s.createdAt)}</span>
						</p>
					</div>
				</div>
				{s.status === 'waiting' && atLeast(w.role, 'admin') && (
					<button type="button" className={buttonVariants({ size: 'sm' })} onClick={onInstall}>
						<TerminalSquareIcon aria-hidden="true" />
						Show install command
					</button>
				)}
			</header>
			<Tabs
				label="Server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					['Builds', `${base}/builds`, tab === 'builds'],
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
		</>
	)
}
