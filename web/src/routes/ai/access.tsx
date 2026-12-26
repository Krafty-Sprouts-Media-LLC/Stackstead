// What an AI client may do, which apps it sees, and whether it reads logs (redesign/3-2-0-ai
// access32): asked when one signs in, when a key is made, and when someone changes it.
import { useQuery } from '@tanstack/react-query'
import { useId } from 'react'
import type { Access } from '@/api/ai'
import { projectsQuery } from '@/api/apps'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

export const NEW_ACCESS: Access = { allProjects: true, projectIds: [], logs: false, mayAsk: true }

/** Whether the choice can be saved: at least one app. */
export const accessOk = (a: Access) => a.allProjects || a.projectIds.length > 0

function Choice({
	name,
	checked,
	onPick,
	title,
	children,
}: {
	name: string
	checked: boolean
	onPick: () => void
	title: string
	children: string
}) {
	return (
		<label
			className={cn(
				'flex cursor-pointer gap-2.75 rounded-lg border px-3.25 py-3',
				checked ? 'border-brand bg-brand-soft' : 'border-line-strong',
			)}
		>
			<input type="radio" name={name} checked={checked} onChange={onPick} className="mt-1 accent-brand" />
			<span>
				<b className="block font-name">{title}</b>
				<small className="text-note text-ink-3">{children}</small>
			</span>
		</label>
	)
}

/** The three questions. A viewer's AI only looks, so they are not asked the first. */
export function AccessFields({
	ws,
	value,
	onChange,
	canAsk,
}: {
	ws: string
	value: Access
	onChange: (a: Access) => void
	/** The person may make changes themself: a developer or more. */
	canAsk: boolean
}) {
	const id = useId()
	const projects = useQuery(projectsQuery(ws))
	const set = (x: Partial<Access>) => onChange({ ...value, ...x })
	return (
		<div className="grid gap-4 text-ui">
			{canAsk ? (
				<fieldset className="m-0 grid gap-2.25 border-0 p-0">
					<legend className="mb-1.75 font-medium">What it may do</legend>
					<Choice
						name={`${id}-may`}
						checked={value.mayAsk}
						onPick={() => set({ mayAsk: true })}
						title="Look, and ask to make changes"
					>
						You approve each change.
					</Choice>
					<Choice
						name={`${id}-may`}
						checked={!value.mayAsk}
						onPick={() => set({ mayAsk: false })}
						title="Look only"
					>
						It can never ask for a change.
					</Choice>
				</fieldset>
			) : (
				<p className="text-ink-2">It can only look, as you do.</p>
			)}
			<fieldset className="m-0 grid gap-2.25 border-0 p-0">
				<legend className="mb-1.75 font-medium">Which apps</legend>
				<Choice
					name={`${id}-apps`}
					checked={value.allProjects}
					onPick={() => set({ allProjects: true })}
					title="All my apps"
				>
					The ones you gain later too.
				</Choice>
				<Choice
					name={`${id}-apps`}
					checked={!value.allProjects}
					onPick={() => set({ allProjects: false })}
					title="Chosen apps"
				>
					Only the ones you tick.
				</Choice>
				{!value.allProjects && (
					<div className="grid max-h-48 gap-2 overflow-y-auto px-1 py-0.5">
						{(projects.data ?? []).map((p) => (
							<label key={p.id} htmlFor={`${id}-${p.id}`} className="flex cursor-pointer items-center gap-2">
								<Checkbox
									id={`${id}-${p.id}`}
									aria-label={p.name}
									checked={value.projectIds.includes(p.id)}
									onCheckedChange={(v) =>
										set({
											projectIds: v
												? [...value.projectIds, p.id]
												: value.projectIds.filter((x) => x !== p.id),
										})
									}
								/>
								{p.name}
							</label>
						))}
					</div>
				)}
			</fieldset>
			{canAsk && (
				<label htmlFor={`${id}-logs`} className="flex cursor-pointer items-start gap-2.5">
					<Checkbox id={`${id}-logs`} checked={value.logs} onCheckedChange={(v) => set({ logs: !!v })} />
					<span>
						Let it read logs
						<small className="block text-note text-ink-3">Known secrets are hidden first.</small>
					</span>
				</label>
			)}
		</div>
	)
}
