// Add a server, as v10 draws it (redesign/v10 core/views/servers.js VIEWS.joinServer): where you are, its
// name, the command to run on it as root, which shows at once (single use, for an hour; a new one when
// the name changes), what is needed first and what the command does. The page waits for it to call in,
// then opens the way on: Add its first app, and Open it. ?name= pre-fills the name, for a new command
// for a server that never called in.
import { useMutation, useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { JoinCode, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { StepsLine } from '@/components/steps-line'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The systems the install script accepts (internal/install). */
export const SUPPORTED = 'Ubuntu 26.04 or 24.04, Debian 13 or 12'

const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/

/** The Add a server page. */
export function AddServerPage({ name: initial = '' }: { name?: string }) {
	const w = useCurrentWorkspace()
	const [typed, setTyped] = useState<string | undefined>(initial || undefined)
	const create = useMutation({
		// Note which servers already exist first: names are not unique, so only a
		// server that appears after this command counts as the one that called in.
		mutationFn: async (n: string) => {
			const before = await api<{ servers: Server[] }>(`/api/v1/workspaces/${w.id}/servers`)
			const code = await api<JoinCode>(`/api/v1/workspaces/${w.id}/servers/join-codes`, {
				method: 'POST',
				body: { name: n },
			})
			return { ...code, name: n, before: new Set(before.servers.map((s) => s.id)) }
		},
	})
	// While the command is showing, check every 3 s whether the server called in.
	const servers = useQuery({ ...serversQuery(w.id), refetchInterval: create.data ? 3_000 : false })
	// The drawing offers the next free name, apps-03 after apps-02, until one is typed.
	const taken = new Set((servers.data ?? []).map((s) => s.name))
	let n = 1
	while (taken.has(`apps-${String(n).padStart(2, '0')}`)) n++
	const name = typed ?? (servers.data ? `apps-${String(n).padStart(2, '0')}` : '')
	const valid = NAME.test(name)
	const made = create.data
	const joined = made ? servers.data?.find((s) => s.name === made.name && !made.before.has(s.id)) : undefined
	const admin = atLeast(w.role, 'admin')

	// v6 shows the command at once: one is made for the name shown, and a new one when
	// the name changes (after a pause in typing). Each is single use, for an hour.
	const { mutate, isPending } = create
	useEffect(() => {
		if (!admin || !valid || joined || isPending || made?.name === name) return
		const t = setTimeout(() => mutate(name), made ? 700 : 0)
		return () => clearTimeout(t)
	}, [admin, valid, joined, isPending, made, name, mutate])

	if (!admin)
		return (
			<div className="tracking-body">
				<h1 className="text-page font-title8 tracking-title8 max-page:text-page-s">Add a server</h1>
				<p className="mt-1.5 text-ink-2">An owner or admin of this workspace adds servers.</p>
			</div>
		)

	return (
		<div className="@container/page tracking-body">
			<header
				data-v7="title"
				className="mb-6.5 flex items-center justify-between gap-3 max-page:mb-5 max-page:grid max-page:flex-wrap max-page:gap-4.5"
			>
				<div className="min-w-0">
					<h1 className="text-page font-title8 tracking-title8 max-page:text-page-s">Add a server</h1>
					<p className="mt-1.5 text-ink-2">
						Any machine with Ubuntu or Debian and a public address. One command joins it.
					</p>
				</div>
				<StepsLine steps={['Name', 'Run the command', 'Connected']} at={joined ? 3 : made && valid ? 1 : 0} />
			</header>

			<div className="grid min-w-0 grid-cols-split10 items-start gap-5.5 @max-sec/page:grid-cols-1 max-page:gap-3.75">
				<div className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
					{joined && (
						<section
							role="status"
							className="grid justify-items-center rounded-card border border-line bg-surface px-5.5 py-8 text-center shadow-panel"
						>
							<Glyph name="okc" className="size-7 text-ok-ink" />
							<h2 className="mt-3 text-h2 font-panel tracking-panel">{joined.name} called in.</h2>
							<p className="mt-1 text-ink-2">It is ready for its first app.</p>
							<div className="mt-4 flex flex-wrap justify-center gap-2">
								<Go href={`/${w.id}/new/app?server=${joined.id}`} className={buttonVariants()}>
									<Glyph name="plus" />
									Add its first app
								</Go>
								<Go
									href={`/${w.id}/servers/${joined.name}`}
									className={buttonVariants({ variant: 'outline' })}
								>
									Open {joined.name}
								</Go>
							</div>
						</section>
					)}
					<Panel title={<Titled icon="server">Name</Titled>} label="Name" v7="join-name">
						<div className="px-5.5 pb-5 @max-dash-m/page:px-4">
							<label htmlFor="server-name" className="grid max-w-105 gap-1.5 text-more font-medium">
								Server name
								<Input
									id="server-name"
									value={name}
									disabled={!!joined}
									aria-invalid={!!name && !valid}
									aria-describedby="server-name-note"
									onChange={(e) => setTyped(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
									placeholder="apps-03"
									className="font-mono font-normal"
									autoComplete="off"
								/>
							</label>
							<p
								id="server-name-note"
								className={cn('mt-2 max-w-105 text-fine', name && !valid ? 'text-err-ink' : 'text-ink-3')}
							>
								Lowercase letters, numbers and hyphens, up to 31. The machine’s own hostname is not changed.
							</p>
							<FormError>{create.error?.message}</FormError>
						</div>
					</Panel>

					{made && !joined && (
						<Panel
							title={<Titled icon="terminal">Run this on it, as root</Titled>}
							label="Run this on it, as root"
							v7="join-run"
						>
							<div className="px-5.5 pb-5 @max-dash-m/page:px-4">
								<div className="flex h-12.5 min-w-0 items-center gap-3 rounded-xl bg-term pr-2 pl-3.5 text-term-ink">
									<code className="min-w-0 flex-1 truncate font-mono text-more" title={made.command}>
										{made.command}
									</code>
									<Button
										size="xs"
										variant="ghost"
										className="text-term-ink hover:bg-term-ink/10 hover:text-term-ink"
										onClick={() => copy(made.command)}
									>
										<Glyph name="copy" size="sm" />
										Copy
									</Button>
								</div>
								<p className="mt-2.5 text-fine text-ink-3">
									The code in it works once, until {when(made.expiresAt)}.
								</p>
								<div
									role="status"
									className="mt-4 flex items-center gap-3.5 rounded-10 bg-fill px-3.5 py-3 text-more"
								>
									<Glyph
										name={isPending ? 'spin' : 'info'}
										className={cn('shrink-0 text-ink-3', isPending && 'animate-spin')}
									/>
									<span className="min-w-0">
										<b className="block font-name">Copy the command and run it</b>
										<span className="text-fine text-ink-3">
											This page moves on by itself when the server calls in.
										</span>
									</span>
								</div>
							</div>
						</Panel>
					)}
				</div>

				<Panel title="Before you start" v7="join-need">
					<div className="px-5.5 pb-5 @max-dash-m/page:px-4">
						<Need icon="server" title="System">
							{SUPPORTED}
						</Need>
						<Need icon="globe" title="Public address">
							So visitors and Stackstead can reach it
						</Need>
						<Need icon="key" title="Root">
							To run the command once
						</Need>
						<h2 className="mt-6 text-h2 font-panel tracking-panel">What the command does</h2>
						<ol className="mt-3 grid list-decimal gap-1.75 pl-5 text-more text-ink-2">
							<li>Checks the system</li>
							<li>Installs Stackstead’s helper</li>
							<li>Calls in here by itself</li>
						</ol>
					</div>
				</Panel>
			</div>
		</div>
	)
}

/** A panel's heading with its icon (redesign/v10 block10). */
function Titled({ icon, children }: { icon: GlyphName; children: ReactNode }) {
	return (
		<>
			<Glyph name={icon} className="text-brand" />
			{children}
		</>
	)
}

/** One thing needed first (redesign/v10 .need11). */
function Need({ icon, title, children }: { icon: GlyphName; title: string; children: ReactNode }) {
	return (
		<div className="flex items-start gap-3 border-b border-line py-3.5 text-more first:pt-0">
			<Glyph name={icon} className="mt-0.5 shrink-0 text-brand" />
			<span className="min-w-0">
				<b className="block font-name">{title}</b>
				<span className="text-fine text-ink-3">{children}</span>
			</span>
		</div>
	)
}
