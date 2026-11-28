// A small, safe Markdown renderer for text the assistant writes and the
// release notes the control server publishes. It draws bold, italic, inline
// code, bullet and numbered lists, headings, paragraphs and line breaks, and
// links only to https:// addresses or to a path inside the dashboard. Nothing
// is parsed as HTML and no images are drawn: the text is built as React
// elements, so anything that is not Markdown stays text.
import { Fragment, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

type Block =
	| { kind: 'p'; lines: string[] }
	| { kind: 'h'; text: string }
	| { kind: 'ul' | 'ol'; items: string[] }

/** Splits the text into blocks: headings, lists and paragraphs, with a blank line between them. */
function parseBlocks(src: string): Block[] {
	const out: Block[] = []
	let cur: Block | null = null
	for (const raw of src.replace(/\r\n?/g, '\n').split('\n')) {
		const line = raw.trim()
		if (line === '') {
			cur = null
			continue
		}
		const heading = /^#{1,6}\s+(.*)$/.exec(line)
		const bullet = /^[-*]\s+(.*)$/.exec(line)
		const numbered = /^\d+[.)]\s+(.*)$/.exec(line)
		if (heading) {
			cur = { kind: 'h', text: heading[1] }
			out.push(cur)
			cur = null
		} else if (bullet || numbered) {
			const kind = bullet ? 'ul' : 'ol'
			const item = (bullet ?? numbered)?.[1] ?? ''
			if (cur && (cur.kind === 'ul' || cur.kind === 'ol') && cur.kind === kind) cur.items.push(item)
			else {
				cur = { kind, items: [item] }
				out.push(cur)
			}
		} else if (cur?.kind === 'p') {
			cur.lines.push(line)
		} else {
			cur = { kind: 'p', lines: [line] }
			out.push(cur)
		}
	}
	return out
}

/**
 * The address a link may go to, or null when it must stay text: https://
 * addresses, and a path inside the dashboard ("/w1/activity", not "//host"
 * or "/\host", which browsers read as another site).
 */
export function safeHref(url: string): string | null {
	if (/^https:\/\//i.test(url)) {
		try {
			return new URL(url).protocol === 'https:' ? url : null
		} catch {
			return null
		}
	}
	return /^\/(?![/\\])/.test(url) ? url : null
}

// Code, bold, italic (an underscore pair only at word edges, so snake_case
// stays as it is) and links, found in the order they appear.
const INLINE =
	/`([^`\n]+)`|\*\*([^*\n]+)\*\*|\*([^*\s][^*\n]*?)\*|(?<!\w)_([^_\s][^_\n]*?)_(?!\w)|\[([^\]\n]+)\]\(([^)\s]+)\)/g

/** The inline parts of one line: code, bold, italic and links. */
function inline(text: string): ReactNode[] {
	const out: ReactNode[] = []
	let last = 0
	let n = 0
	for (const m of text.matchAll(INLINE)) {
		const at = m.index ?? 0
		if (at > last) out.push(text.slice(last, at))
		const key = n++
		if (m[1] !== undefined) {
			out.push(
				<code key={key} className="rounded bg-surface px-1 font-mono text-note">
					{m[1]}
				</code>,
			)
		} else if (m[2] !== undefined) {
			out.push(<strong key={key}>{m[2]}</strong>)
		} else if (m[3] !== undefined || m[4] !== undefined) {
			out.push(<em key={key}>{m[3] ?? m[4]}</em>)
		} else if (m[5] !== undefined) {
			const href = safeHref(m[6] ?? '')
			out.push(
				href ? (
					<a
						key={key}
						href={href}
						target={href.startsWith('https://') ? '_blank' : undefined}
						rel={href.startsWith('https://') ? 'noopener noreferrer' : undefined}
						className="font-medium text-ink underline decoration-line-strong underline-offset-2 hover:decoration-ink"
					>
						{m[5]}
					</a>
				) : (
					<Fragment key={key}>{m[5]}</Fragment>
				),
			)
		}
		last = at + m[0].length
	}
	if (last < text.length) out.push(text.slice(last))
	return out
}

/** Formatted text from Markdown: the assistant's answers and the release notes. */
export function Markdown({ text, className }: { text: string; className?: string }) {
	const blocks = parseBlocks(text)
	return (
		<div className={cn('grid gap-2', className)}>
			{blocks.map((b, i) => {
				// Blocks are only ever added in order, never reordered.
				const key = i
				if (b.kind === 'h') {
					return (
						<p key={key} className="text-tag font-medium tracking-wide text-ink-3 uppercase">
							{inline(b.text)}
						</p>
					)
				}
				if (b.kind === 'p') {
					return (
						<p key={key}>
							{b.lines.map((l, j) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: lines are only added in order
								<Fragment key={j}>
									{j > 0 && <br />}
									{inline(l)}
								</Fragment>
							))}
						</p>
					)
				}
				const List = b.kind === 'ul' ? 'ul' : 'ol'
				return (
					<List key={key} className={cn('space-y-0.5 pl-5', b.kind === 'ul' ? 'list-disc' : 'list-decimal')}>
						{b.items.map((item, j) => (
							// biome-ignore lint/suspicious/noArrayIndexKey: items are only added in order
							<li key={j}>{inline(item)}</li>
						))}
					</List>
				)
			})}
		</div>
	)
}
