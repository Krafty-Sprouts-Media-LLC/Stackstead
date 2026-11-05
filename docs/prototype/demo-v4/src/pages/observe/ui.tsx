// Small building blocks for the Observe, Assistant and Settings screens that
// kit.tsx does not have: v2's field() rows, segmented controls, a select,
// address-bound tabs, a confirm dialog (optionally type-to-confirm), copy.
import { CopyIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Hint, type Tone } from '../../components/kit'
import { useApp } from '../../state'

export const RISK_TONE: Record<string, Tone> = { safe: 'ok', low: 'ok', medium: 'warn', high: 'err' }

/** v2's field(): a label (with optional help) beside its control. */
export function Field({ label, help, children, id }: { label: ReactNode; help?: ReactNode; children: ReactNode; id?: string }) {
	return (
		<div id={id} className="grid gap-1 py-3 first:pt-0 last:pb-0 md:grid-cols-[minmax(0,240px)_1fr] md:gap-6">
			<div>
				<div className="text-[13px] font-medium">{label}</div>
				{help && <Hint className="mt-1">{help}</Hint>}
			</div>
			<div className="min-w-0 text-[13px]">{children}</div>
		</div>
	)
}

/** Field rows separated by thin lines. */
export function Fields({ children }: { children: ReactNode }) {
	return <div className="divide-y">{children}</div>
}

/** A compact select. options: values, or [value, label] pairs. */
export function Pick({
	value,
	onChange,
	options,
	className,
	label,
	disabled,
}: {
	value: string
	onChange: (v: string) => void
	options: (string | [string, string])[]
	className?: string
	label: string
	disabled?: boolean
}) {
	const items = options.map((o) => (typeof o === 'string' ? { value: o, label: o } : { value: o[0], label: o[1] }))
	return (
		<Select items={items} value={value} onValueChange={(v) => v != null && onChange(String(v))} disabled={disabled}>
			<SelectTrigger size="sm" className={cn('text-[13px]', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-[13px]">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}

/** A select that keeps its own value (settings that only toast on change). */
export function LocalPick({ initial, options, className, label, saved }: { initial: string; options: string[]; className?: string; label: string; saved?: string }) {
	const [v, setV] = useState(initial)
	return (
		<Pick
			value={v}
			label={label}
			className={className}
			options={options}
			onChange={(x) => {
				setV(x)
				toast(saved ?? `${label}: ${x}. Saved.`)
			}}
		/>
	)
}

/** v2's segmented(): a row of small toggle buttons, one active. */
export function Seg({ value, onChange, options, label, className }: { value: string; onChange: (v: string) => void; options: [string, ReactNode][]; label: string; className?: string }) {
	return (
		<ToggleGroup variant="outline" size="sm" spacing={0} value={[value]} onValueChange={(v: string[]) => v[0] && onChange(v[0])} aria-label={label} className={cn('flex-wrap', className)}>
			{options.map(([k, l]) => (
				<ToggleGroupItem key={k} value={k} className="h-7 px-2.5 text-[12px]">
					{l}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	)
}

/** Tabs bound to the address (?tab=...), so Back works. */
export function RouteTabs({ items, value, href }: { items: [key: string, label: string, icon?: string, count?: number][]; value: string; href: (k: string) => string }) {
	const { go } = useApp()
	return (
		<Tabs value={value} onValueChange={(v) => go(href(String(v)))} className="mb-5">
			<div className="overflow-x-auto border-b">
				<TabsList variant="line" className="h-9">
					{items.map(([k, l, ic, n]) => (
						<TabsTrigger key={k} value={k} className="px-2 text-[13px]">
							{ic && <Icon name={ic} />}
							{l}
							{n != null && n > 0 && <span className="rounded bg-muted px-1.5 text-[11px] tabular-nums text-muted-foreground">{n}</span>}
						</TabsTrigger>
					))}
				</TabsList>
			</div>
		</Tabs>
	)
}

/** A confirmation dialog; with `typed`, the person must type it first. */
export function Confirm({
	open,
	onOpenChange,
	title,
	desc,
	action,
	typed,
	destructive = true,
	onConfirm,
	children,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	title: ReactNode
	desc: ReactNode
	action: string
	typed?: string
	destructive?: boolean
	onConfirm: () => void
	children?: ReactNode
}) {
	const [text, setText] = useState('')
	const ok = !typed || text.trim() === typed
	return (
		<AlertDialog
			open={open}
			onOpenChange={(o) => {
				if (!o) setText('')
				onOpenChange(o)
			}}
		>
			<AlertDialogContent>
				<AlertDialogHeader>
					<AlertDialogTitle>{title}</AlertDialogTitle>
					<AlertDialogDescription>{desc}</AlertDialogDescription>
				</AlertDialogHeader>
				{children}
				{typed && (
					<div className="grid gap-1.5">
						<Label htmlFor="confirm-typed" className="text-[13px]">
							Type <span className="font-mono">{typed}</span> to confirm
						</Label>
						<Input id="confirm-typed" value={text} onChange={(e) => setText(e.target.value)} autoComplete="off" className="font-mono" />
					</div>
				)}
				<AlertDialogFooter>
					<AlertDialogCancel>Cancel</AlertDialogCancel>
					<Button
						variant={destructive ? 'destructive' : 'default'}
						disabled={!ok}
						onClick={() => {
							setText('')
							onOpenChange(false)
							onConfirm()
						}}
					>
						{action}
					</Button>
				</AlertDialogFooter>
			</AlertDialogContent>
		</AlertDialog>
	)
}

export function copy(text: string, what = 'Copied to clipboard.') {
	void navigator.clipboard?.writeText(text)
	toast(what)
}

/** A dark code block with a copy button. */
export function Code({ text, className }: { text: string; className?: string }) {
	return (
		<div className="relative">
			<pre className={cn('overflow-x-auto rounded-md bg-zinc-950 p-3 pr-16 font-mono text-[12px] leading-5 text-zinc-200', className)}>{text}</pre>
			<Button size="xs" variant="secondary" className="absolute top-2 right-2" onClick={() => copy(text)}>
				<CopyIcon data-icon="inline-start" />
				Copy
			</Button>
		</div>
	)
}

/** A small monospace chip (tool names, paths). */
export function Chip({ children }: { children: ReactNode }) {
	return <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px]">{children}</span>
}

/** A labelled text field for dialogs. */
export function TextField({
	id,
	label,
	value,
	onChange,
	placeholder,
	mono,
	help,
	type = 'text',
}: {
	id: string
	label: string
	value: string
	onChange: (v: string) => void
	placeholder?: string
	mono?: boolean
	help?: ReactNode
	type?: string
}) {
	return (
		<div className="grid gap-1.5">
			<Label htmlFor={id} className="text-[13px]">
				{label}
			</Label>
			<Input id={id} type={type} value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} className={cn('h-8 text-[13px]', mono && 'font-mono')} autoComplete="off" />
			{help && <p className="text-[12px] text-muted-foreground">{help}</p>}
		</div>
	)
}
