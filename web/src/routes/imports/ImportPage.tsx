// One move from Dokploy (redesign/v10-refresh migrations.js #/move/<id>): the step you are on, open:
// the SSH line and the server's identity for each Dokploy server, what was found before anything
// moves, copying and comparing, switching one service at a time with its DNS records, and letting
// Dokploy go; the source's report, which opens below; and beside it the five steps, what was copied
// and when it started. It polls every 5 seconds while something copies or switches. There is no
// switching back: Dokploy keeps running untouched, and where a domain points is the owner's choice.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { type Grade, type Move, moveQuery, reportURL } from '@/api/imports'
import { FactRows } from '@/components/fact-rows'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { buttonVariants } from '@/components/ui/button'
import { when } from '@/lib/format'
import { Finish } from '@/routes/imports/steps/Finish'
import { Hosts } from '@/routes/imports/steps/Hosts'
import { Moving } from '@/routes/imports/steps/Moving'
import { BECOMES, GRADES, gradeWord, Report } from '@/routes/imports/steps/Report'
import { useWorkspace } from '@/workspace'
import { Block, Fold, hostOf, MoveGrid, MovePage, Unit } from './pieces'

/** Whether every service is switched or left behind. */
export const settled = (m: Move) =>
	m.items.some((i) => i.serviceId) &&
	m.items.every((i) => !i.serviceId || i.state === 'switched' || i.state === 'stays')

export const MOVE_STEPS = ['Connect', 'Review source', 'Compare copies', 'Switch services', 'Finish'] as const

/** Where a move is on its five steps: each step before it is done. */
export function moveStep(m: Move): number {
	const confirmed = m.hosts.length > 0 && m.hosts.every((h) => h.confirmedAt)
	if (m.state === 'finished') return 5
	if (m.state === 'connected' || !confirmed) return 0
	if (m.state === 'planned') return 1
	if (settled(m)) return 4
	// Copying until every service's data is across; then switching.
	const copying = m.items.some((i) => i.serviceId && (i.state === 'planned' || i.state === 'copying'))
	return copying ? 2 : 3
}

const mb = (b: number) =>
	b >= 1024 ** 3 ? `${(b / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(b / 1024 ** 2))} MB`

const GRADE_ICON: Record<Grade, [GlyphName, 'ok' | 'brand' | 'warn' | 'off']> = {
	comes: ['okc', 'ok'],
	note: ['info', 'brand'],
	step: ['warn', 'warn'],
	stays: ['minus', 'off'],
}

export function ImportPage({ id }: { id: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const q = useQuery({ ...moveQuery(ws, id), enabled: !!ws })
	const m = q.data
	const back = (
		<Go
			href={`/${ws}/imports`}
			data-match="back"
			className="mb-4 inline-flex items-center gap-1.5 text-more text-ink-2 hover:text-ink"
		>
			<Glyph name="left" size="sm" />
			All migrations
		</Go>
	)
	if (!m)
		return (
			<MovePage
				back={back}
				title="Dokploy migration"
				lead={q.error ? `This move could not be read. ${q.error.message}` : 'Looking at the move…'}
			/>
		)
	const step = moveStep(m)
	const cancelled = m.state === 'cancelled'
	const host = hostOf(m.dokployUrl)
	return (
		<MovePage
			back={back}
			title={m.projectName ?? 'A project'}
			lead={m.targetAddress ? `${host} to ${m.targetAddress}` : `From ${host}`}
			action={
				m.items.length > 0 && (
					<a href={reportURL(ws, m.id)} className={buttonVariants({ variant: 'outline' })}>
						<Glyph name="download" size="sm" />
						Download report
					</a>
				)
			}
		>
			<MoveGrid side={<Progress m={m} step={step} />}>
				{cancelled ? (
					<Block title="This move was cancelled" lead="Its keys are forgotten. Nothing changed on Dokploy." />
				) : (
					<>
						{step === 0 && <Hosts ws={ws} m={m} />}
						{step === 1 && <Report ws={ws} m={m} />}
						{/* One place, so what Finish says stays when the move turns finished. */}
						{step >= 4 && <Finish ws={ws} m={m} />}
						{step >= 2 && step < 5 && <Moving ws={ws} m={m} />}
					</>
				)}
				{m.items.length > 0 && <SourceReport m={m} open={step === 1} />}
			</MoveGrid>
		</MovePage>
	)
}

function Progress({ m, step }: { m: Move; step: number }) {
	const cancelled = m.state === 'cancelled'
	const copied = m.items.filter((i) => i.serviceId && i.sizeBytes > 0 && i.copiedAt)
	return (
		<Block title="Migration progress" aside match="progress">
			{!cancelled && (
				<ol aria-label="Steps">
					{MOVE_STEPS.map((s, i) => (
						<Unit
							key={s}
							icon={i < step ? 'okc' : i === step ? 'arrow' : 'minus'}
							tone={i < step ? 'ok' : 'brand'}
							current={i === step}
							name={
								<>
									{s}
									{i < step && <span className="sr-only">, done</span>}
								</>
							}
						/>
					))}
				</ol>
			)}
			<div className="mt-4">
				<FactRows
					rows={[
						['Dokploy', m.version],
						...(m.targetAddress ? [['Moves to', m.targetAddress] as [string, ReactNode]] : []),
						...copied.map((i) => [i.name, mb(i.sizeBytes)] as [string, ReactNode]),
					]}
				/>
				<p data-match="started" className="mt-3.5 text-more leading-start text-ink-2">
					Started {when(m.createdAt)}. Every step is in Activity.
				</p>
			</div>
		</Block>
	)
}

/** What was found on Dokploy: each thing, how it comes over, and why. Open while you decide, kept after. */
function SourceReport({ m, open }: { m: Move; open: boolean }) {
	const order = (g: string) => GRADES.findIndex((x) => x.grade === g)
	const items = [...m.items].sort((a, b) => order(a.grade) - order(b.grade))
	return (
		<Fold
			title={`Source report · ${m.items.length} ${m.items.length === 1 ? 'item' : 'items'}`}
			open={open}
			match="report"
		>
			<ul aria-label="Source report">
				{items.map((i, n) => {
					const [icon, tone] = GRADE_ICON[i.grade] ?? GRADE_ICON.note
					return (
						<Unit
							key={i.id}
							icon={icon}
							tone={tone}
							end={n === items.length - 1}
							name={
								<>
									{i.name} <span className="font-normal text-ink-3">{i.kind}</span>
								</>
							}
							right={
								<span className="shrink-0 text-note text-ink-3 @max-move-xs/page:hidden">
									{gradeWord(i.grade)}
								</span>
							}
						>
							<span className="block">
								{i.grade === 'stays' ? 'Left behind' : (BECOMES[i.becomes] ?? 'Copied with its service')}
							</span>
							{i.note && <span className="block">{i.note}</span>}
						</Unit>
					)
				})}
			</ul>
		</Fold>
	)
}
