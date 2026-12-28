// The settings engine and its page: one group at a time, the search over every group, Changed only,
// the changed dot and Reset, a group drawn as a form, and read-only lines shown as words.
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { GaugeIcon, UsersIcon } from 'lucide-react'
import { describe, expect, it, vi } from 'vitest'
import { TooltipProvider } from '@/components/ui/tooltip'
import { type Line, SettingLine, type SettingsSection } from '@/routes/settings/engine'
import { SettingsPane } from '@/routes/settings/settings-pane'

vi.mock('@tanstack/react-router', async (orig) => ({
	...(await orig<typeof import('@tanstack/react-router')>()),
	useNavigate: () => () => {},
}))

function pane(lines: Line[], more: SettingsSection[] = []) {
	const sections: SettingsSection[] = [{ id: 'one', name: 'One', icon: GaugeIcon, lines }, ...more]
	return render(
		<TooltipProvider>
			<SettingsPane
				of={{
					title: 'Test settings',
					name: 'Test',
					heading: 'Test settings',
					back: { name: 'Back to Test', href: '/t' },
				}}
				sections={sections}
				current="one"
				hrefFor={(id) => `/s/${id}`}
			/>
		</TooltipProvider>,
	)
}

const TWO: SettingsSection = {
	id: 'two',
	name: 'Two',
	icon: UsersIcon,
	lines: [{ k: 'b', label: 'Quiet hours', type: 'info', text: 'None' }],
}
const GONE: Line = {
	k: 'gone',
	label: 'Delete it',
	type: 'action',
	cta: 'Delete',
	danger: true,
	run: () => {},
}

describe('the settings engine', () => {
	it('a long info text cannot squeeze its label: the value has a width of its own and wraps (#1808)', () => {
		pane([
			{
				k: 'long',
				label: 'Visitors',
				type: 'info',
				text: 'Only the other parts of this app reach it, and nothing from outside does at all, ever.',
			},
		])
		const row = document.querySelector('[data-line]') as HTMLElement
		const text = within(row).getByText(/Only the other parts/)
		expect(row).toHaveClass('grid', 'grid-cols-field')
		expect(text.parentElement).toHaveClass('max-w-value', 'min-w-0')
		expect(text).toHaveClass('text-right', 'wrap-anywhere')
	})
	it('a note sits under its name and the control points at it (#1808)', () => {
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
		// The value first, then the note: the button's own name says only what it changes.
		expect(screen.getByRole('button', { name: 'Change Name' })).toHaveAccessibleDescription('x Note t.')
		expect(screen.getByRole('button', { name: 'Run it' })).toHaveAttribute('aria-describedby', id('Note a.'))
	})
	it('an info line keeps its value short and puts the explanation under the name, never where the value is (#1808)', () => {
		const long =
			'Stackstead keeps this much of the server free for it, so other apps cannot take it. '.repeat(3)
		pane([{ k: 'books', label: 'Set aside on the server', type: 'info', text: 'about 128 MB', note: long }])
		const row = document.querySelector('[data-line]') as HTMLElement
		const note = within(row).getByText(long.trim())
		const name = within(row).getByText('Set aside on the server')
		const valueSlot = within(row).getByText('about 128 MB').parentElement as HTMLElement
		expect(name.contains(note)).toBe(false)
		expect(valueSlot.contains(note)).toBe(false)
		expect(note).toHaveClass('max-w-help', 'wrap-anywhere')
		expect(within(row).getByText('about 128 MB')).toBeInTheDocument()
	})
	it('lists the groups as links, the open one current, one with a changed setting marked', () => {
		pane(
			[{ k: 'mem', label: 'Memory', type: 'number', value: 256, def: 512, save: async () => {} }],
			[TWO, { id: 'danger', name: 'Danger zone', icon: UsersIcon, danger: true, lines: [GONE] }],
		)
		const menu = screen.getByRole('navigation', { name: 'Settings menu' })
		const links = within(menu).getAllByRole('link')
		expect(links.map((a) => a.getAttribute('href'))).toEqual(['/s/one', '/s/two', '/s/danger'])
		expect(links[0]).toHaveAttribute('aria-current', 'page')
		expect(links[1]).not.toHaveAttribute('aria-current')
		expect(within(links[0]).getByRole('img', { name: 'changed' })).toBeInTheDocument()
		expect(within(links[1]).queryByRole('img')).not.toBeInTheDocument()
		// Danger zone is last and on its own, not one of the groups.
		const groups = within(menu).getByRole('list', { name: 'Groups' })
		expect(within(groups).queryByRole('link', { name: 'Danger zone' })).not.toBeInTheDocument()
	})

	it('shows one group at a time', () => {
		pane([{ k: 'a', label: 'Workspace name', type: 'info', text: 'Acme' }], [TWO])
		expect(screen.getByRole('region', { name: 'One' })).toBeInTheDocument()
		expect(screen.queryByRole('region', { name: 'Two' })).not.toBeInTheDocument()
	})

	it('Danger zone says to take care, naming what it belongs to', () => {
		render(
			<TooltipProvider>
				<SettingsPane
					of={{ title: 'T', name: 'Telema', heading: 'T', back: { name: 'Back', href: '/t' } }}
					sections={[{ id: 'danger', name: 'Danger zone', icon: UsersIcon, danger: true, lines: [GONE] }]}
					hrefFor={(id) => `/s/${id}`}
				/>
			</TooltipProvider>,
		)
		expect(screen.getByText(/^Review changes to Telema carefully\./)).toBeInTheDocument()
	})

	it('finds a setting across every group, each result opening its own, and says so when nothing matches', async () => {
		pane([{ k: 'a', label: 'Workspace name', type: 'info', text: 'Acme' }], [TWO])
		const box = screen.getByRole('searchbox', { name: 'Search all settings' })
		await userEvent.type(box, 'quiet')
		expect(screen.getByText('Quiet hours')).toBeInTheDocument()
		expect(screen.queryByText('Workspace name')).not.toBeInTheDocument()
		const hit = screen.getByRole('region', { name: 'Two' })
		expect(within(hit).getByRole('link', { name: 'Open' })).toHaveAttribute('href', '/s/two')
		await userEvent.type(box, 'zzz')
		expect(screen.getByText('No setting called that.')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Clear the search' }))
		expect(box).toHaveValue('')
		expect(screen.getByRole('region', { name: 'One' })).toBeInTheDocument()
	})

	it('finds a group that draws itself, by its name and by what it holds', async () => {
		pane(
			[{ k: 'a', label: 'Workspace name', type: 'info', text: 'Acme' }],
			[
				{
					id: 'people',
					name: 'People',
					icon: UsersIcon,
					tip: 'Who is in this workspace.',
					alias: ['Invitations'],
					custom: <p>the whole list</p>,
				},
			],
		)
		await userEvent.type(screen.getByRole('searchbox', { name: 'Search all settings' }), 'invitations')
		const hit = screen.getByRole('region', { name: 'People' })
		expect(within(hit).getByText('Who is in this workspace.')).toBeInTheDocument()
		expect(within(hit).getByRole('link', { name: 'Open' })).toHaveAttribute('href', '/s/people')
		expect(screen.queryByText('the whole list')).not.toBeInTheDocument()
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
		await userEvent.click(screen.getByRole('button', { name: /^Changed only/ }))
		expect(screen.getByText('Kept for')).toBeInTheDocument()
		expect(screen.queryByText('Every night at')).not.toBeInTheDocument()
		await userEvent.click(screen.getByRole('button', { name: 'Reset Kept for' }))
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
		await userEvent.click(screen.getByRole('button', { name: 'Changed only' }))
		expect(screen.getByText('Everything in Test is still on its default.')).toBeInTheDocument()
	})

	it('a line the server cannot do yet is greyed, marked Coming soon, and has no control', () => {
		const slack: Line = {
			k: 'slack',
			label: 'Slack',
			type: 'switch',
			value: false,
			soon: 'sending alerts to Slack.',
		}
		// A Settings page leaves it out; the line alone says it.
		const { unmount } = pane([slack, { k: 'a', label: 'Mail', type: 'info', text: 'On' }])
		expect(screen.queryByText('Slack')).not.toBeInTheDocument()
		unmount()
		render(
			<TooltipProvider>
				<SettingLine l={slack} />
			</TooltipProvider>,
		)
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

	it('a group drawn as a form saves what was edited, together, and Discard puts it back', async () => {
		const name = vi.fn(async () => {})
		const about = vi.fn(async () => {})
		render(
			<TooltipProvider>
				<SettingsPane
					of={{ title: 'T', name: 'Test', heading: 'T', back: { name: 'Back', href: '/t' } }}
					sections={[
						{
							id: 'one',
							name: 'General',
							heading: 'App identity',
							icon: GaugeIcon,
							form: true,
							lines: [
								{ k: 'name', label: 'App name', type: 'text', value: 'Telema', required: true, save: name },
								{ k: 'about', label: 'Description', type: 'text', value: '', save: about },
							],
						},
					]}
					hrefFor={(id) => `/s/${id}`}
				/>
			</TooltipProvider>,
		)
		expect(screen.getByRole('heading', { level: 2, name: 'App identity' })).toBeInTheDocument()
		const box = screen.getByRole('textbox', { name: 'App name' })
		const save = screen.getByRole('button', { name: 'Save changes' })
		expect(save).toBeDisabled()
		// A name cannot be empty.
		await userEvent.clear(box)
		expect(save).toBeDisabled()
		await userEvent.type(box, 'Other')
		await userEvent.click(screen.getByRole('button', { name: 'Discard' }))
		expect(box).toHaveValue('Telema')
		expect(save).toBeDisabled()
		await userEvent.type(screen.getByRole('textbox', { name: 'Description' }), 'Bookings')
		await userEvent.click(save)
		expect(about).toHaveBeenCalledWith('Bookings')
		expect(name).not.toHaveBeenCalled()
	})

	it('a field that was refused keeps what was typed', async () => {
		render(
			<TooltipProvider>
				<SettingsPane
					of={{ title: 'T', name: 'Test', heading: 'T', back: { name: 'Back', href: '/t' } }}
					sections={[
						{
							id: 'one',
							name: 'General',
							icon: GaugeIcon,
							form: true,
							lines: [
								{
									k: 'name',
									label: 'App name',
									type: 'text',
									value: 'Telema',
									save: async () => {
										throw new Error('That name is taken.')
									},
								},
							],
						},
					]}
					hrefFor={(id) => `/s/${id}`}
				/>
			</TooltipProvider>,
		)
		const box = screen.getByRole('textbox', { name: 'App name' })
		await userEvent.type(box, '2')
		await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
		expect(box).toHaveValue('Telema2')
		expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
	})
})

describe('a refused change', () => {
	it('keeps the box open with what was typed (#2429)', async () => {
		pane([
			{
				k: 'n',
				label: 'Its name',
				type: 'text',
				value: 'old',
				save: async () => {
					throw new Error('No spaces.')
				},
			},
		])
		await userEvent.click(screen.getByRole('button', { name: 'Change Its name' }))
		const box = screen.getByRole('textbox', { name: 'Its name' })
		await userEvent.clear(box)
		await userEvent.type(box, 'a long new name')
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		expect(await screen.findByRole('button', { name: 'Save' })).toBeEnabled()
		expect(screen.getByRole('textbox', { name: 'Its name' })).toHaveValue('a long new name')
	})
})
