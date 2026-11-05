// Shows an action's steps as they run (demo v2's runSteps): pending, running,
// done. Every action in Stackstead shows what it is doing, step by step.
import { CircleCheckIcon, CircleIcon, LoaderCircleIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { cn } from '@/lib/utils'

/** Runs through steps with a short delay each; calls onDone at the end. */
export function StepRunner({ steps, onDone, delay = 650 }: { steps: string[]; onDone?: () => void; delay?: number }) {
	const [at, setAt] = useState(0)
	useEffect(() => {
		if (at >= steps.length) {
			onDone?.()
			return
		}
		const t = setTimeout(() => setAt((a) => a + 1), delay + Math.random() * 400)
		return () => clearTimeout(t)
	}, [at, steps.length, delay, onDone])
	return (
		<ol className="space-y-2" aria-live="polite">
			{steps.map((s, i) => {
				const state = i < at ? 'done' : i === at ? 'run' : 'todo'
				return (
					<li
						key={s}
						className={cn(
							'flex items-start gap-2 text-[13px]',
							state === 'todo' && 'text-muted-foreground',
							state === 'run' && 'font-medium',
						)}
					>
						{state === 'done' ? (
							<CircleCheckIcon className="mt-0.5 size-4 shrink-0 text-emerald-500" />
						) : state === 'run' ? (
							<LoaderCircleIcon className="mt-0.5 size-4 shrink-0 animate-spin text-cobalt-500" />
						) : (
							<CircleIcon className="mt-0.5 size-4 shrink-0" />
						)}
						<span>{s}</span>
					</li>
				)
			})}
		</ol>
	)
}
