// Deleting an app (#1031): one dialog for the app and all its parts, which
// also asks what happens to its backups. By default they are kept for 30
// days and Backups can restore them into a new app until then; "Delete its
// backups now" asks a second time, naming what goes, because nothing brings
// them back.
import { useQuery } from '@tanstack/react-query'
import { useId, useRef, useState } from 'react'
import type { Project } from '@/api/apps'
import { type BackupsOnDelete, backupsOnDeleteQuery } from '@/api/backups'
import { Confirm } from '@/components/confirm'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { cn } from '@/lib/utils'

const size = (b: number) =>
	b >= 1024 ** 3 ? `${+(b / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(b / 1024 ** 2))} MB`

/** A date the way the dialog says it: "30 Dec 2026". */
export function untilDay(iso: string): string {
	return new Date(iso).toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric' })
}

const PART_WORD: Record<string, string> = { database: 'data', volumes: 'files', settings: 'settings' }

/** What goes when its backups are deleted now: each part with what it has, the count and the storages. */
export function backupsGoWords(b: BackupsOnDelete): string {
	const parts = b.parts
		.map((p) => `${p.name} (${p.parts.map((x) => PART_WORD[x] ?? x).join(', ')})`)
		.join('; ')
	const points = `${b.points} restore point${b.points === 1 ? '' : 's'}`
	const where = b.storages.length ? ` in ${b.storages.join(', ')}` : ''
	return `${points}${b.bytes ? `, ${size(b.bytes)}` : ''}${where}: ${parts}.`
}

/** The choice for its backups, as radio cards. */
function BackupsChoice({
	b,
	value,
	onChange,
}: {
	b: BackupsOnDelete
	value: 'keep' | 'now'
	onChange: (v: 'keep' | 'now') => void
}) {
	const uid = useId()
	const options: [v: 'keep' | 'now', label: string, help: string][] = [
		[
			'keep',
			`Keep its backups for 30 days, until ${untilDay(b.keepUntil)}`,
			'Backups lists the deleted app with Restore into a new app until then. After that they are deleted, and Activity says so.',
		],
		[
			'now',
			'Delete its backups now',
			'They cannot be restored afterwards. You confirm this on the next step.',
		],
	]
	return (
		<RadioGroup
			value={value}
			onValueChange={(v) => onChange(v === 'now' ? 'now' : 'keep')}
			aria-label="Its backups"
			className="mt-4 grid gap-1.5"
		>
			<p className="text-ui font-medium">
				Its backups: {b.points} restore point{b.points === 1 ? '' : 's'}
				{b.bytes ? `, ${size(b.bytes)}` : ''}
			</p>
			{options.map(([v, l, help]) => (
				<label
					key={v}
					htmlFor={`${uid}-${v}`}
					className={cn(
						'flex min-w-0 cursor-pointer items-start gap-2 rounded-lg border border-line px-2.5 py-1.5 text-ui',
						value === v && 'border-brand bg-brand-soft',
					)}
				>
					<RadioGroupItem id={`${uid}-${v}`} value={v} aria-label={l} className="mt-0.5" />
					<span className="min-w-0">
						<span className="font-medium">{l}</span>
						<span className="block text-note text-ink-3">{help}</span>
					</span>
				</label>
			))}
		</RadioGroup>
	)
}

/**
 * Asks before deleting an app with all its parts, and what happens to its
 * backups; onDelete runs the delete with deleteBackups as chosen.
 */
export function DeleteAppDialog({
	ws,
	p,
	open,
	onOpenChange,
	desc,
	onDelete,
}: {
	ws: string
	p: Project
	open: boolean
	onOpenChange: (o: boolean) => void
	/** What deleting the app removes, in words. */
	desc: string
	onDelete: (deleteBackups: boolean) => Promise<unknown>
}) {
	const q = useQuery({ ...backupsOnDeleteQuery(ws, p.id), enabled: open })
	const [choice, setChoice] = useState<'keep' | 'now'>('keep')
	const [second, setSecond] = useState(false)
	// Set while the first step hands over to the second, so its closing
	// keeps the choice.
	const handing = useRef(false)
	const b = q.data
	const has = !!b && b.points > 0
	return (
		<>
			<Confirm
				open={open}
				onOpenChange={(o) => {
					if (!o && !handing.current) setChoice('keep')
					handing.current = false
					onOpenChange(o)
				}}
				title={`Delete ${p.name}?`}
				desc={desc}
				body={
					q.isPending ? (
						<p role="status" className="mt-4 text-ui text-ink-2">
							Looking at its backups…
						</p>
					) : q.isError ? (
						<p className="mt-4 text-ui text-ink-2">
							Its backups could not be read just now. If it has any, they are kept for 30 days.
						</p>
					) : has ? (
						<BackupsChoice b={b} value={choice} onChange={setChoice} />
					) : (
						<p className="mt-4 text-ui text-ink-2">It has no backups, so none are kept.</p>
					)
				}
				action={has && choice === 'now' ? 'Next' : `Delete ${p.name}`}
				typed={p.name}
				blocked={q.isPending}
				onConfirm={async () => {
					if (has && choice === 'now') {
						handing.current = true
						setSecond(true)
						return
					}
					await onDelete(false)
				}}
			/>
			{b && (
				<Confirm
					open={second}
					onOpenChange={(o) => {
						setSecond(o)
						if (!o) setChoice('keep')
					}}
					title={`Also delete the backups of ${p.name}?`}
					desc={`These are deleted now, with ${p.name}, and nothing can bring them back: ${backupsGoWords(b)}`}
					action={`Delete ${p.name} and its backups`}
					onConfirm={() => onDelete(true)}
				/>
			)}
		</>
	)
}
