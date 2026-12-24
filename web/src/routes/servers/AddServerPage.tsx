// Add a server (redesign/v10-refresh refresh.js VIEWS.joinServer): its name, the command to run on it as
// root, which shows at once (single use, for an hour; a new one when the name changes), and beside it
// how far you are, what is needed first and what the command does. The page waits for it to call in,
// then opens the way on: Add its first app, and Open it. ?name= pre-fills the name, for a new command
// for a server that never called in. What a server will do (apps, builds) is chosen in its Settings:
// the drawing's roles are not part of joining.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { JoinCode, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { FactRows } from '@/components/fact-rows'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { size } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The systems the install script accepts (internal/install). */
export const SUPPORTED = 'Ubuntu 26.04 or 24.04, Debian 13 or 12'

const NAME = /^[a-z0-9][a-z0-9-]{0,30}$/

const STEPS = ['Name it', 'Run the command', 'Connected']
const H2 = 'text-lg font-panel tracking-total'
const FOOT = 'mt-6 flex flex-wrap items-center justify-end gap-2.75 border-t border-line pt-5'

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
	const at = joined ? STEPS.length : made && valid ? 1 : 0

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
			<Go
				href={`/${w.id}/servers`}
				className="inline-flex items-center gap-1 font-medium text-brand hover:underline"
			>
				<Glyph name="left" size="sm" />
				All servers
			</Go>
			<h1 data-match="join-title" className="mt-4 mb-6 text-page font-hello tracking-title8">
				Add a server
			</h1>
			<div className="grid min-w-0 grid-cols-machine items-start gap-4.75 @max-host-m/page:grid-cols-1">
				<Panel label="Add a server" match="join-main" className="p-join wrap-anywhere">
					{joined ? (
						<div role="status">
							<h2 className={H2}>{joined.name} called in.</h2>
							<p className="mt-2 mb-5 leading-start text-ink-2">It is ready for its first app.</p>
							<FactRows
								strong
								rows={[
									['Machine', joined.cpuCount ? size(joined) : 'Its helper says in a moment'],
									...(joined.os
										? ([['System', `${joined.os} ${joined.osVersion}`]] as [string, string][])
										: []),
								]}
							/>
							<footer className={FOOT}>
								<Go
									href={`/${w.id}/servers/${joined.name}`}
									className={buttonVariants({ variant: 'outline' })}
								>
									Open {joined.name}
								</Go>
								<Go href={`/${w.id}/new/app?server=${joined.id}`} className={buttonVariants()}>
									<Glyph name="plus" />
									Add its first app
								</Go>
							</footer>
						</div>
					) : (
						<>
							<h2 className={H2}>Server details</h2>
							<p className="mt-2 mb-5 leading-start text-ink-2">
								Any machine with Ubuntu or Debian and a public address. One command joins it.
							</p>
							<label htmlFor="server-name" className="grid max-w-115 gap-2 font-badge-s">
								Server name
								<Input
									id="server-name"
									value={name}
									aria-invalid={!!name && !valid}
									aria-describedby="server-name-note"
									onChange={(e) => setTyped(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
									placeholder="apps-03"
									className="h-9.5 font-row"
									autoComplete="off"
								/>
							</label>
							<p
								id="server-name-note"
								className={cn('mt-2 max-w-115 text-fine', name && !valid ? 'text-err-ink' : 'text-ink-3')}
							>
								Lowercase letters, numbers and hyphens, up to 31. The machine’s own hostname is not changed.
							</p>
							<FormError>{create.error?.message}</FormError>
							{made && (
								<section aria-label="Run this on it, as root">
									<h3 className="mt-4.75 mb-2.75 text-sec font-panel">Run this on it, as root</h3>
									<div className="flex items-start gap-3 rounded-10 bg-term p-3.75 text-term-ink">
										<code className="min-w-0 flex-1 font-mono text-more leading-term wrap-anywhere">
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
								</section>
							)}
							{made && (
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
							)}
						</>
					)}
				</Panel>
				<aside className="min-w-0">
					<Panel label="Connection progress" match="join-steps" className="p-join">
						<h2 className="mb-4.5 text-h2 font-panel tracking-panel">Connection progress</h2>
						<ol aria-label="Progress" className="m-0 list-none p-0">
							{STEPS.map((t, i) => (
								<li
									key={t}
									aria-current={i === at ? 'step' : undefined}
									data-match="join-step"
									className={cn('flex items-center gap-2.75 py-2.5', i === at ? 'text-brand' : 'text-ink-2')}
								>
									<b
										className={cn(
											'grid size-7 shrink-0 place-items-center rounded-half text-more font-semibold',
											i < at ? 'bg-ok-soft text-ok-ink' : i === at ? 'bg-brand text-brand-ink' : 'bg-fill',
										)}
									>
										{i < at ? <Glyph name="check" size="sm" /> : i + 1}
									</b>
									{t}
									{i < at && <span className="sr-only"> (done)</span>}
								</li>
							))}
						</ol>
					</Panel>
					<div data-match="join-hint" className="min-w-0 p-join">
						<Glyph name="shield" className="text-brand" />
						<h3 className="mt-4.75 mb-2.75 text-sec font-panel">Before you start</h3>
						<ul className="m-0 grid list-none gap-1.75 p-0 leading-start text-ink-2">
							<li>{SUPPORTED}.</li>
							<li>A public address, so visitors and Stackstead can reach it.</li>
							<li>Root on it, to run the command once.</li>
						</ul>
						<h3 className="mt-4.75 mb-2.75 text-sec font-panel">What gets installed</h3>
						<p className="leading-start text-ink-2">
							Stackstead’s helper and web proxy, and Docker if it is missing. The command checks the system
							first, and the server calls in by itself.
						</p>
					</div>
				</aside>
			</div>
		</div>
	)
}
