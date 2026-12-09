// Database updates within the major version (#710;
// redesign/compare-db-minor-updates-v1.html, approved 2026-11-27): one line
// under the part panel's numbers while a newer version is out, with Not now
// and Update…; a dialog that says what happens in order before anything
// does; and, in Settings, the exact version running and the last look.
// Suggested only: Stackstead never updates a database by itself. How an
// update ended is said in Activity.
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Confirm } from '@/components/confirm'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'

export interface DatabaseVersion {
	running: string
	newest: string
	checkedAt: string | null
	suggest: boolean
	/** The engine for people: PostgreSQL, Redis, Valkey, MariaDB or MySQL (#864). Older servers leave it out. */
	engine?: string
}

export const versionQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['database-version', ws, id],
		queryFn: () => api<DatabaseVersion>(`/api/v1/workspaces/${ws}/databases/${id}/version`),
	})

/**
 * The engine's name when the server did not send one (older servers leave
 * it out): Redis or PostgreSQL only. MariaDB, MySQL and Valkey always come
 * named, so their dialogs never read this.
 */
function engineWord(redis: boolean) {
	return redis ? 'Redis' : 'PostgreSQL'
}

/** Whether an engine runs a line (MariaDB 12.3, MySQL 8.4), whose updates are its patches. */
const byLine = (word: string | undefined) => word === 'MariaDB' || word === 'MySQL'

/**
 * The update dialog's steps, in the order they happen. PostgreSQL takes a
 * snapshot first; MariaDB and MySQL their normal backup, waited for.
 */
export function updateSteps(name: string, redis: boolean, from: string, to: string, word?: string): string[] {
	const first = redis
		? []
		: byLine(word)
			? ['The database is backed up first, as its backup policy keeps it, and the update waits for it.']
			: ['A snapshot of the database is taken first, kept 7 days.']
	return [
		...first,
		`${to} is downloaded while ${from} keeps running.`,
		`${word || engineWord(redis)} restarts on ${to}. ${name}’s apps wait a few seconds for it, then sign in again by themselves.`,
		`If ${to} does not start, it goes back to ${from} on the same data, and says so.`,
	]
}

/** The part panel's line, while a newer version is out. */
export function UpdateLine({
	ws,
	id,
	name,
	redis,
	admin,
}: {
	ws: string
	id: string
	name: string
	redis: boolean
	admin: boolean
}) {
	const v = useQuery(versionQuery(ws, id))
	const qc = useQueryClient()
	const [asking, setAsking] = useState(false)
	const dismiss = useMutation({
		mutationFn: () => api(`/api/v1/workspaces/${ws}/databases/${id}/update/dismiss`, { method: 'POST' }),
		onSuccess: () => void qc.invalidateQueries({ queryKey: ['database-version', ws, id] }),
	})
	const d = v.data
	if (!d?.suggest) return null
	const engine = d.engine || engineWord(redis)
	return (
		<>
			<div className="mt-3.5 flex flex-wrap items-center gap-2.5 rounded-xl border bg-fill px-3 py-2 text-ui">
				<span>
					{engine} <b className="font-semibold">{d.newest}</b> is out. This runs {d.running}.
				</span>
				<span className="flex-1" />
				{admin && (
					<>
						<Button size="xs" variant="ghost" disabled={dismiss.isPending} onClick={() => dismiss.mutate()}>
							Not now
						</Button>
						<Button size="xs" onClick={() => setAsking(true)}>
							Update…
						</Button>
					</>
				)}
			</div>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Update ${name}’s ${engine} to ${d.newest}`}
				desc={
					<>
						{updateSteps(name, redis, d.running, d.newest, engine).map((s, i) => (
							<span key={s} className="mt-1.5 block">
								{i + 1}. {s}
							</span>
						))}
						<span className="mt-2.5 block text-note text-ink-3">
							The data stays as it is: {d.running} and {d.newest} read the same files. Recorded in Activity.
						</span>
					</>
				}
				action="Update now"
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${ws}/databases/${id}/update`, { method: 'POST' })
					toast.success(`Updating ${name} to ${engine} ${d.newest}. Activity says how it ends.`)
					await qc.invalidateQueries({ queryKey: ['database-version', ws, id] })
				}}
			/>
		</>
	)
}

/** Settings' line: the exact version, and what the last look found. */
export function VersionLine({ ws, id, redis }: { ws: string; id: string; redis: boolean }) {
	const v = useQuery(versionQuery(ws, id))
	const d = v.data
	if (!d?.running) return <span className="text-ink-3">Read once it runs</span>
	const major = d.running
		.split('.')
		.slice(0, byLine(d.engine) ? 2 : 1)
		.join('.')
	const looked = d.checkedAt ? ` Looked for a newer ${major} ${when(d.checkedAt)}` : ''
	const found =
		d.newest && d.newest !== d.running && d.suggest
			? `: ${d.newest} is out, on its panel.`
			: d.checkedAt
				? ': none newer.'
				: ''
	return (
		<span className="text-right">
			{d.engine || engineWord(redis)} {d.running} exactly.{looked}
			{found}
		</span>
	)
}
