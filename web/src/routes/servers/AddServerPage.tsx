// Add a server, a page (redesign/v6 views/servers.js VIEWS.joinServer): name
// it; the command to run on it as root shows at once (single use, for an hour;
// a new one when the name changes); the page waits
// for it to call in, then opens the way on: what was decided for it and what
// fits on it (coming soon), Add its first app, and Open it. ?name= pre-fills
// the name, for a new command for a server that never called in.
import { useMutation, useQuery } from '@tanstack/react-query'
import { CheckCircle2Icon, CopyIcon, InfoIcon, LoaderCircleIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { JoinCode, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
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
			<div className="mx-auto max-w-180 py-3">
				<h1 className="text-title font-semibold tracking-tight">Add a server</h1>
				<p className="mt-1.5 text-ink-2">An owner or admin of this workspace adds servers.</p>
			</div>
		)

	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Add a server</h1>
				<p className="mt-1.5 text-ink-2">
					Any machine with Ubuntu or Debian and a public address. One command joins it.
				</p>
			</header>

			<div className="mt-8 grid max-w-180 grid-cols-1 gap-10">
				<Section title="Name it, and what it will do">
					<div className="flex flex-wrap items-center gap-3">
						<Input
							aria-label="Server name"
							value={name}
							disabled={!!joined}
							onChange={(e) => setTyped(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
							placeholder="apps-03"
							className="h-9 w-50 font-mono"
							autoComplete="off"
						/>
						<span className="pointer-events-none flex items-center gap-2 opacity-70" aria-disabled="true">
							<Seg
								small
								label="What it will do"
								value="apps"
								options={[
									['apps', 'Run apps and build them'],
									['run', 'Run apps only'],
									['build', 'Builds only'],
								]}
								onChange={() => {}}
							/>
							<Tag>Coming soon</Tag>
						</span>
					</div>
					<p className={cn('mt-2 text-note', name && !valid ? 'text-err-ink' : 'text-ink-3')}>
						{name && !valid
							? 'A name is lowercase letters, numbers and hyphens, up to 31. The machine’s own hostname is not changed.'
							: 'Not sure? Keep the usual choice. Once Stackstead sees how big the machine is, it says if another would suit it better.'}
					</p>
					<FormError>{create.error?.message}</FormError>
				</Section>

				{made && (
					<Section title="Run this on it, as root">
						<div className="flex h-12.5 min-w-0 items-center gap-3 rounded-xl bg-term pr-2 pl-3.5 text-term-ink">
							<code className="min-w-0 flex-1 overflow-x-auto font-mono text-more whitespace-pre">
								{made.command}
							</code>
							<Button
								size="xs"
								variant="ghost"
								className="text-term-ink hover:bg-term-ink/10 hover:text-term-ink"
								onClick={() => copy(made.command)}
							>
								<CopyIcon data-icon="inline-start" />
								Copy
							</Button>
						</div>
						<p className="mt-2 text-note text-ink-3">
							The code in it works once, until{' '}
							{new Date(made.expiresAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}. It
							checks the system and installs Stackstead’s helper, then the server calls in by itself.
							Supported: {SUPPORTED}.
						</p>
						<p className="mt-4 text-note" aria-live="polite">
							{joined ? (
								<span className="inline-flex items-center gap-2 font-medium text-ok-ink">
									<CheckCircle2Icon className="size-4" aria-hidden="true" />
									{made.name} called in.
								</span>
							) : (
								<span className="inline-flex items-center gap-1.5 text-ink-3">
									{isPending ? (
										<LoaderCircleIcon className="size-3.5 animate-spin" aria-hidden="true" />
									) : (
										<InfoIcon className="size-3.5" aria-hidden="true" />
									)}
									Copy the command; this page moves on by itself when the server calls in.
								</span>
							)}
						</p>
					</Section>
				)}

				{joined && (
					<>
						<Section title="Decided for it">
							<p className="flex flex-wrap items-center gap-2 text-ink-3 opacity-70">
								Builds here, security updates by themselves, the firewall on: each chosen from its size, and
								changed later in its Settings. <Tag>Coming soon</Tag>
							</p>
						</Section>
						<Section title="What fits on it">
							<p className="flex flex-wrap items-center gap-2 text-ink-3 opacity-70">
								Which of your apps would fit, with room to spare. <Tag>Coming soon</Tag>
							</p>
							<div className="mt-4 flex flex-wrap gap-2">
								<Go href={`/${w.id}/new/app`} className={buttonVariants()}>
									Add its first app
								</Go>
								<Go href={`/${w.id}/servers/${joined.name}`} className={buttonVariants({ variant: 'ghost' })}>
									Open {joined.name}
								</Go>
							</div>
						</Section>
					</>
				)}
			</div>
		</div>
	)
}
