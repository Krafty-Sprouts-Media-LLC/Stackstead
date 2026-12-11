// v6's settings engine: Find a setting, Only what I changed, the changed dot
// and Reset, Coming soon lines, and read-only lines shown as words.
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { GaugeIcon, UsersIcon } from 'lucide-react'
import { describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { type Line, SettingsPane, type SettingsSection } from '@/routes/settings/engine'

vi.mock('@tanstack/react-router', async (orig) => ({
	...(await orig<typeof import('@tanstack/react-router')>()),
	useNavigate: () => () => {},
}))

function pane(lines: Line[], more: SettingsSection[] = []) {
	const sections: SettingsSection[] = [{ id: 'one', name: 'One', icon: GaugeIcon, lines }, ...more]
	return render(
		<TooltipProvider>
			<SettingsPane sections={sections} current="one" hrefFor={(id) => `/s/${id}`} />
		</TooltipProvider>,
	)
}

describe('the settings engine', () => {
	it('a long info text cannot squeeze its label: the value is capped and the label keeps a share (#1808)', () => {
		pane([
			{
				k: 'long',
				label: 'Visitors',
				type: 'info',
				text: 'Only the other parts of this app reach it, and nothing from outside does at all, ever.',
			},
		])
		const row = document.querySelector('[data-line]') as HTMLElement
		const label = within(row).getByText('Visitors').parentElement?.parentElement as HTMLElement
		const value = within(row).getByText(/Only the other parts/).parentElement as HTMLElement
		// The drawing's value has no max-width (v7-match), so the label's share alone caps it.
		expect(value.className).not.toContain('max-w')
		expect(label.className).toContain('min-w-2/5')
		expect(within(row).getByText(/Only the other parts/).className).toContain('text-right')
	})
	it('a note sits close under its row and the control points at it (#1808)', () => {
		pane([
			{
				k: 'sw',
				label: 'Keep it',
				type: 'switch',
				value: true,
				save: async () => {},
				note: 'Why it is kept.',
			},
		])
		const row = document.querySelector('[data-line]') as HTMLElement
		expect(row.className).toContain('gap-y-1')
		expect(row.className).not.toMatch(/(^| )gap-4\.5/)
		const note = within(row).getByText('Why it is kept.')
		expect(note.id).toBeTruthy()
		expect(note.id).not.toContain(' ')
		expect(within(row).getByRole('switch')).toHaveAttribute('aria-describedby', note.id)
	})
	it('every kind of control points at the note (#1808)', () => {
		pane([
			{ k: 'n', label: 'Copies', type: 'number', value: 2, save: async () => {}, note: 'Note n.' },
			{ k: 't', label: 'Name', type: 'text', value: 'x', save: async () => {}, note: 'Note t.' },
			{ k: 'a', label: 'Go', type: 'action', cta: 'Run it', run: () => {}, note: 'Note a.' },
		])
		const id = (t: string) => screen.getByText(t).id
		expect(screen.getByRole('button', { name: 'More: Copies' })).toHaveAttribute(
			'aria-describedby',
			id('Note n.'),
		)
		expect(screen.getByRole('button', { name: 'Change Name' })).toHaveAttribute(
			'aria-describedby',
			id('Note t.'),
		)
		expect(screen.getByRole('button', { name: 'Run it' })).toHaveAttribute('aria-describedby', id('Note a.'))
	})
	it('an info line keeps its value short and puts the explanation under the label, never in the label or value slot (#1808)', () => {
		const long =
			'Stackstead keeps this much of the server free for it, so other apps cannot take it. '.repeat(3)
		pane([{ k: 'books', label: 'Set aside on the server', type: 'info', text: 'about 128 MB', note: long }])
		const row = document.querySelector('[data-line]') as HTMLElement
		const note = within(row).getByText(long.trim())
		const labelSlot = within(row).getByText('Set aside on the server').parentElement as HTMLElement
		const valueSlot = within(row).getByText('about 128 MB').parentElement as HTMLElement
		expect(labelSlot.contains(note)).toBe(false)
		expect(valueSlot.contains(note)).toBe(false)
		expect(note.className).toContain('basis-full')
		expect(within(row).getByText('about 128 MB')).toBeInTheDocument()
	})
	it('the section list stays in its column when a changed dot shows (no sideways scrollbar)', () => {
		// jsdom has no layout, so this pins the classes that stop the list from widening:
		// one track as wide as the column, and a label that gives way instead of pushing the dot out.
		pane([
			{
				k: 'mem',
				label: 'Memory',
				type: 'number',
				value: 256,
				def: 512,
				save: async () => {},
			},
		])
		const nav = screen.getByRole('navigation', { name: 'Sections' })
		expect(nav.className).toContain('lg:grid-cols-1')
		const link = within(nav).getByRole('link', { name: /One/ })
		expect(within(link).getByText('One').className).toContain('truncate')
		expect(within(link).getByRole('img', { name: '1 changed' })).toBeInTheDocument()
	})

	it('finds a setting across every section, and says so when nothing matches', async () => {
		pane(
			[{ k: 'a', label: 'Workspace name', type: 'info', text: 'Acme' }],
			[
				{
					id: 'two',
					name: 'Two',
					icon: UsersIcon,
					lines: [{ k: 'b', label: 'Quiet hours', type: 'info', text: 'None' }],
				},
			],
		)
		expect(screen.queryByText('Quiet hours')).not.toBeInTheDocument()
		await userEvent.type(screen.getByRole('textbox', { name: 'Find a setting' }), 'quiet')
		expect(screen.getByText('Quiet hours')).toBeInTheDocument()
		expect(screen.queryByText('Workspace name')).not.toBeInTheDocument()
		await userEvent.type(screen.getByRole('textbox', { name: 'Find a setting' }), 'zzz')
		expect(screen.getByText('No setting called that.')).toBeInTheDocument()
	})

	it('shows only what differs from its default, marked, with Reset putting the default back', async () => {
		const save = vi.fn(async () => {})
		pane([
			{
				k: 'keep',
				label: 'Kept for',
				type: 'pick',
				value: 14,
				def: 7,
				opts: [
					[7, '7 nights'],
					[14, '14 nights'],
				],
				save,
			},
			{
				k: 'same',
				label: 'Every night at',
				type: 'pick',
				value: '03:00',
				def: '03:00',
				opts: [['03:00', '03:00']],
				save,
			},
		])
		expect(screen.getByRole('img', { name: 'Changed from the default' })).toBeInTheDocument()
		await userEvent.click(screen.getByRole('switch'))
		expect(screen.getByText('Kept for')).toBeInTheDocument()
		expect(screen.queryByText('Every night at')).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Reset' }))
		expect(save).toHaveBeenCalledWith(7)
	})

	it('says when nothing differs from its defaults', async () => {
		pane([
			{
				k: 'same',
				label: 'Every night at',
				type: 'pick',
				value: '03:00',
				def: '03:00',
				opts: [['03:00', '03:00']],
			},
		])
		await userEvent.click(screen.getByRole('switch'))
		expect(screen.getByText('Everything here is still on its default.')).toBeInTheDocument()
	})

	it('a line the server cannot do yet is greyed, marked Coming soon, and has no control', () => {
		pane([{ k: 'slack', label: 'Slack', type: 'switch', value: false, soon: 'sending alerts to Slack.' }])
		const line = screen.getByText('Slack').closest('[id="set-slack"]') as HTMLElement
		expect(within(line).getByText('Coming soon')).toBeInTheDocument()
		expect(within(line).queryByRole('switch')).not.toBeInTheDocument()
		expect(line).toHaveClass('opacity-60')
	})

	it('a line the person may not change is words, not a control, and says why', () => {
		pane([
			{
				k: 'on',
				label: 'The assistant',
				type: 'switch',
				value: true,
				readonly: 'Owners and admins change it.',
				save: async () => {},
			},
		])
		const line = screen.getByText('The assistant').closest('[id="set-on"]') as HTMLElement
		expect(within(line).queryByRole('switch')).not.toBeInTheDocument()
		expect(within(line).getByText('On')).toBeInTheDocument()
		expect(within(line).getByRole('note')).toHaveAccessibleName(/Owners and admins change it/)
	})

	it('a text line changes in place, and saves on Save', async () => {
		const save = vi.fn(async () => {})
		pane([{ k: 'name', label: 'Workspace name', type: 'text', value: 'Acme', save }])
		await userEvent.click(screen.getByRole('button', { name: 'Change Workspace name' }))
		const box = screen.getByRole('textbox', { name: 'Workspace name' })
		await userEvent.clear(box)
		await userEvent.type(box, 'Krafty Sprouts')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		expect(save).toHaveBeenCalledWith('Krafty Sprouts')
	})
})
