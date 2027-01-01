// The GitHub app follows the control server (#1657): where GitHub sends the
// app's pushes, what GitHub won't let Stackstead change, using an app you
// already have, and linking that app's installations.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The app part of GET /workspaces/{ws}/github. */
export type GitHubApp = {
	slug: string
	owner: string
	hookChecked?: boolean
	hookUrl?: string
	hookIsHere?: boolean
	hookError?: string
	callbackUrl?: string
	callbackDone?: boolean
	appUrl?: string
	takenOver?: boolean
}

/** Your password, and a code when two-step sign-in is on, as the server asks again. */
function PasswordAgain({ id, onChange }: { id: string; onChange: (pw: string, code: string) => void }) {
	const twoStep = !!useMe().data?.user.totpEnabled
	const [pw, setPw] = useState('')
	const [code, setCode] = useState('')
	return (
		<>
			<Field>
				<FieldLabel htmlFor={`${id}-pw`}>Your password</FieldLabel>
				<Input
					className="h-9 bg-surface"
					id={`${id}-pw`}
					type="password"
					autoComplete="current-password"
					value={pw}
					onChange={(e) => {
						setPw(e.target.value)
						onChange(e.target.value, code)
					}}
				/>
			</Field>
			{twoStep && (
				<Field>
					<FieldLabel htmlFor={`${id}-code`}>Code from your app</FieldLabel>
					<Input
						className="h-9 bg-surface"
						id={`${id}-code`}
						inputMode="numeric"
						autoComplete="one-time-code"
						maxLength={6}
						value={code}
						onChange={(e) => {
							const c = e.target.value.replace(/\D/g, '')
							setCode(c)
							onChange(pw, c)
						}}
					/>
				</Field>
			)}
		</>
	)
}

/** A dialog that asks for the password again before it runs. */
function AskAgain({
	open,
	onOpenChange,
	title,
	desc,
	action,
	busy,
	error,
	ready = true,
	onRun,
	children,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	title: string
	desc: ReactNode
	action: string
	busy: boolean
	error?: string
	ready?: boolean
	onRun: (password: string, code: string) => void
	children?: ReactNode
}) {
	const twoStep = !!useMe().data?.user.totpEnabled
	const [auth, setAuth] = useState({ pw: '', code: '' })
	const can = ready && !!auth.pw && (!twoStep || auth.code.length === 6) && !busy
	// What was typed goes with the dialog: opened again, it asks again.
	useEffect(() => {
		if (!open) setAuth({ pw: '', code: '' })
	}, [open])
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent icon="github">
				<DialogHeader>
					<DialogTitle>{title}</DialogTitle>
					<DialogDescription>{desc}</DialogDescription>
				</DialogHeader>
				<form
					onSubmit={(e) => {
						e.preventDefault()
						if (can) onRun(auth.pw, auth.code)
					}}
				>
					<FieldGroup>
						{children}
						<PasswordAgain id="gh-again" onChange={(pw, code) => setAuth({ pw, code })} />
					</FieldGroup>
					{error && (
						<div className="mt-3">
							<FormError>{error}</FormError>
						</div>
					)}
					<DialogFooter className="mt-4">
						<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
							Cancel
						</Button>
						<Button type="submit" disabled={!can}>
							{action}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

/** Where GitHub sends the app's pushes, and the steps only GitHub's page can do. */
export function AppHookNotes({ app, instanceAdmin }: { app: GitHubApp; instanceAdmin: boolean }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [pointing, setPointing] = useState(false)
	const refresh = () => qc.invalidateQueries({ queryKey: ['github', w.id] })
	const point = useMutation({
		mutationFn: (a: { password: string; code: string }) =>
			api<{ hookUrl: string }>('/api/v1/admin/github/hook/point', { method: 'POST', body: a }),
		onSuccess: async (r) => {
			setPointing(false)
			await refresh()
			toast.success(`GitHub now sends pushes to ${r.hookUrl}.`)
		},
	})
	const done = useMutation({
		mutationFn: () => api('/api/v1/admin/github/callback-done', { method: 'POST', body: {} }),
		onSuccess: refresh,
	})
	const notes: ReactNode[] = []
	if (app.hookError) {
		notes.push(
			<p key="err" className="text-note">
				<StateWord tone="err">{app.hookError}</StateWord>
			</p>,
		)
	} else if (!app.hookChecked) {
		notes.push(
			<p key="checking" className="text-note text-ink-3">
				Checking where GitHub sends pushes…
			</p>,
		)
	} else if (!app.hookUrl) {
		notes.push(
			<p key="active" className="text-note">
				GitHub has no webhook address for this app. On the app's page on GitHub, under Webhook, tick Active,
				then choose Send pushes here.
			</p>,
		)
	} else if (!app.hookIsHere) {
		notes.push(
			<p key="elsewhere" className="text-note">
				GitHub sends this app's pushes to <span className="font-mono">{app.hookUrl}</span>, not to this
				control server. If this control server replaces that one, choose Send pushes here.
			</p>,
		)
	}
	const needsPoint = !app.hookError && app.hookChecked && !app.hookIsHere
	if (instanceAdmin && !app.callbackDone && app.callbackUrl) {
		notes.push(
			<p key="callback" className="text-note">
				Before installing this app on more repositories, set its Callback URL on GitHub to{' '}
				<span className="font-mono break-all">{app.callbackUrl}</span>.{' '}
				{app.appUrl && (
					<a className="underline" href={app.appUrl} target="_blank" rel="noopener noreferrer">
						Open the app on GitHub
					</a>
				)}
			</p>,
		)
	}
	if (notes.length === 0) return null
	return (
		<div className="mt-3 grid gap-2">
			{notes}
			{instanceAdmin && (needsPoint || !app.callbackDone) && (
				<div className="flex flex-wrap gap-2">
					{needsPoint && (
						<Button size="sm" onClick={() => setPointing(true)}>
							Send pushes here
						</Button>
					)}
					{!app.callbackDone && (
						<Button size="sm" variant="ghost" disabled={done.isPending} onClick={() => done.mutate()}>
							Done
						</Button>
					)}
				</div>
			)}
			<AskAgain
				open={pointing}
				onOpenChange={setPointing}
				title="Send pushes here?"
				desc={`GitHub will send the app ${app.slug}'s pushes to this control server. If another control server still uses the app, its pushes stop.`}
				action={point.isPending ? 'Telling GitHub…' : 'Send pushes here'}
				busy={point.isPending}
				error={point.error?.message}
				onRun={(password, code) => point.mutate({ password, code })}
			/>
		</div>
	)
}

/** Use an app you already have: for a control server whose database was lost. */
export function TakeOverDialog({
	open,
	onOpenChange,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [f, setF] = useState({ appId: '', clientId: '', privateKey: '', clientSecret: '' })
	const take = useMutation({
		mutationFn: (a: { password: string; code: string }) =>
			api<{ slug: string }>('/api/v1/admin/github/take-over', {
				method: 'POST',
				body: { ...f, appId: Number(f.appId), ...a },
			}),
		onSuccess: async (r) => {
			onOpenChange(false)
			await qc.invalidateQueries({ queryKey: ['github', w.id] })
			toast.success(`This control server now uses the app ${r.slug}.`)
		},
	})
	const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value })
	const ready =
		/^\d+$/.test(f.appId.trim()) && !!f.clientId.trim() && !!f.privateKey.trim() && !!f.clientSecret.trim()
	return (
		<AskAgain
			open={open}
			onOpenChange={onOpenChange}
			title="Use an app you already have"
			desc={
				<>
					On the app's page on GitHub (Settings, Developer settings, GitHub Apps): copy its App ID and Client
					ID, generate a new private key and a new client secret, and make sure Webhook is Active. GitHub
					never shows the old ones again. The app's pushes then come here.
				</>
			}
			action={take.isPending ? 'Checking with GitHub…' : 'Use this app'}
			busy={take.isPending}
			ready={ready}
			error={take.error?.message}
			onRun={(password, code) => take.mutate({ password, code })}
		>
			<Field>
				<FieldLabel htmlFor="gh-take-id">App ID</FieldLabel>
				<Input
					className="h-9 bg-surface"
					id="gh-take-id"
					{...noAutofill}
					inputMode="numeric"
					value={f.appId}
					onChange={set('appId')}
				/>
			</Field>
			<Field>
				<FieldLabel htmlFor="gh-take-client">Client ID</FieldLabel>
				<Input
					className="h-9 bg-surface"
					id="gh-take-client"
					{...noAutofill}
					value={f.clientId}
					onChange={set('clientId')}
				/>
			</Field>
			<Field>
				<FieldLabel htmlFor="gh-take-key">Private key (the whole .pem file)</FieldLabel>
				<Textarea
					className="bg-surface font-mono text-note"
					id="gh-take-key"
					{...noAutofill}
					rows={4}
					value={f.privateKey}
					onChange={set('privateKey')}
				/>
			</Field>
			<Field>
				<FieldLabel htmlFor="gh-take-secret">Client secret</FieldLabel>
				<SecretInput
					className="h-9 bg-surface"
					id="gh-take-secret"
					value={f.clientSecret}
					onChange={set('clientSecret')}
				/>
			</Field>
		</AskAgain>
	)
}

type TakenOverInstallation = {
	installationId: number
	account: string
	accountType: string
	onOwner: boolean
	linkedHere: boolean
	linkedElsewhere: boolean
}

/** The taken-over app's installations: the workspace owner links them here. */
export function TakenOverInstallations() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const owner = atLeast(w.role, 'owner')
	const list = useQuery({
		queryKey: ['github', w.id, 'taken-over'],
		queryFn: () =>
			api<{ installations: TakenOverInstallation[] }>(`/api/v1/workspaces/${w.id}/github/taken-over`),
	})
	const link = useMutation({
		mutationFn: (installationId: number) =>
			api<{ account: string }>(`/api/v1/workspaces/${w.id}/github/taken-over/link`, {
				method: 'POST',
				body: { installationId },
			}),
		onSuccess: async (r) => {
			await qc.invalidateQueries({ queryKey: ['github', w.id] })
			toast.success(`Linked ${r.account}.`)
		},
	})
	const rows = (list.data?.installations ?? []).filter((i) => !i.linkedHere)
	if (rows.length === 0) return null
	return (
		<div className="mt-4">
			<p className="mb-2 text-note text-ink-3">
				Already installed on GitHub, from before this control server:
			</p>
			<ul className="divide-y divide-line border-y border-line">
				{rows.map((i) => (
					<li
						key={i.installationId}
						className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2.5 text-ui"
					>
						<span className="min-w-0 break-words">
							<span className="font-medium">{i.account}</span>{' '}
							<span className="text-ink-3">
								{i.accountType === 'Organization' ? 'organisation' : 'account'}
							</span>
						</span>
						{!i.onOwner ? (
							<span className="text-note text-ink-3">Installed on another account: not linked</span>
						) : i.linkedElsewhere ? (
							<span className="text-note text-ink-3">In another workspace</span>
						) : owner ? (
							<Button
								size="sm"
								variant="outline"
								disabled={link.isPending}
								onClick={() => link.mutate(i.installationId)}
							>
								Link to this workspace
							</Button>
						) : (
							<span className="text-note text-ink-3">The workspace owner can link it</span>
						)}
					</li>
				))}
			</ul>
			<FormError>{link.error?.message}</FormError>
		</div>
	)
}
