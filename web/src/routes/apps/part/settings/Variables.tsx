import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { type VarEntry, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/

/**
 * Adds or changes a variable, staged. With serviceId it is the service's own;
 * without, it is shared by the environment (every service in it sees it).
 */
export function AddVariable({
	envId,
	serviceId,
	owner,
	open,
	onOpenChange,
	onDone,
	existing,
}: {
	envId: string
	serviceId?: string
	/** Who already has the variable: the service, or the environment. */
	owner: string
	open: boolean
	onOpenChange: (o: boolean) => void
	onDone: () => Promise<unknown>
	existing: VarEntry[]
}) {
	const w = useCurrentWorkspace()
	const [name, setName] = useState('')
	const [value, setValue] = useState('')
	const [secret, setSecret] = useState(false)
	const [asFile, setAsFile] = useState(false)
	const [path, setPath] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const was = existing.find((e) => e.name === name)
	const reset = () => {
		setName('')
		setValue('')
		setSecret(false)
		setAsFile(false)
		setPath('')
		setError('')
	}
	const save = async () => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/environments/${envId}/variables`, {
				method: 'POST',
				body: {
					...(serviceId ? { serviceId } : {}),
					name,
					value,
					secret,
					...(asFile ? { asFile: path || `/run/secrets/${name.toLowerCase()}` } : {}),
				},
			})
			toast(
				serviceId
					? `Staged ${name}. The app sees it after the next deploy from the dashboard.`
					: `Staged ${name}, shared in ${owner}. The parts that read it see it after the next deploy from the dashboard.`,
			)
			await onDone()
			reset()
			onOpenChange(false)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The variable was not saved. Try again.')
		} finally {
			setBusy(false)
		}
	}
	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) reset()
				onOpenChange(o)
			}}
		>
			<DialogContent icon="braces">
				<DialogHeader>
					<DialogTitle>Add or change a variable</DialogTitle>
					<DialogDescription>
						Staged with your other changes. The app sees it after you deploy from the dashboard.
					</DialogDescription>
				</DialogHeader>
				<div className="space-y-3">
					<div className="space-y-1.5">
						<Label htmlFor="var-name">Name</Label>
						<Input
							id="var-name"
							className="font-mono"
							{...noAutofill}
							value={name}
							onChange={(e) => setName(e.target.value.replace(/[^A-Za-z0-9_]/g, '_'))}
							placeholder="SMTP_HOST"
						/>
						{was && (
							<p className="text-note text-ink-3">
								{owner} already has {name}; saving replaces its value.
							</p>
						)}
					</div>
					<div className="space-y-1.5">
						<Label htmlFor="var-value">Value</Label>
						{asFile ? (
							<Textarea
								id="var-value"
								{...noAutofill}
								rows={4}
								className="font-mono text-note"
								value={value}
								onChange={(e) => setValue(e.target.value)}
							/>
						) : secret ? (
							<SecretInput
								id="var-value"
								className="font-mono"
								value={value}
								onChange={(e) => setValue(e.target.value)}
							/>
						) : (
							<Input
								id="var-value"
								className="font-mono"
								value={value}
								onChange={(e) => setValue(e.target.value)}
								{...noAutofill}
							/>
						)}
					</div>
					<div className="flex items-center gap-2">
						<Checkbox id="var-secret" checked={secret} onCheckedChange={(c) => setSecret(!!c)} />
						<Label htmlFor="var-secret" className="text-ui font-normal">
							Secret (encrypted, shown only as set, hidden from logs and the assistant)
						</Label>
					</div>
					<div className="flex items-center gap-2">
						<Checkbox id="var-file" checked={asFile} onCheckedChange={(c) => setAsFile(!!c)} />
						<Label htmlFor="var-file" className="text-ui font-normal">
							Mount as a file instead of an environment variable
						</Label>
					</div>
					{asFile && (
						<div className="space-y-1.5">
							<Label htmlFor="var-path">Path inside the app</Label>
							<Input
								id="var-path"
								className="font-mono"
								{...noAutofill}
								value={path}
								onChange={(e) => setPath(e.target.value)}
								placeholder={`/run/secrets/${name.toLowerCase() || 'name'}`}
							/>
							<p className="text-note text-ink-3">
								For apps that read a key or certificate from a file. The file is read only.
							</p>
						</div>
					)}
					<FormError>{error}</FormError>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button disabled={!NAME.test(name) || busy} onClick={save}>
						{busy && <Spinner data-icon="inline-start" />}
						Stage variable
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

const LINKED_ADDRESSES = ['DATABASE_URL', 'POSTGRES_URL', 'POSTGRESQL_URL', 'PG_URL', 'REDIS_URL']

/** A variable of this name takes the place of a linked database's address: shown amber (#899). */
export function overridesLink(name: string): boolean {
	return LINKED_ADDRESSES.includes(name)
}

/**
 * Says when a person's variable takes the place of one Stackstead sets
 * (#529), so it is not replaced without a word.
 */
export function replaces(name: string, hasPort: boolean): string {
	if ((name === 'PORT' || name === 'PUBLIC_URL') && hasPort) return 'Replaces the one Stackstead sets.'
	if (overridesLink(name))
		return 'Replaces the address Stackstead sets when a database is linked: the app may not reach it.'
	return ''
}
