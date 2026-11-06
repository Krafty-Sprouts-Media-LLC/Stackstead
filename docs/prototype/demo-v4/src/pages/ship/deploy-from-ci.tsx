// Deploy from your own CI (issue #32): the service ID, one secret (the deploy
// webhook or a token scoped to this service), a ready step for any CI (GitHub
// Action, curl in GitHub Actions, or a shell step for GitLab, Jenkins and the
// rest) that deploys an exact image tag, and what CI sees back. The example is
// generic on purpose (ghcr.io/org/app); building from Git stays the main path. The call is the same deploy as the Deploy button and waits for
// the release command and health check.
import { CopyIcon, KeyRoundIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { Hint, Panel, SimpleTable, Status, type Tone } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { Field, Pick, Rows, Segmented } from './common'

export const CONTROL = 'https://control.harbourpine.example'

/** A stable, opaque service ID (what the API and the Action take). */
export function serviceId(s: Pick<Service, 'id'>): string {
	let a = 7
	let b = 3
	for (const c of s.id) {
		a = (a * 31 + c.charCodeAt(0)) >>> 0
		b = (b * 17 + c.charCodeAt(0) * 7) >>> 0
	}
	return `svc_${a.toString(36)}${b.toString(36)}`.slice(0, 16)
}

export const webhookUrl = (s: Pick<Service, 'id'>) => `${CONTROL}/hooks/deploy/${serviceId(s)}?t=`

function copy(text: string, what = 'Copied to clipboard.') {
	void navigator.clipboard?.writeText(text).catch(() => undefined)
	toast(what)
}

/** A dark code block with a copy button. */
function Code({ text, className }: { text: string; className?: string }) {
	return (
		<div className="relative min-w-0">
			<pre className={cn('scroll-thin overflow-auto rounded-md bg-zinc-950 p-3 pr-16 font-mono text-[12px] leading-5 text-zinc-200', className)}>{text}</pre>
			<Button size="xs" variant="secondary" className="absolute top-2 right-2" onClick={() => copy(text)}>
				<CopyIcon data-icon="inline-start" />
				Copy
			</Button>
		</div>
	)
}

/** The service ID row for Deploy behaviour. */
export function ServiceIdField({ s }: { s: Service }) {
	const id = serviceId(s)
	return (
		<Field label="Service ID" help="Identifies this service to the API, the CLI and the GitHub Action. It never changes, even if you rename the service.">
			<span className="inline-flex items-center gap-1">
				<span className="font-mono text-[13px]">{id}</span>
				<Button variant="ghost" size="icon-xs" aria-label="Copy service ID" onClick={() => copy(id, `Copied ${id}`)}>
					<CopyIcon />
				</Button>
			</span>
		</Field>
	)
}

const gh = (x: string) => `\${{ ${x} }}`

/** A neutral example image: the demo does not model any one project. */
const IMAGE = 'ghcr.io/org/app'

type Via = 'action' | 'curl' | 'shell'

/** A plain shell step for any CI: GitLab CI, Jenkins, Buildkite, a script. */
function shellStep(s: Service, auth: 'hook' | 'token'): string {
	const secret = auth === 'hook' ? 'STACKSTEAD_DEPLOY_HOOK' : 'STACKSTEAD_TOKEN'
	const target = auth === 'hook' ? [`  "$${secret}" \\`] : [`  ${CONTROL}/api/v1/services/${serviceId(s)}/deploy \\`, `  -H "Authorization: Bearer $${secret}" \\`]
	return [
		"# Run after your image is pushed. COMMIT_SHA is your CI's commit variable",
		'# (GitLab: $CI_COMMIT_SHA, Jenkins: $GIT_COMMIT, GitHub: $GITHUB_SHA).',
		`IMAGE="${IMAGE}:$COMMIT_SHA"`,
		'',
		'curl --fail-with-body -sS --max-time 900 -X POST \\',
		...target,
		'  -H "Content-Type: application/json" \\',
		'  -d "{\\"image\\": \\"$IMAGE\\", \\"wait\\": true}"',
		'',
		`# Or with the CLI (reads ${secret} from the environment):`,
		`# stackstead deploy ${serviceId(s)} --image "$IMAGE" --wait`,
	].join('\n')
}

function workflow(s: Service, auth: 'hook' | 'token', via: Via): string {
	if (via === 'shell') return shellStep(s, auth)
	const image = IMAGE
	const tag = `${image}:${gh('github.sha')}`
	const secret = auth === 'hook' ? 'STACKSTEAD_DEPLOY_HOOK' : 'STACKSTEAD_TOKEN'
	const head = `name: Build and deploy
on:
  push:
    branches: [main]

jobs:
  build-and-deploy:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      packages: write
    steps:
      - uses: actions/checkout@v4

      - uses: docker/login-action@v3
        with:
          registry: ghcr.io
          username: ${gh('github.actor')}
          password: ${gh('secrets.GITHUB_TOKEN')}

      - uses: docker/build-push-action@v6
        with:
          push: true
          tags: ${tag}

      # No migration step: migrations run as the service's release command.

      - name: Deploy to Stackstead
`
	if (via === 'action')
		return (
			head +
			(auth === 'hook'
				? `        uses: stackstead/deploy-action@v1
        with:
          webhook: ${gh(`secrets.${secret}`)}
          image: ${tag}`
				: `        uses: stackstead/deploy-action@v1
        with:
          server: ${CONTROL}
          service: ${serviceId(s)}
          image: ${tag}
          token: ${gh(`secrets.${secret}`)}`)
		)
	return (
		head +
		`        env:
          ${secret}: ${gh(`secrets.${secret}`)}
        run: |
` +
		(auth === 'hook'
			? `          curl --fail-with-body -sS --max-time 900 -X POST "$${secret}" \\
            -H "Content-Type: application/json" \\
            -d '{"image": "${image}:${gh('github.sha')}", "wait": true}'`
			: `          curl --fail-with-body -sS --max-time 900 -X POST \\
            ${CONTROL}/api/v1/services/${serviceId(s)}/deploy \\
            -H "Authorization: Bearer $${secret}" \\
            -H "Content-Type: application/json" \\
            -d '{"image": "${image}:${gh('github.sha')}", "wait": true}'`)
	)
}

const OUTCOMES: [Tone, string, string, string][] = [
	['ok', 'Live and healthy', 'Passes (exit 0)', 'The new image serves traffic.'],
	['err', 'Release command failed', 'Fails (exit 1)', 'Not deployed. The previous version keeps serving.'],
	['err', 'Health check failed', 'Fails (exit 1)', 'Traffic never switched. The new version is stopped.'],
	['warn', 'Still running after 15 min', 'Fails (exit 1)', 'The deploy carries on. Follow it under Deployments.'],
	['err', 'Image not found or no access', 'Fails (exit 1)', 'Check the tag and the registry credentials under Integrations.'],
]

/** The "Deploy from your CI" panel. */
export function DeployFromCi({ s }: { s: Service }) {
	const { pending, update } = useApp()
	const [auth, setAuth] = useState<'hook' | 'token'>('token')
	const [via, setVia] = useState<Via>('action')
	const [tokenOpen, setTokenOpen] = useState(false)
	const lar = s.type === 'laravel'
	const git = s.source?.type === 'git'
	const release = pending.find((p) => p.svc === s.id && p.field === 'Release command')?.to ?? (lar ? 'php artisan migrate --force' : '')
	const secret = auth === 'hook' ? 'STACKSTEAD_DEPLOY_HOOK' : 'STACKSTEAD_TOKEN'
	const image = IMAGE
	const goRelease = () => document.getElementById('set-source')?.scrollIntoView({ behavior: 'smooth', block: 'start' })

	const pass = [
		`Deploying ${image}:8c41f0e to ${s.name}`,
		'  pulled image ........... ok (12 s)',
		`  release command ........ ${release ? 'ok (4 s)' : 'skipped, none set'}`,
		'  health check ........... ok (2 of 2)',
		'Live. Deployment d-1051 took 41 s.',
	].join('\n')
	const fail = [
		`Deploying ${image}:9a7e2c1 to ${s.name}`,
		'  pulled image ........... ok (11 s)',
		...(release
			? ['  release command ........ failed (exit 1)', `    ${release}`, "    SQLSTATE[42S21]: Duplicate column name 'reminder_at'"]
			: ['  release command ........ skipped, none set', '  health check ........... failed (timed out after 60 s)']),
		'Not deployed. The previous version is still serving.',
		'Error: deploy failed',
	].join('\n')

	return (
		<Panel id="set-ci" title="Deploy from your CI" hint="For teams that build their images somewhere else. Push the image to any registry, then ask Stackstead to deploy that exact tag.">
			<Rows>
				<Field label="When to use this" help="Most services do not need it.">
					<p className="text-[13px]">
						The main path is <b>Build from Git</b>: push to your branch and Stackstead builds and deploys, with no CI setup. Use a deploy trigger only when another system already builds your images, such as GitHub Actions, GitLab CI or Jenkins.
					</p>
					{git && (
						<p className="mt-1.5 text-[13px]">
							<Status tone="idle">This service builds from Git</Status> <span className="text-muted-foreground">Pushes to {s.source?.branch ?? 'main'} already deploy it. A deploy from CI would replace that build with your image.</span>
						</p>
					)}
				</Field>
				<Field label="How it works" help="The same deploy as the Deploy button, started from your CI instead.">
					<ol className="list-decimal space-y-1 pl-4 text-[13px]">
						<li>Your CI builds the image and pushes it to a registry, tagged with the commit (for example {image}:&lt;sha&gt;).</li>
						<li>
							It calls Stackstead with that tag. Stackstead pulls it, runs the release command, waits for the health check, then switches traffic.
						</li>
						<li>The call waits and returns pass or fail, so the CI run shows whether the deploy really worked.</li>
					</ol>
				</Field>
				<Field label="Sign in with" help="One secret in your CI either way.">
					<Segmented
						label="Sign in with"
						value={auth}
						onChange={(v) => setAuth(v as 'hook' | 'token')}
						options={[
							['token', 'Deploy token'],
							['hook', 'Deploy webhook'],
						]}
					/>
					<Hint className="mt-1.5">
						{auth === 'token'
							? `A token that can only deploy ${s.name}: it cannot read logs, secrets or other services. Easy to revoke under Settings, API tokens.`
							: 'The webhook URL above, with its token. Anyone with the URL can deploy this service, so keep it in a secret and rotate it if it leaks.'}
					</Hint>
				</Field>
				<Field label={`1. Add the secret ${secret}`} help="Store it as a masked secret in your CI. GitHub Actions: Settings, Secrets and variables, Actions. GitLab: Settings, CI/CD, Variables. Jenkins: Credentials.">
					{auth === 'token' ? (
						<Button size="sm" variant="outline" onClick={() => setTokenOpen(true)}>
							<KeyRoundIcon data-icon="inline-start" />
							Create a deploy token
						</Button>
					) : (
						<Button size="sm" variant="outline" onClick={() => copy(`${webhookUrl(s)}x7Kq2mPz9VbR4tLw`, 'Copied the webhook URL with its token. Paste it as the secret value.')}>
							<CopyIcon data-icon="inline-start" />
							Copy webhook URL
						</Button>
					)}
				</Field>
				<Field
					label="2. Add the deploy step"
					help={
						<>
							After the image is pushed. The tag is the commit, so the image you built and tested is the one that goes live.
						</>
					}
				>
					<div className="mb-2 flex flex-wrap items-center gap-2">
						<Segmented
							label="Use"
							value={via}
							onChange={(v) => setVia(v as Via)}
							options={[
								['action', 'GitHub Action'],
								['curl', 'GitHub Actions + curl'],
								['shell', 'Any CI (shell)'],
							]}
						/>
						<span className="text-[12px] text-muted-foreground">{via === 'shell' ? 'A step in GitLab CI, Jenkins, Buildkite or a script' : '.github/workflows/deploy.yml'}</span>
					</div>
					<Code text={workflow(s, auth, via)} className="max-h-[360px]" />
					<Hint className="mt-1.5">
						The Action and the <span className="font-mono">stackstead</span> CLI are thin wrappers over the same call, so any CI that can run curl works.
					</Hint>
				</Field>
				<Field label="3. Move the migration step" help="If your workflow runs migrations before deploying, remove that step.">
					<div className="space-y-2 text-[13px]">
						<p>
							Put the command in this service's <b>Release command</b> instead. It runs once per deploy inside the new image, after the image is pulled and before traffic switches. If it fails, nothing is switched, the old version keeps serving and the CI job fails.
						</p>
						<p className="flex flex-wrap items-center gap-2">
							<span className="text-muted-foreground">Release command:</span>
							{release ? <span className="font-mono text-[12px]">{release}</span> : <Status tone="idle">Not set</Status>}
							<Button size="xs" variant="outline" onClick={goRelease}>
								{release ? 'Change' : 'Set it'}
							</Button>
						</p>
					</div>
				</Field>
				<Field label="What CI sees" help="The call only returns when the deploy is decided. The CI job passes or fails with it.">
					<div className="-mx-1 overflow-x-auto rounded-md border">
						<SimpleTable
							rows={OUTCOMES}
							cols={[
								{ h: 'Outcome', cell: (o) => <Status tone={o[0]}>{o[1]}</Status> },
								{ h: 'CI job', cell: (o) => <span className="whitespace-nowrap">{o[2]}</span> },
								{ h: 'Your service', cell: (o) => <span className="text-[12px]">{o[3]}</span> },
							]}
						/>
					</div>
					<div className="mt-3 grid gap-3 xl:grid-cols-2">
						<div className="min-w-0">
							<p className="mb-1 text-[12px] font-medium">
								<Status tone="ok">Passed</Status>
							</p>
							<Code text={pass} />
						</div>
						<div className="min-w-0">
							<p className="mb-1 text-[12px] font-medium">
								<Status tone="err">Failed</Status>
							</p>
							<Code text={fail} />
						</div>
					</div>
				</Field>
			</Rows>
			<TokenDialog
				s={s}
				open={tokenOpen}
				onOpenChange={setTokenOpen}
				onCreate={(name, expires) =>
					update((w) => {
						w.tokens.unshift({ name, scope: `Deploy ${s.name} only`, created: 'Just now', last: 'Never', expires })
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `created deploy token "${name}"`, target: s.name })
					})
				}
			/>
		</Panel>
	)
}

/** Create a token that can only deploy this service; shown once. */
function TokenDialog({ s, open, onOpenChange, onCreate }: { s: Service; open: boolean; onOpenChange: (o: boolean) => void; onCreate: (name: string, expires: string) => void }) {
	const [name, setName] = useState(`CI deploy: ${s.name}`)
	const [expires, setExpires] = useState('In 1 year')
	const [token, setToken] = useState<string | null>(null)
	const close = () => {
		onOpenChange(false)
		setTimeout(() => {
			setToken(null)
			setName(`CI deploy: ${s.name}`)
		}, 200)
	}
	return (
		<Dialog open={open} onOpenChange={(o) => !o && close()}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>{token ? 'Copy your deploy token' : 'Create a deploy token'}</DialogTitle>
					<DialogDescription>{token ? 'This is the only time it is shown. Paste it as the STACKSTEAD_TOKEN secret now.' : `It can deploy ${s.name} and read the result. Nothing else: no logs, no secret values, no other services.`}</DialogDescription>
				</DialogHeader>
				{token ? (
					<Code text={token} />
				) : (
					<div className="space-y-3 text-[13px]">
						<div>
							<label htmlFor="ci-token-name" className="mb-1 block font-medium">
								Name
							</label>
							<Input id="ci-token-name" value={name} onChange={(e) => setName(e.target.value)} />
						</div>
						<div>
							<p className="mb-1 font-medium">Can</p>
							<p>Deploy {s.name} (any image tag from its registry), and see that deploy's steps and result.</p>
						</div>
						<div>
							<p className="mb-1 font-medium">Expires</p>
							<Pick label="Expires" value={expires} onChange={setExpires} options={['In 90 days', 'In 1 year', 'Never']} className="w-40" />
						</div>
					</div>
				)}
				<DialogFooter>
					{token ? (
						<Button onClick={close}>Done</Button>
					) : (
						<>
							<Button variant="ghost" onClick={close}>
								Cancel
							</Button>
							<Button
								disabled={!name.trim()}
								onClick={() => {
									onCreate(name.trim(), expires)
									setToken(`ssd_${serviceId(s).slice(4)}_Q7vN2kLx9RfT4mWpZc8YhJ3s`)
									toast.success('Deploy token created. It is listed under Settings, API tokens.')
								}}
							>
								Create token
							</Button>
						</>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
