// First-time setup: the person who installed the control server opens the
// one-time link the installer printed (/setup?token=...) and creates the
// first account and workspace.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import { AuthLayout, AuthNote, FormError, MIN_PASSWORD, Notice, PasswordHint } from '@/auth/layout'
import { meQuery, setupStatusQuery } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Loading } from '@/routes/auth/Loading'

/** Prints the setup link again (the installer's settings must be loaded first). */
export const SETUP_LINK_COMMAND =
	"sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain setup-link'"

type SetupInput = { token: string; email: string; password: string; workspaceName: string }

/** The setup screen. token comes from the link's ?token=. */
export function SetupPage({ token }: { token?: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const status = useQuery(setupStatusQuery)
	const [ws, setWs] = useState('')
	const [email, setEmail] = useState('')
	const [pw, setPw] = useState('')
	const setup = useMutation({
		mutationFn: (body: SetupInput) => api('/api/v1/setup', { method: 'POST', body }),
		onSuccess: async () => {
			qc.setQueryData(setupStatusQuery.queryKey, { needed: false })
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success(`Your account is ready. Welcome to ${PRODUCT_NAME}.`)
			navigate({ to: '/' })
		},
		onError: (err) => {
			if (err instanceof ApiError && err.code === 'setup_done')
				qc.setQueryData(setupStatusQuery.queryKey, { needed: false })
		},
	})

	if (status.isPending) return <Loading />
	if (status.data && !status.data.needed)
		return (
			<AuthLayout title="Setup is already done">
				<Notice
					title="This setup link was already used"
					text="First-time setup only happens once. Sign in with the account that was created."
					action={
						<Button nativeButton={false} render={<Link to="/signin" />}>
							Sign in
						</Button>
					}
				/>
			</AuthLayout>
		)
	if (!token)
		return (
			<AuthLayout title={`Set up ${PRODUCT_NAME}`}>
				<Notice
					title="Open the full setup link"
					text="The installer printed a link that ends in ?token=…. Open that link: this page cannot finish setup without it."
				/>
			</AuthLayout>
		)

	const ok = ws.trim() !== '' && email.includes('@') && pw.length >= MIN_PASSWORD
	return (
		<AuthLayout
			title={`Set up ${PRODUCT_NAME}`}
			desc="You are the first person here. Create the admin account and your first workspace."
			footer={
				<>
					This link works once. If you lose it, print it again on the control server:
					<code className="mt-1 block font-mono text-tag break-all text-ink select-all">
						{SETUP_LINK_COMMAND}
					</code>
				</>
			}
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) setup.mutate({ token, email: email.trim(), password: pw, workspaceName: ws.trim() })
				}}
			>
				<FieldGroup className="gap-3.5">
					<AuthNote tone="info">
						Opened from the link the installer printed. It works once; after that, this page is closed for
						good.
					</AuthNote>
					<Field>
						<FieldLabel htmlFor="ws">Workspace name</FieldLabel>
						<Input
							className="h-9 bg-surface"
							id="ws"
							value={ws}
							onChange={(e) => setWs(e.target.value)}
							placeholder="Harbour & Pine Studio"
							autoFocus
						/>
						<FieldDescription>
							Your team or company. You can add workspaces for clients later.
						</FieldDescription>
					</Field>
					<Field>
						<FieldLabel htmlFor="email">Your email</FieldLabel>
						<Input
							className="h-9 bg-surface"
							id="email"
							type="email"
							autoComplete="email"
							value={email}
							onChange={(e) => setEmail(e.target.value)}
							placeholder="you@example.com"
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="pw">Password</FieldLabel>
						<Input
							className="h-9 bg-surface"
							id="pw"
							type="password"
							autoComplete="new-password"
							value={pw}
							onChange={(e) => setPw(e.target.value)}
						/>
						<FieldDescription>
							<PasswordHint value={pw} />
						</FieldDescription>
					</Field>
					<FormError>{setup.error?.message}</FormError>
					<Button type="submit" size="lg" disabled={!ok || setup.isPending} className="h-9.5 w-full">
						{setup.isPending && <Spinner data-icon="inline-start" />}
						Create and sign in
					</Button>
					<p className="text-note text-ink-3">
						You become the instance admin and the workspace owner. Next, Home walks you through adding a
						server and your first app.
					</p>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}
