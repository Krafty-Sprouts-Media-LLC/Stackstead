// Move production (#1351, owner 2026-12-04): the bare address follows the
// copy marked production, so moving the mark first lists what moves (each
// part's address, the DNS records Stackstead makes and removes, the sslip.io
// certificates new addresses need, and own domains that reach the app
// through a moving address) and waits for "Move production", which carries
// the list's hash back: when anything changed since, the server refuses it
// and the list is read again.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import type { Project } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Choice } from '@/components/form'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useCurrentWorkspace } from '@/workspace'

export type ProductionMove = {
	from: { id: string; name: string }
	to: { id: string; name: string }
	addresses: { part: string; copy: string; from: string; to: string }[]
	records: { change: 'make' | 'remove'; host: string; ip?: string }[]
	certificates: string[]
	ownDomains: { host: string; via: string; fix: string }[]
	sameServer: boolean
	hash: string
}

const moveQuery = (ws: string, project: string, to: string) => ({
	queryKey: ['projects', ws, project, 'production-move', to],
	queryFn: () =>
		api<ProductionMove>(
			`/api/v1/workspaces/${ws}/projects/${project}/production-move?to=${encodeURIComponent(to)}`,
		),
	enabled: to !== '',
	staleTime: 0,
})

/** The side panel: which copy becomes production, what moves, and the button. */
export function MoveProductionSheet({
	p,
	open,
	current,
	copies,
	onClose,
}: {
	p: Project
	open: boolean
	current: string | null
	copies: { id: string; name: string }[]
	onClose: () => void
}) {
	const others = copies.filter((c) => c.id !== current)
	return (
		<Sheet open={open} onOpenChange={(o) => !o && onClose()}>
			<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
				<SheetHeader>
					<SheetTitle>Move production</SheetTitle>
				</SheetHeader>
				<div className="px-4 pb-6">{open && <MoveForm p={p} others={others} onDone={onClose} />}</div>
			</SheetContent>
		</Sheet>
	)
}

function MoveForm({
	p,
	others,
	onDone,
}: {
	p: Project
	others: { id: string; name: string }[]
	onDone: () => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [to, setTo] = useState(others.length === 1 ? others[0].id : '')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const q = useQuery(moveQuery(w.id, p.id, to))
	const plan = q.data
	async function move() {
		if (!plan) return
		setBusy(true)
		setError('')
		try {
			await api(`/api/v1/workspaces/${w.id}/projects/${p.id}/production-move`, {
				method: 'POST',
				body: { environmentId: plan.to.id, hash: plan.hash },
			})
			await qc.invalidateQueries({ queryKey: ['notifications', w.id] })
			await qc.invalidateQueries({ queryKey: ['projects', w.id] })
			toast.success(`Production is now ${plan.to.name}`, { description: 'Its addresses move now.' })
			onDone()
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e))
			// The list may have changed: read it again before another try.
			await q.refetch()
		} finally {
			setBusy(false)
		}
	}
	if (others.length === 0) return <p className="text-ink-2">This app has no other copy to make production.</p>
	return (
		<div className="flex flex-col gap-5">
			<Choice
				label="Make production"
				value={to}
				onChange={(v) => setTo(String(v))}
				options={[
					...(others.length > 1 ? [['', 'Choose a copy'] as [string, string]] : []),
					...others.map((c) => [c.id, c.name] as [string, string]),
				]}
			/>
			{to !== '' && q.isLoading && <p className="text-ink-3">Working out what moves…</p>}
			{q.isError && <FormError>Couldn’t work out what would move. Nothing changed.</FormError>}
			{plan && <MoveList plan={plan} />}
			<FormError>{error}</FormError>
			<div className="flex gap-2">
				<Button onClick={() => void move()} disabled={!plan || busy || q.isFetching}>
					Move production
				</Button>
				<Button variant="ghost" onClick={onDone}>
					Cancel
				</Button>
			</div>
		</div>
	)
}

function Group({ title, children }: { title: string; children: ReactNode }) {
	return (
		<section aria-label={title} className="flex flex-col gap-1.5">
			<h3 className="text-note font-medium text-ink-2">{title}</h3>
			{children}
		</section>
	)
}

/** What moves, as the server worked it out. */
export function MoveList({ plan }: { plan: ProductionMove }) {
	return (
		<div className="flex flex-col gap-4">
			<Group title="Addresses">
				{plan.addresses.length === 0 ? (
					<p className="text-ink-3">No part of either copy has an address.</p>
				) : (
					<ul className="flex flex-col gap-1">
						{plan.addresses.map((a) => (
							<li key={`${a.copy}-${a.part}`}>
								{a.copy}’s {a.part}: <span className="font-mono text-more">{a.from}</span> →{' '}
								<span className="font-mono text-more">{a.to}</span>
							</li>
						))}
					</ul>
				)}
			</Group>
			{plan.records.length > 0 ? (
				<Group title="DNS records">
					<ul className="flex flex-col gap-1">
						{plan.records.map((r) => (
							<li key={`${r.change}-${r.host}`}>
								{r.change === 'make' ? 'Stackstead points ' : 'Stackstead removes '}
								<span className="font-mono text-more">{r.host}</span>
								{r.change === 'make' && r.ip ? ` at ${r.ip}` : ''}
							</li>
						))}
					</ul>
				</Group>
			) : (
				plan.sameServer && (
					<Group title="DNS records">
						<p className="text-ink-2">No DNS change: both copies are on the same server.</p>
					</Group>
				)
			)}
			{plan.certificates.length > 0 && (
				<Group title="Certificates">
					<p className="text-ink-2">
						Certificate pending for up to a few minutes, longer if sslip.io’s shared limit is used up:
					</p>
					<ul className="flex flex-col gap-1">
						{plan.certificates.map((c) => (
							<li key={c} className="font-mono text-more">
								{c}
							</li>
						))}
					</ul>
				</Group>
			)}
			{plan.ownDomains.length > 0 && (
				<Group title="Your domains">
					<ul className="flex flex-col gap-1">
						{plan.ownDomains.map((d) => (
							<li key={d.host} className="text-warn-ink">
								{d.fix}
							</li>
						))}
					</ul>
				</Group>
			)}
			<p className="text-note text-ink-3">
				Each part’s PUBLIC_URL and STACKSTEAD_URL_ values follow at its next deploy.
			</p>
		</div>
	)
}
