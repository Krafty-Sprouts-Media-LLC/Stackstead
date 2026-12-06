// The Files rail's SFTP card (redesign/v7 views/tools7.js tabFiles7 .f7-sftp,
// app.css): SFTP for one volume, off or on with how to connect (#815,
// decision 0021). Turning it on makes a sign-in shown once, in a box over
// the page: the private key to download (the default), or a password.
// Only owners and admins see the buttons; everyone who sees the tab sees
// whether it is on.
import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { type Sftp, sftpOff, sftpOn, sftpQuery } from '@/api/files'
import { copy } from '@/components/copy'
import { Tag } from '@/components/tag'
import { say } from '@/components/toast7'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** "5 Dec", as the tag says it. */
const short = (iso: string) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
/** "5 December", as the toast says it. */
const long = (iso: string) => new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })

/** The sign-in made when SFTP was turned on, shown this once. */
interface Made {
	volume: string
	user: string
	privateKey?: string
	password?: string
}

export function SftpCard({ ws, service, volume }: { ws: string; service: string; volume: string }) {
	const qc = useQueryClient()
	const q = useQuery(sftpQuery(ws, service, volume))
	const [busy, setBusy] = useState(false)
	const [made, setMade] = useState<Made | null>(null)
	const s = q.data
	if (!s) return null
	const refresh = (next?: Sftp) =>
		next
			? qc.setQueryData(sftpQuery(ws, service, volume).queryKey, next)
			: qc.invalidateQueries({ queryKey: sftpQuery(ws, service, volume).queryKey })
	const turnOn = async (auth: 'key' | 'password') => {
		setBusy(true)
		try {
			const out = await sftpOn(ws, service, volume, auth)
			refresh(out.sftp)
			setMade({ volume, user: out.sftp.user ?? '', privateKey: out.privateKey, password: out.password })
			say(
				`SFTP on for ${volume}`,
				`Until ${out.sftp.until ? long(out.sftp.until) : 'in 7 days'}. Every login and change is in Activity.`,
			)
		} catch (err) {
			say(
				`SFTP stayed off for ${volume}`,
				err instanceof Error ? err.message : 'Try again in a moment.',
				'bad',
			)
		} finally {
			setBusy(false)
		}
	}
	const turnOff = async () => {
		setBusy(true)
		try {
			const out = await sftpOff(ws, service, volume)
			refresh(out?.sftp)
			say(
				`SFTP off for ${volume}`,
				out?.sftp?.closing ? out.sftp.closing : 'Anyone connected was disconnected.',
				out?.sftp?.closing ? 'bad' : undefined,
			)
		} catch (err) {
			say(
				`SFTP is still on for ${volume}`,
				err instanceof Error ? err.message : 'Try again in a moment.',
				'bad',
			)
		} finally {
			setBusy(false)
		}
	}
	return (
		<div data-v7="f7-sftp" className="mx-0.5 grid gap-2 rounded-12 bg-side p-3.5">
			<p data-v7="f7-sftp-h" className="flex flex-wrap items-center gap-1.5 text-more font-semibold">
				SFTP for <span className="font-mono text-mono">{volume}</span>{' '}
				{s.on && s.until ? (
					<Tag className="bg-ok-soft text-ok">On until {short(s.until)}</Tag>
				) : (
					<Tag>Off</Tag>
				)}
			</p>
			{s.on ? (
				<>
					<dl data-v7="f7-sftp-dl" className="m-0 grid gap-1 text-note">
						<Row term="Host" mono>
							{s.host || 'This server has no public address yet'}
						</Row>
						<Row term="Port" mono>
							{s.port}
						</Row>
						<Row term="User" mono>
							{s.user}
						</Row>
						<Row term="Sign in">{s.auth === 'password' ? 'The password shown once' : 'Your SSH key'}</Row>
						<Row term="Host key" mono>
							{s.hostKey}
						</Row>
					</dl>
					{s.running === false && (
						<p role="alert" className="text-note text-err-ink">
							Not running on the server yet: {s.problem || 'its helper has not started it'}.
						</p>
					)}
					<p className="text-note text-ink-3">
						Runs as {s.runsAs}
						{s.readOnly ? ', and only reads: the volume is read-only' : ''}. {s.firewall}
					</p>
					{s.canTurn && (
						<Button
							size="sm"
							variant="outline"
							data-v7="f7-sftp-btn"
							className="justify-self-start"
							disabled={busy}
							onClick={turnOff}
						>
							{busy && <Spinner data-icon="inline-start" />}
							Turn off
						</Button>
					)}
				</>
			) : (
				<>
					<p data-v7="f7-sftp-p" className="text-note text-ink-3">
						For FileZilla or a script. Only this folder, your SSH key, off by itself after 7 days.
					</p>
					{s.closing && (
						<p role="alert" className="text-note text-err-ink">
							{s.closing}
						</p>
					)}
					{s.canTurn && !s.helper && (
						<p className="text-note text-ink-3">Update this server’s helper to use SFTP.</p>
					)}
					{s.canTurn && s.helper && (
						<div className="flex flex-wrap items-center gap-2">
							<Button
								size="sm"
								variant="outline"
								data-v7="f7-sftp-btn"
								disabled={busy}
								onClick={() => turnOn('key')}
							>
								{busy && <Spinner data-icon="inline-start" />}
								Turn on for 7 days
							</Button>
							<button
								type="button"
								disabled={busy}
								onClick={() => turnOn('password')}
								className="text-note font-medium text-brand hover:underline hover:underline-offset-3"
							>
								or with a password
							</button>
						</div>
					)}
				</>
			)}
			<ShownOnce made={made} onClose={() => setMade(null)} />
		</div>
	)
}

function Row({ term, mono, children }: { term: string; mono?: boolean; children: ReactNode }) {
	return (
		<div className="grid grid-cols-sftp gap-2">
			<dt className="text-ink-3">{term}</dt>
			<dd className={mono ? 'm-0 font-mono text-tag wrap-anywhere' : 'm-0 wrap-anywhere'}>{children}</dd>
		</div>
	)
}

/** The sign-in, shown once: the key to download, or the password to copy. */
function ShownOnce({ made, onClose }: { made: Made | null; onClose: () => void }) {
	const download = () => {
		if (!made?.privateKey) return
		const a = document.createElement('a')
		a.href = URL.createObjectURL(new Blob([made.privateKey], { type: 'application/x-pem-file' }))
		a.download = `${made.user || 'sftp'}.key`
		a.click()
		URL.revokeObjectURL(a.href)
	}
	return (
		<AlertDialog.Root open={!!made} onOpenChange={(o) => !o && onClose()}>
			<AlertDialog.Portal>
				<AlertDialog.Backdrop
					data-v7="veil"
					className="fixed inset-0 z-70 animate-veil bg-veil motion-reduce:animate-none"
				/>
				<AlertDialog.Popup
					data-v7="dlg"
					className="fixed top-1/2 left-1/2 z-71 w-dlg -translate-x-1/2 -translate-y-1/2 animate-dlg rounded-14 bg-bg p-5.5 text-ink shadow-float outline-none motion-reduce:animate-none"
				>
					<AlertDialog.Title data-v7="dlg-h" className="text-head font-semibold tracking-lead">
						{made?.password ? 'The SFTP password' : 'The SFTP key'}
					</AlertDialog.Title>
					<AlertDialog.Description render={<div />} data-v7="dlg-p" className="mt-2 text-ink-2">
						{made?.password
							? `Shown this once. Stackstead keeps only a hash of it, so it can't show it again. Sign in as ${made.user}.`
							: `Download it now: Stackstead keeps only its public half, so it can't give it again. In FileZilla, add it under Settings, SFTP, and sign in as ${made?.user}.`}
					</AlertDialog.Description>
					{made?.password && (
						<p
							data-v7="f7-sftp-pw"
							className="mt-3 rounded-seg bg-side px-3 py-2 font-mono text-mono select-all"
						>
							{made.password}
						</p>
					)}
					<div data-v7="dlg-acts" className="mt-5 flex justify-end gap-2">
						<AlertDialog.Close render={<Button variant="ghost" />}>Done</AlertDialog.Close>
						{made?.password ? (
							<Button onClick={() => made.password && copy(made.password)}>Copy the password</Button>
						) : (
							<Button onClick={download}>Download the key</Button>
						)}
					</div>
				</AlertDialog.Popup>
			</AlertDialog.Portal>
		</AlertDialog.Root>
	)
}
