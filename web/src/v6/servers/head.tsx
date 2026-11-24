// The head of one server's page, the same on each of its tabs: its name and
// state, its state in a sentence, its facts in a line, Show install command
// while it waits for its helper, and the tabs Overview, Terminal and Settings
// (redesign/v6 views/servers.js).
import { ServerIcon, SparklesIcon, TerminalSquareIcon } from 'lucide-react'
import type { Server } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago, when } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Go } from '../link'
import { StateWord } from '../state'
import { Tabs } from '../tabs'
import { CONN, size, usage, version } from './parts'

/** A server's tabs. */
export type ServerTab = 'overview' | 'terminal' | 'settings'

/** The header and tabs. onInstall opens the install command. */
export function ServerHead({ s, tab, onInstall }: { s: Server; tab: ServerTab; onInstall: () => void }) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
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
				<div className="flex flex-wrap gap-2">
					{assistant && (
						<Button size="sm" variant="ghost" className="text-brand" onClick={() => assistant.setOpen(true)}>
							<SparklesIcon data-icon="inline-start" />
							Ask
						</Button>
					)}
					{s.status === 'waiting' && atLeast(w.role, 'admin') ? (
						<button type="button" className={buttonVariants({ size: 'sm' })} onClick={onInstall}>
							<TerminalSquareIcon aria-hidden="true" />
							Show install command
						</button>
					) : (
						atLeast(w.role, 'developer') && (
							<Go href={`${base}/terminal`} className={buttonVariants({ size: 'sm', variant: 'outline' })}>
								<TerminalSquareIcon aria-hidden="true" />
								Terminal
							</Go>
						)
					)}
				</div>
			</header>
			<Tabs
				label="Server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					...(atLeast(w.role, 'developer')
						? [['Terminal', `${base}/terminal`, tab === 'terminal'] as [string, string, boolean]]
						: []),
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
		</>
	)
}
