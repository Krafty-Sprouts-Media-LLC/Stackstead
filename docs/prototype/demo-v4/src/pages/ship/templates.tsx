// Templates (demo v2's ship.js): ready-made services by category (?c=CMS).
// Choosing one opens the new service wizard at its Configure step.
import { SearchIcon } from 'lucide-react'
import { useState } from 'react'
import { Input } from '@/components/ui/input'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { EmptyState, PageHeader } from '../../components/kit'
import { useApp } from '../../state'
import { NewServiceDialog } from './new-service'

export function TemplatesPage() {
	const { ws, route } = useApp()
	const [q, setQ] = useState('')
	const [tpl, setTpl] = useState<string | null>(null)
	const cats = ['All', ...new Set(ws.templates.map((t) => t[1]))]
	const cat = cats.includes(route.q.c ?? '') ? route.q.c! : 'All'
	const list = ws.templates.filter((t) => (cat === 'All' || t[1] === cat) && (!q || t[0].toLowerCase().includes(q.toLowerCase())))
	return (
		<>
			<PageHeader
				title="Templates"
				desc="Ready-made services with sensible defaults: backups, health checks, HTTPS and resource limits are set up for you. Smart templates also know their app, for example WordPress gets caching and safe updates."
			/>
			<div className="mb-4 flex flex-wrap items-center gap-1.5">
				{cats.map((c) => (
					<a
						key={c}
						href={c === 'All' ? '#/templates' : `#/templates?c=${encodeURIComponent(c)}`}
						aria-current={c === cat ? 'page' : undefined}
						className={cn(
							'rounded-md px-2.5 py-1 text-[13px] font-medium',
							c === cat ? 'bg-foreground text-background' : 'border text-muted-foreground hover:bg-muted hover:text-foreground',
						)}
					>
						{c}
					</a>
				))}
				<div className="relative ml-auto w-full sm:w-56">
					<SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input value={q} onChange={(e) => setQ(e.target.value)} className="h-8 pl-8 text-[13px]" placeholder="Find a template" aria-label="Find a template" />
				</div>
			</div>
			{list.length === 0 ? (
				<EmptyState icon="ph-squares-four" title="No template matches" text="Any Docker image works too: choose New service, then Docker image." />
			) : (
				<div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
					{list.map(([n, c, ic]) => (
						<button key={n} type="button" onClick={() => setTpl(n)} className="flex items-start gap-3 rounded-xl border bg-card p-4 text-left transition hover:border-foreground/30">
							<span className="grid size-9 shrink-0 place-items-center rounded-md bg-muted">
								<Icon name={ic} className="size-5" />
							</span>
							<span className="min-w-0">
								<span className="block font-medium">{n}</span>
								<span className="text-[12px] text-muted-foreground">{c}</span>
							</span>
						</button>
					))}
				</div>
			)}
			{tpl && <NewServiceDialog key={tpl} open onOpenChange={(o) => !o && setTpl(null)} template={tpl} />}
		</>
	)
}
