// Where GitHub sends people back to (/github?step=...): after the app was
// created, after an account was added or asked for, or when it failed, in
// the control server's own words. Each says what happened and leads back to
// Settings, GitHub in the right workspace. Words are never taken from the
// address (anyone can make a link): a failure's reason is fetched by its
// reference, and only the person it happened to can read it.
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { api } from '@/api/client'
import { useMe } from '@/auth/session'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { buttonVariants } from '@/components/ui/button'

/** What GitHub's return says. */
export type GitHubReturn = { step?: string; ws?: string; ref?: string }

const SAID: Record<string, [title: string, text: string]> = {
	created: [
		'GitHub is connected',
		'The GitHub app was created for this control server. Now add the accounts and organisations whose code your services build.',
	],
	installed: [
		'The account was added',
		"GitHub can now share its repositories with this workspace. Choose a repository in a service's Source settings.",
	],
	requested: [
		'Waiting for an owner on GitHub',
		'GitHub asked an owner of the organisation to approve the app. Once they do, the account shows here by itself.',
	],
}

/** The page GitHub returns to. */
export function GitHubLanding({ step, ws, ref }: GitHubReturn) {
	const me = useMe()
	const reason = useQuery({
		queryKey: ['github', 'failure', ref],
		queryFn: () => api<{ message: string }>(`/api/v1/github/failures/${encodeURIComponent(ref ?? '')}`),
		enabled: step === 'failed' && Boolean(ref),
		retry: false,
	})
	const target = ws ?? me.data?.workspaces[0]?.id
	const [title, text] = SAID[step ?? ''] ?? [
		'Connecting GitHub did not finish',
		reason.data?.message ?? 'Try again from Settings, GitHub.',
	]
	return (
		<div className="mx-auto max-w-270 px-4 py-3">
			<div className="mx-auto max-w-xl py-6">
				<h1 className="mb-7 text-title font-semibold tracking-tight">GitHub</h1>
				<Alert variant={SAID[step ?? ''] ? 'default' : 'destructive'}>
					<AlertTitle>{title}</AlertTitle>
					<AlertDescription>{text}</AlertDescription>
				</Alert>
				{target && (
					<Link
						to="/w/$ws/settings/$section"
						params={{ ws: target, section: 'github' }}
						className={`mt-3 ${buttonVariants({ size: 'sm' })}`}
					>
						Back to Settings, GitHub
					</Link>
				)}
			</div>
		</div>
	)
}
