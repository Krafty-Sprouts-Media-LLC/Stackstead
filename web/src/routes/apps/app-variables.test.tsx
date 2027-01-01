// biome-ignore-all lint/suspicious/noTemplateCurlyInString: the strings are ${NAME} references a person types, not templates
// The Variables tab, rendered (#975, #970, #969): the groups and what each row
// says (where it comes from, its own over a shared one, what it was), the
// warnings, Change as a real form, Undo, Remove, Reveal, the role gate, Add
// (one name, and a whole .env pasted) and Edit as .env. A viewer never reaches
// this tab (the router keeps Variables to developers and above).
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/types'
import { ME, mockApi, type Reply, renderAt } from '@/test/app'
import { addressAtNextDeploy, keptAsText, namesFirst, sourceOf } from './AppVariables'

const W = '/api/v1/workspaces/w1'

// The words a toast says, read from the call: sonner's own box is not drawn here.
vi.mock('sonner', async (real) => {
	const m = await real<typeof import('sonner')>()
	return { ...m, toast: Object.assign(vi.fn(), m.toast) }
})

afterEach(() => {
	cleanup()
	vi.mocked(toast).mockClear()
})

const svc = (id: string, name: string, kind = 'app') => ({
	id,
	name,
	kind,
	status: 'running',
	image: 'x',
	tag: 'v1',
	groupId: null,
})
const mapPart = (id: string, name: string, role: string, over = {}) => ({
	id,
	name,
	kind: role === 'database' ? 'database' : 'app',
	role,
	replicas: 1,
	status: 'running',
	port: role === 'web' ? 3000 : 0,
	public: role === 'web',
	domains: [],
	memBytes: 0,
	limitBytes: 0,
	cpuPct: null,
	reaches: [],
	...over,
})
const project = {
	id: 'p1',
	name: 'Telema',
	createdAt: '2026-11-01T10:00:00Z',
	environments: [
		{
			id: 'e1',
			name: 'production',
			serverId: 'sv1',
			serverName: 'edge-01',
			services: [svc('web', 'web'), svc('worker', 'worker'), svc('pg', 'PostgreSQL 18', 'database')],
		},
	],
}
const v = (id: string, name: string, over = {}) => ({
	id,
	name,
	serviceId: null,
	scope: 'all',
	secret: false,
	set: true,
	value: '',
	version: 1,
	...over,
})
const VARS = [
	v('v-need', 'GOOGLE_CLIENT_ID', { set: false }),
	v('v-secret', 'BETTER_AUTH_SECRET', { secret: true, value: undefined }),
	v('v-bucket', 'S3_BUCKET', { value: 'telema-files', pending: 'changed' }),
	v('v-log', 'LOG_LEVEL', { value: 'info' }),
	v('v-log-w', 'LOG_LEVEL', { value: 'debug', serviceId: 'worker', scope: 'part' }),
	v('v-local', 'REDIS_HOST', { value: 'localhost:6379' }),
	v('v-public', 'PUBLIC_URL', { value: 'https://other.example.com', pending: 'added' }),
	v('v-old', 'OLD_FLAG', { value: '1', pending: 'deleted' }),
	v('v-ex', 'S3_REGION', { value: 'auto', fromExample: true }),
	v('v-weak', 'DB_NAME', { secret: true, value: undefined, weak: 'name' }),
	v('v-short', 'ADMIN_PIN', { secret: true, value: undefined, weak: 'short' }),
]
const AUTO = [
	{ name: 'DATABASE_URL', source: 'automatic', secret: true },
	{ name: 'PORT', source: 'automatic', value: '3000' },
]

const MAP = {
	environment: { id: 'e1', name: 'production', serverId: 'sv1', serverName: 'edge-01' },
	environments: [{ id: 'e1', name: 'production' }],
	parts: [
		mapPart('web', 'web', 'web'),
		mapPart('worker', 'worker', 'worker'),
		mapPart('pg', 'PostgreSQL 18', 'database'),
	],
}

/** The API for a person with role, on Telema's Variables. */
function api(role: Role, extra: Record<string, Reply | ((b: unknown) => Reply)> = {}) {
	return mockApi({
		'GET /api/v1/setup/status': { body: { needed: false } },
		'GET /api/v1/me': { body: { user: ME.user, workspaces: [{ id: 'w1', name: 'Harbour & Pine', role }] } },
		[`GET ${W}/projects`]: { body: { projects: [project] } },
		[`GET ${W}/projects/p1/map`]: { body: MAP },
		[`GET ${W}/projects/p1/map?env=e1`]: { body: MAP },
		[`GET ${W}/projects/p1/notes`]: { body: { notes: [] } },
		[`GET ${W}/environments/e1/variables`]: { body: { variables: VARS } },
		[`GET ${W}/environments/e1/staged`]: {
			body: {
				changes: [
					{
						id: 'v-bucket',
						kind: 'variable',
						serviceId: null,
						target: 'S3_BUCKET',
						change: 'changed',
						before: 'telema-local',
						after: 'telema-files',
					},
				],
			},
		},
		[`GET ${W}/services/web/variables`]: { body: { variables: AUTO } },
		[`GET ${W}/services/worker/variables`]: { body: { variables: AUTO.slice(0, 1) } },
		...extra,
	})
}

const open = async () => {
	renderAt('/w1/apps/p1/variables')
	await screen.findByRole('region', { name: 'Yours' })
}
const row = (name: string) => screen.getAllByText(name, { selector: 'p' })[0].closest('li') as HTMLElement

describe('what the list says', () => {
	it('says when the variables could not be read, with the server’s words', async () => {
		api('developer', {
			[`GET ${W}/environments/e1/variables`]: {
				status: 500,
				body: { error: 'The database is not answering.' },
			},
		})
		renderAt('/w1/apps/p1/variables')
		expect(
			await screen.findByText(/The variables could not be read/, {}, { timeout: 8000 }),
		).toBeInTheDocument()
	})

	it('keeps password managers out of every box: add, find, needs, change and .env', async () => {
		api('admin')
		await open()
		const guarded = (box: HTMLElement) => {
			expect(box).toHaveAttribute('data-lpignore', 'true')
			expect(box).toHaveAttribute('data-1p-ignore')
			expect(box).toHaveAttribute('data-bwignore')
			expect(box).toHaveAttribute('data-form-type', 'other')
		}
		guarded(screen.getByRole('textbox', { name: 'Name' }))
		guarded(screen.getByRole('textbox', { name: 'Value' }))
		guarded(screen.getByRole('textbox', { name: 'Find a variable' }))
		const needs = within(screen.getByRole('region', { name: 'Needs a value' }))
		const needBoxes = needs.getAllByRole('textbox', { name: /^Value for / })
		expect(needBoxes.length).toBeGreaterThan(0)
		for (const box of needBoxes) guarded(box)
		await userEvent.click(screen.getAllByRole('button', { name: 'Change LOG_LEVEL' })[0])
		guarded(screen.getByRole('textbox', { name: 'New value for LOG_LEVEL' }))
		await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
		await userEvent.click(await screen.findByRole('radio', { name: '.env file' }))
		guarded(screen.getByRole('textbox', { name: 'The .env file' }))
	})

	it('gives Set by Stackstead rows their own columns, and says where each value comes from', async () => {
		api('developer')
		await open()
		const auto = within(screen.getByRole('region', { name: 'Set by Stackstead' }))
		const db = row('DATABASE_URL')
		expect(within(db).getByText('••••••••••••')).toBeInTheDocument()
		expect(within(db).getByLabelText('Kept by Stackstead')).toBeInTheDocument()
		expect(within(db).getByRole('link', { name: 'PostgreSQL 18' })).toHaveAttribute(
			'href',
			'/w1/apps/p1/settings?part=PostgreSQL%2018',
		)
		expect(db).toHaveTextContent('From PostgreSQL 18')
		expect(auto.getByText('3000')).toBeInTheDocument()
		// PORT reaches only the part with a port, so it says so.
		expect(row('PORT')).toHaveTextContent(/web$/)
		expect(document.body).not.toHaveTextContent('web only')
	})

	it('shows each value Stackstead sets with its parts when they differ', async () => {
		const own = (value: string) => ({
			body: { variables: [{ name: 'STACKSTEAD_PART', source: 'automatic', value }] },
		})
		api('developer', {
			[`GET ${W}/services/web/variables`]: own('web'),
			[`GET ${W}/services/worker/variables`]: own('jobs'),
		})
		await open()
		await userEvent.click(await screen.findByRole('button', { name: '2 values of STACKSTEAD_PART' }))
		expect(within(row('STACKSTEAD_PART')).getByText('jobs').closest('li')).toHaveTextContent('worker')
	})

	it('gives a name one row, and opens to each value with the parts that read it (#2478)', async () => {
		api('developer')
		await open()
		expect(screen.getAllByText('LOG_LEVEL', { selector: 'p' })).toHaveLength(1)
		const line = row('LOG_LEVEL')
		expect(line).toHaveTextContent('By part')
		expect(within(line).queryByText('debug')).toBeNull()
		await userEvent.click(within(line).getByRole('button', { name: '2 values of LOG_LEVEL' }))
		expect(within(line).getByText('info').closest('li')).toHaveTextContent(/^web/)
		expect(within(line).getByText('debug').closest('li')).toHaveTextContent(/^worker/)
		// One value for all is said in two words.
		expect(row('REDIS_HOST')).toHaveTextContent('Every part')
	})

	it('one part’s view shows what that part reads, and which value is its own', async () => {
		api('developer')
		await open()
		// Only the parts that read variables are offered: the database is not.
		const bar = within(screen.getByRole('navigation', { name: 'Which part' }))
		expect(bar.getAllByRole('link').map((a) => a.querySelector('b')?.textContent)).toEqual([
			'All of Telema',
			'web',
			'worker',
		])
		await userEvent.click(bar.getByRole('link', { name: /^worker/ }))
		await screen.findByText('Its own, in place of the value for every part')
		expect(row('REDIS_HOST')).toHaveTextContent('Set for every part')
		// A new one starts on the part being looked at.
		expect(screen.getByRole('combobox', { name: 'Goes to' })).toHaveValue('worker')
		expect(screen.getAllByText('LOG_LEVEL')).toHaveLength(1)
		expect(screen.getByText('debug')).toBeInTheDocument()
		expect(screen.queryByText('info')).not.toBeInTheDocument()
	})

	it('names what a part needs and nothing gives it, and takes one off the list (#2201)', async () => {
		const settings = { requiredVars: ['DATABASE_URL', 'GOOGLE_CLIENT_ID', 'OLD_API_KEY'] }
		const calls = api('developer', {
			[`GET ${W}/services/web`]: { body: { id: 'web', name: 'web', settings } },
			[`PUT ${W}/services/web/required-vars`]: { body: { requiredVars: [] } },
		})
		await open()
		const needs = screen.getByRole('region', { name: 'Needs a value' })
		// DATABASE_URL is given, and GOOGLE_CLIENT_ID is in the list already, once.
		expect(await within(needs).findByText('Needed by web')).toBeInTheDocument()
		expect(within(needs).getAllByRole('listitem')).toHaveLength(2)
		fireEvent.click(within(needs).getByRole('button', { name: 'Not needed' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path === `${W}/services/web/required-vars`)?.body).toEqual({
				names: ['DATABASE_URL', 'GOOGLE_CLIENT_ID'],
			}),
		)
	})

	it('shows a staged row with what it was, and Needs a value with Deploy waits', async () => {
		api('developer')
		await open()
		await waitFor(() =>
			expect(row('S3_BUCKET')).toHaveTextContent('Waits for the next deployment. It was telema-local.'),
		)
		expect(row('PUBLIC_URL')).toHaveTextContent('Waits for the next deployment.')
		expect(row('OLD_FLAG')).toHaveTextContent('Goes with the next deployment.')
		expect(screen.getByRole('region', { name: 'Needs a value' })).toHaveTextContent(
			/a value before .+ can deploy/,
		)
	})

	// A secret that is the app's own name is not hidden in logs (#1158): say so where it is set.
	it('flags a weak secret where it is set', async () => {
		api('developer')
		await open()
		expect(row('DB_NAME')).toHaveTextContent('is the app’s own name, so it is not hidden in the logs')
		expect(row('ADMIN_PIN')).toHaveTextContent('is a short secret')
		expect(row('BETTER_AUTH_SECRET')).not.toHaveTextContent('short secret')
	})

	it('warns about localhost, and when yours replaces one Stackstead sets', async () => {
		api('developer')
		await open()
		expect(within(row('REDIS_HOST')).getByText(/points at/)).toHaveTextContent('only the part itself')
		expect(row('PUBLIC_URL')).toHaveTextContent(
			'Stackstead already sets PUBLIC_URL. Yours replaces it for every part, and it stops following the app’s address.',
		)
		// The note goes under the row, not inside it: beside the value it left
		// the value one letter wide (#1060).
		const line = within(row('PUBLIC_URL'))
			.getByText('https://other.example.com')
			.closest('[data-row]') as HTMLElement
		expect(line).not.toHaveTextContent('Stackstead already sets')
		// The Add form says it before it is saved.
		await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'DATABASE_URL')
		expect(screen.getByText(/Stackstead already sets DATABASE_URL from PostgreSQL 18/)).toBeInTheDocument()
	})
})

describe('the panel’s address (#1689)', () => {
	it('says Stackstead sets STACKSTEAD_PANEL_URL from the panel’s address, on any app', () => {
		expect(sourceOf('STACKSTEAD_PANEL_URL', [])).toEqual({
			text: 'The panel’s address',
			follows: 'the panel’s address',
		})
	})
})

describe('Mail', () => {
	const mail = {
		on: false,
		ready: true,
		provider: 'x',
		from: '',
		framework: 'laravel',
		own: [],
		line: 'Off.',
	}
	it('shows no Mail section until a part’s mail is read, so no names stand empty', async () => {
		api('developer')
		await open()
		expect(screen.queryByRole('region', { name: 'Mail' })).not.toBeInTheDocument()
	})
	it('names each part when several can send', async () => {
		api('developer', {
			[`GET ${W}/services/web/mail`]: { body: mail },
			[`GET ${W}/services/worker/mail`]: { body: mail },
		})
		await open()
		const sec = within(await screen.findByRole('region', { name: 'Mail' }))
		expect(await sec.findAllByRole('switch')).toHaveLength(2)
		expect(sec.getByText('worker')).toBeInTheDocument()
		// One card: its title and the shared sentence are said once (#2104).
		expect(sec.getAllByText('Send email through the workspace’s mail')).toHaveLength(1)
		expect(sec.getAllByText('Off.')).toHaveLength(1)
	})
	it('keeps a sentence that differs, and your own variable, under their part', async () => {
		api('developer', {
			[`GET ${W}/services/web/mail`]: {
				body: { ...mail, on: true, own: ['SMTP_HOST'], line: 'web has its own.' },
			},
			[`GET ${W}/services/worker/mail`]: { body: mail },
		})
		await open()
		const sec = within(await screen.findByRole('region', { name: 'Mail' }))
		const web = (await sec.findByText('web has its own.')).closest('li') as HTMLElement
		expect(web).toHaveTextContent('Your SMTP_HOST replaces the workspace’s.')
		expect(sec.getByText('Off.').closest('li')).toHaveTextContent('worker')
	})
	it('says once where to add a key when there is none', async () => {
		const none = { ...mail, ready: false, line: 'Add a key for apps in Settings, Mail' }
		api('developer', {
			[`GET ${W}/services/web/mail`]: { body: none },
			[`GET ${W}/services/worker/mail`]: { body: none },
		})
		await open()
		const sec = within(await screen.findByRole('region', { name: 'Mail' }))
		expect(sec.getAllByRole('link', { name: 'Settings, Mail' })).toHaveLength(1)
		for (const x of await sec.findAllByRole('switch')) expect(x).toHaveAttribute('aria-disabled', 'true')
	})
})

describe('All, Secrets and Pending', () => {
	it('counts each, and shows only those chosen', async () => {
		api('developer')
		await open()
		await userEvent.click(await screen.findByRole('radio', { name: 'Pending · 3' }))
		expect(screen.getByText('S3_BUCKET', { selector: 'p' })).toBeInTheDocument()
		expect(screen.queryByText('LOG_LEVEL', { selector: 'p' })).toBeNull()
		expect(screen.queryByRole('region', { name: 'Set by Stackstead' })).toBeNull()
		await userEvent.click(screen.getByRole('radio', { name: /^Secrets/ }))
		expect(screen.getByText('BETTER_AUTH_SECRET', { selector: 'p' })).toBeInTheDocument()
		expect(screen.getByText('DATABASE_URL', { selector: 'p' })).toBeInTheDocument()
		expect(screen.queryByText('S3_BUCKET', { selector: 'p' })).toBeNull()
	})
})

describe('Change, Undo and Remove', () => {
	const SET = `${W}/environments/e1/variables/set-for`
	const sent = (calls: ReturnType<typeof api>) => calls.find((c) => c.path === SET)?.body

	it('changes a value in a real form: Enter saves it for the parts that had it', async () => {
		const calls = api('developer', { [`POST ${SET}`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change REDIS_HOST' }))
		for (const p of ['web', 'worker']) expect(screen.getByRole('checkbox', { name: p })).toBeChecked()
		const field = screen.getByRole('textbox', { name: 'New value for REDIS_HOST' })
		expect(field).toHaveValue('localhost:6379')
		await userEvent.clear(field)
		await userEvent.type(field, 'cache{Enter}')
		await waitFor(() =>
			expect(sent(calls)).toEqual({
				name: 'REDIS_HOST',
				value: 'cache',
				secret: false,
				parts: ['web', 'worker'],
				shown: ['web', 'worker'],
			}),
		)
		await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
	})

	it('one press gives every part one value, and says what each has now', async () => {
		const calls = api('developer', { [`POST ${SET}`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change LOG_LEVEL' }))
		const panel = within(screen.getByRole('dialog'))
		expect(panel.getAllByText('Has a value')).toHaveLength(2)
		await userEvent.type(panel.getByRole('textbox'), 'warn')
		await userEvent.click(panel.getByRole('checkbox', { name: 'web' }))
		await userEvent.click(panel.getByRole('checkbox', { name: 'worker' }))
		await userEvent.click(panel.getByRole('button', { name: 'Save' }))
		expect(panel.getByText('Choose at least one part.')).toBeInTheDocument()
		expect(sent(calls)).toBeUndefined()
		await userEvent.click(panel.getByRole('checkbox', { name: 'worker' }))
		await userEvent.click(panel.getByRole('button', { name: 'Save' }))
		await waitFor(() => expect(sent(calls)).toMatchObject({ value: 'warn', parts: ['worker'] }))
	})

	it('a refused change stays open with the server’s words', async () => {
		api('developer', {
			[`POST ${SET}`]: { status: 400, body: { error: { message: 'The app’s parts changed.' } } },
		})
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change REDIS_HOST' }))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		expect(
			await within(screen.getByRole('dialog')).findByText('The app’s parts changed.'),
		).toBeInTheDocument()
	})

	it('a new secret is asked for, never saved empty', async () => {
		const calls = api('developer', { [`POST ${SET}`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change BETTER_AUTH_SECRET' }))
		await userEvent.click(screen.getByRole('button', { name: 'Save' }))
		expect(screen.getByText('Paste the new value.')).toBeInTheDocument()
		expect(sent(calls)).toBeUndefined()
	})

	it('a value limited to some parts is saved with the parts the form showed, so one added since keeps it (#1244)', async () => {
		const calls = api('developer', {
			[`GET ${W}/environments/e1/variables`]: {
				body: {
					variables: [...VARS, v('v-lim', 'APP_NAME', { value: 'shop', scope: 'parts', limitedTo: ['web'] })],
				},
			},
			[`POST ${SET}`]: { body: {} },
		})
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change APP_NAME' }))
		expect(screen.getByText('Has none')).toBeInTheDocument()
		const field = screen.getByRole('textbox', { name: 'New value for APP_NAME' })
		await userEvent.clear(field)
		await userEvent.type(field, 'shop2{Enter}')
		await waitFor(() =>
			expect(sent(calls)).toEqual({
				name: 'APP_NAME',
				value: 'shop2',
				secret: false,
				parts: ['web'],
				shown: ['web', 'worker'],
			}),
		)
	})

	it('keeps a part’s own value tied to that part when it is changed', async () => {
		const calls = api('developer', { [`POST ${SET}`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: '2 values of LOG_LEVEL' }))
		await userEvent.click(screen.getByRole('button', { name: 'Change LOG_LEVEL for worker' }))
		expect(screen.getByRole('checkbox', { name: 'web' })).not.toBeChecked()
		await userEvent.type(screen.getByRole('textbox', { name: 'New value for LOG_LEVEL' }), '!{Enter}')
		await waitFor(() => expect(sent(calls)).toMatchObject({ value: 'debug!', parts: ['worker'] }))
	})

	it('Remove on one of several values takes only that one, and says which part loses it', async () => {
		const calls = api('developer', { [`DELETE ${W}/variables/v-log-w`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: '2 values of LOG_LEVEL' }))
		await userEvent.click(screen.getByRole('button', { name: 'Change LOG_LEVEL for worker' }))
		await userEvent.click(screen.getByRole('button', { name: 'Remove it' }))
		const dlg = await screen.findByRole('alertdialog')
		expect(dlg).toHaveTextContent('worker loses this value.')
		await userEvent.click(within(dlg).getByRole('button', { name: 'Remove' }))
		await waitFor(() =>
			expect(calls.filter((c) => c.method === 'DELETE').map((c) => c.path)).toEqual([
				`${W}/variables/v-log-w`,
			]),
		)
	})

	it('Undo drops only that staged change', async () => {
		const calls = api('developer', {
			[`POST ${W}/environments/e1/staged/discard`]: { body: { discarded: 1 } },
		})
		await open()
		await userEvent.click(within(row('S3_BUCKET')).getByRole('button', { name: 'Undo S3_BUCKET' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/staged/discard'))?.body).toEqual({ ids: ['v-bucket'] }),
		)
		// A staged row offers Undo, not Change.
		expect(
			within(row('S3_BUCKET')).queryByRole('button', { name: 'Change S3_BUCKET' }),
		).not.toBeInTheDocument()
		// Removed, not live yet, can be undone too.
		expect(within(row('OLD_FLAG')).getByRole('button', { name: 'Undo OLD_FLAG' })).toBeInTheDocument()
	})

	it('a new variable, never live, offers Remove, which drops it (#1060)', async () => {
		const calls = api('developer', {
			[`POST ${W}/environments/e1/staged/discard`]: { body: { discarded: 1, pending: 2 } },
		})
		await open()
		expect(
			within(row('PUBLIC_URL')).queryByRole('button', { name: 'Undo PUBLIC_URL' }),
		).not.toBeInTheDocument()
		await userEvent.click(within(row('PUBLIC_URL')).getByRole('button', { name: 'Remove PUBLIC_URL' }))
		await waitFor(() =>
			expect(calls.find((c) => c.path.endsWith('/staged/discard'))?.body).toEqual({ ids: ['v-public'] }),
		)
		await waitFor(() => expect(toast).toHaveBeenCalledWith('PUBLIC_URL is removed.'))
	})

	it('Undo that changed nothing says so, not that it worked (#1060)', async () => {
		api('developer', { [`POST ${W}/environments/e1/staged/discard`]: { body: { discarded: 0, pending: 2 } } })
		await open()
		await userEvent.click(within(row('S3_BUCKET')).getByRole('button', { name: 'Undo S3_BUCKET' }))
		await waitFor(() =>
			expect(toast).toHaveBeenCalledWith('S3_BUCKET was not changed: it has nothing waiting to undo.'),
		)
		expect(toast).not.toHaveBeenCalledWith('S3_BUCKET is as it was.')
	})

	it('Remove asks first, then stages the removal', async () => {
		const calls = api('developer', { [`DELETE ${W}/variables/v-ex`]: { body: {} } })
		await open()
		// Remove is in the panel, not on every row.
		await userEvent.click(screen.getByRole('button', { name: 'Change S3_REGION' }))
		await userEvent.click(screen.getByRole('button', { name: 'Remove it' }))
		const dlg = await screen.findByRole('alertdialog')
		expect(within(dlg).getByText('Remove S3_REGION?')).toBeInTheDocument()
		expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
		await userEvent.click(within(dlg).getByRole('button', { name: 'Remove' }))
		await waitFor(() =>
			expect(calls.some((c) => c.method === 'DELETE' && c.path === `${W}/variables/v-ex`)).toBe(true),
		)
	})
})

describe('empty values in the way (#2479)', () => {
	const USE = `${W}/environments/e1/variables/use-shared`
	const empty = (id: string, name: string, serviceId: string) =>
		v(id, name, { serviceId, scope: 'part', secret: true, value: undefined, empty: true })
	const shared = (id: string, name: string) => v(id, name, { secret: true, value: undefined, sameAs: id })
	const KEY = [shared('k', 'S3_KEY'), empty('k-web', 'S3_KEY', 'web'), empty('k-worker', 'S3_KEY', 'worker')]
	const ID = [shared('i', 'S3_ID'), empty('i-web', 'S3_ID', 'web')]
	const list = (role: Role, variables: unknown[]) =>
		api(role, {
			[`GET ${W}/environments/e1/variables`]: { body: { variables } },
			[`POST ${USE}`]: { body: {} },
		})
	const ids = (calls: ReturnType<typeof api>) => calls.find((c) => c.path === USE)?.body

	it('says it is empty, never that it is short, and one press uses the value for every part', async () => {
		const calls = list('developer', KEY)
		await open()
		expect(row('S3_KEY')).toHaveTextContent('Empty on both parts.')
		expect(row('S3_KEY')).not.toHaveTextContent('easy to guess')
		// One name needs no line above the list.
		expect(screen.queryByRole('region', { name: 'Values not used' })).toBeNull()
		expect(calls.some((c) => c.path === USE)).toBe(false)
		await userEvent.click(screen.getByRole('button', { name: 'Use the value for every part of S3_KEY' }))
		await waitFor(() => expect(ids(calls)).toEqual({ ids: ['k-web', 'k-worker'] }))
	})

	it('does all of them at once, after showing the list, and leaves out what is not chosen', async () => {
		const calls = list('developer', [...KEY, ...ID, v('x', 'PLAIN', { value: '' })])
		await open()
		expect(screen.getByRole('region', { name: 'Values not used' })).toHaveTextContent(
			'2 values you set are not used',
		)
		await userEvent.click(await screen.findByRole('radio', { name: 'Empty · 2' }))
		expect(screen.queryByText('PLAIN', { selector: 'p' })).toBeNull()
		await userEvent.click(screen.getByRole('button', { name: 'Use the values for every part' }))
		const panel = within(screen.getByRole('dialog'))
		expect(panel.getByText('Empty on web')).toBeInTheDocument()
		await userEvent.click(panel.getByRole('checkbox', { name: 'S3_KEY' }))
		await userEvent.click(panel.getByRole('button', { name: 'Use them' }))
		await waitFor(() => expect(ids(calls)).toEqual({ ids: ['i-web'] }))
	})

	it('in one part’s view, touches only that part', async () => {
		const calls = list('developer', KEY)
		renderAt('/w1/apps/p1/variables?part=web')
		await userEvent.click(
			await screen.findByRole('button', { name: 'Use the value for every part of S3_KEY' }),
		)
		await waitFor(() => expect(ids(calls)).toEqual({ ids: ['k-web'] }))
	})
})

describe('who can do what', () => {
	it('lets an owner show a secret, and records it; a developer cannot', async () => {
		const calls = api('owner', { [`POST ${W}/variables/v-secret/reveal`]: { body: { value: 'k2Jx9' } } })
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Show BETTER_AUTH_SECRET' }))
		expect(await screen.findByText('k2Jx9')).toBeInTheDocument()
		expect(calls.some((c) => c.path.endsWith('/v-secret/reveal'))).toBe(true)
		expect(screen.getByRole('button', { name: 'Hide BETTER_AUTH_SECRET' })).toBeInTheDocument()
	})

	it('hides Show from a developer', async () => {
		api('developer')
		await open()
		expect(screen.queryByRole('button', { name: /Show BETTER_AUTH_SECRET/ })).not.toBeInTheDocument()
	})
})

describe('Add', () => {
	it('adds one name in a form, Enter in the name box included, for the part picked', async () => {
		const calls = api('developer', { [`POST ${W}/environments/e1/variables`]: { body: {} } })
		await open()
		await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Goes to' }), 'worker')
		await userEvent.type(screen.getByRole('textbox', { name: 'Value' }), 'abc')
		await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'SMTP_HOST{Enter}')
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/variables'))?.body).toEqual({
				name: 'SMTP_HOST',
				value: 'abc',
				secret: false,
				serviceId: 'worker',
			}),
		)
	})

	it('keeps a secret a secret when its name is typed again with a plain value', async () => {
		const calls = api('developer', { [`POST ${W}/environments/e1/variables`]: { body: {} } })
		await open()
		await userEvent.type(screen.getByRole('textbox', { name: 'Value' }), 'abc')
		await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'DB_NAME{Enter}')
		await waitFor(() =>
			expect(calls.find((c) => c.method === 'POST' && c.path.endsWith('/variables'))?.body).toMatchObject({
				name: 'DB_NAME',
				secret: true,
			}),
		)
	})

	it('asks for a name first', async () => {
		api('developer')
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		expect(screen.getByText(/Type a name first/)).toBeInTheDocument()
	})

	it('adds every line of a pasted .env, skipping comments and export, and leaves names already there', async () => {
		const calls = api('developer', { [`POST ${W}/environments/e1/variables`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('textbox', { name: 'Name' }))
		await userEvent.paste(
			'# mail\nexport SMTP_HOST=smtp.example.com\nSMTP_PASSWORD="s3 cret"\nLOG_LEVEL=trace\nbad-name=1',
		)
		expect(screen.getByRole('textbox', { name: 'Value' })).toBeDisabled()
		await userEvent.click(screen.getByRole('button', { name: 'Add' }))
		await waitFor(() =>
			expect(screen.getByText(/Already there, left as they are: LOG_LEVEL/)).toBeInTheDocument(),
		)
		expect(screen.getByText(/Not a variable name, skipped: bad-name/)).toBeInTheDocument()
		const posts = calls.filter((c) => c.method === 'POST' && c.path.endsWith('/variables')).map((c) => c.body)
		expect(posts).toEqual([
			{ name: 'SMTP_HOST', value: 'smtp.example.com', secret: false },
			{ name: 'SMTP_PASSWORD', value: 's3 cret', secret: true },
		])
	})
})

// #2315: a pasted file leaves alone a name already here, whichever parts it goes to.
it('a pasted .env leaves a variable of some parts as it is', async () => {
	const calls = api('developer', {
		[`GET ${W}/environments/e1/variables`]: {
			body: { variables: [v('v-b', 'APP_NAME', { value: 'Shop', scope: 'parts', limitedTo: ['web'] })] },
		},
		[`POST ${W}/environments/e1/variables`]: { body: {} },
	})
	await open()
	await userEvent.click(screen.getByRole('textbox', { name: 'Name' }))
	await userEvent.paste('APP_NAME=Other\nMAIL_FROM=me')
	await userEvent.click(screen.getByRole('button', { name: /^Add/ }))
	await screen.findByText('Already there, left as they are: APP_NAME.')
	expect(calls.filter((c) => c.method === 'POST').map((c) => (c.body as { name: string }).name)).toEqual([
		'MAIL_FROM',
	])
})

describe('Edit as .env', () => {
	it('shows the shared values as text, leaves secrets out, and stages only the lines that changed', async () => {
		const calls = api('developer', { [`POST ${W}/environments/e1/variables`]: { body: {} } })
		await open()
		await userEvent.click(screen.getByRole('radio', { name: '.env file' }))
		const box = screen.getByRole('textbox', { name: 'The .env file' })
		expect((box as HTMLTextAreaElement).value).toContain('LOG_LEVEL=info')
		// Secrets are named under the file, not in it.
		expect((box as HTMLTextAreaElement).value).not.toContain('BETTER_AUTH_SECRET')
		// The worker's own is under its own heading (#2449).
		expect((box as HTMLTextAreaElement).value).toMatch(/# Only worker \(its own\)\nLOG_LEVEL=debug$/)
		await userEvent.clear(box)
		await userEvent.paste('LOG_LEVEL=warn\nREDIS_HOST=localhost:6379\nNEW_ONE=1')
		await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
		await waitFor(() => expect(screen.getByRole('radio', { name: '.env file' })).toBeInTheDocument())
		const posts = calls.filter((c) => c.method === 'POST' && c.path.endsWith('/variables')).map((c) => c.body)
		expect(posts).toEqual([
			{ name: 'LOG_LEVEL', value: 'warn', secret: false },
			{ name: 'NEW_ONE', value: '1', secret: false },
		])
	})

	// #2449: Every part's file shows what the list shows, grouped by where each variable goes,
	// and saving keeps each where it goes. #1982 only said why it was empty.
	const teme = {
		[`GET ${W}/environments/e1/variables`]: {
			body: {
				variables: [
					v('v-a', 'API_ONLY', { value: '1', serviceId: 'web', scope: 'part' }),
					v('v-b', 'APP_URL', {
						value: 'https://a.example.com',
						scope: 'parts',
						limitedTo: ['web', 'worker'],
					}),
					v('v-c', 'CONF', {
						value: 'x',
						scope: 'parts',
						limitedTo: ['web', 'worker'],
						asFile: '/etc/app.conf',
					}),
					v('v-s', 'ADMIN_PASSWORD', { secret: true, value: undefined, scope: 'parts', limitedTo: ['web'] }),
				],
			},
		},
		[`POST ${W}/environments/e1/variables`]: { body: {} },
	}
	const saved = async (text: string | ((was: string) => string)) => {
		const calls = api('developer', teme)
		await open()
		await userEvent.click(screen.getByRole('radio', { name: '.env file' }))
		const box = screen.getByRole('textbox', { name: 'The .env file' }) as HTMLTextAreaElement
		const next = typeof text === 'string' ? text : text(box.value)
		await userEvent.clear(box)
		await userEvent.paste(next)
		await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
		// Saved, it goes back to the list.
		await waitFor(() => expect(screen.queryByRole('textbox', { name: 'The .env file' })).toBeNull())
		return calls.filter((c) => c.method === 'POST').map((c) => c.body)
	}

	it('on Every part, shows what goes to some parts only, under where it goes', async () => {
		api('developer', teme)
		await open()
		await userEvent.click(screen.getByRole('radio', { name: '.env file' }))
		expect(screen.getByRole('textbox', { name: 'The .env file' })).toHaveValue(
			'# Only web (its own)\nAPI_ONLY=1\n\n# Only web, worker\nAPP_URL=https://a.example.com\nCONF=x',
		)
		expect(screen.getByText(/1 secrets:/)).toHaveTextContent('ADMIN_PASSWORD')
	})

	it('saves a changed line where it goes, and a file stays a file', async () => {
		const both = { limitedTo: ['web', 'worker'], limitedToWas: ['web', 'worker'] }
		expect(await saved((t) => t.replace('a.example', 'b.example').replace('CONF=x', 'CONF=y'))).toEqual(
			expect.arrayContaining([
				{ name: 'APP_URL', value: 'https://b.example.com', secret: false, ...both },
				{ name: 'CONF', value: 'y', secret: false, asFile: '/etc/app.conf', ...both },
			]),
		)
	})

	it('a pasted file with no headings changes values, never where they go', async () => {
		expect(await saved('APP_URL=https://b.example.com\nAPI_ONLY=2\nNEW_ONE=5')).toEqual([
			{
				name: 'APP_URL',
				value: 'https://b.example.com',
				secret: false,
				limitedTo: ['web', 'worker'],
				limitedToWas: ['web', 'worker'],
			},
			{ name: 'API_ONLY', value: '2', secret: false, serviceId: 'web' },
			{ name: 'NEW_ONE', value: '5', secret: false },
		])
	})

	it('a new line goes to the parts its heading names', async () => {
		expect(
			await saved((t) => `${t}\nBOTH=1\n\n# Only worker (its own)\nAPI_ONLY=9\n\n# Every part\nALL=2`),
		).toEqual([
			{ name: 'BOTH', value: '1', secret: false, limitedTo: ['web', 'worker'] },
			{ name: 'API_ONLY', value: '9', secret: false, serviceId: 'worker' },
			{ name: 'ALL', value: '2', secret: false },
		])
	})

	it('gives a variable with no value its first one where it already goes', async () => {
		teme[`GET ${W}/environments/e1/variables`].body.variables.push(
			v('v-e', 'MAIL_FROM', { value: '', set: false, scope: 'parts', limitedTo: ['web'] }),
		)
		const sent = await saved((t) => `MAIL_FROM=me@example.com\n${t}`)
		teme[`GET ${W}/environments/e1/variables`].body.variables.pop()
		expect(sent).toEqual([
			{
				name: 'MAIL_FROM',
				value: 'me@example.com',
				secret: false,
				limitedTo: ['web'],
				limitedToWas: ['web'],
			},
		])
	})

	it('changes nothing when saved as it was', async () => {
		expect(await saved((t) => t)).toEqual([])
	})

	it('in one part’s view, saves a changed shared value as that part’s own', async () => {
		const calls = api('developer', { [`POST ${W}/environments/e1/variables`]: { body: {} } })
		await open()
		await userEvent.click(
			within(screen.getByRole('navigation', { name: 'Which part' })).getByRole('link', { name: /^web/ }),
		)
		await userEvent.click(screen.getByRole('radio', { name: '.env file' }))
		const box = screen.getByRole('textbox', { name: 'The .env file' })
		await userEvent.clear(box)
		await userEvent.paste('LOG_LEVEL=error')
		await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
		await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
		expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
			name: 'LOG_LEVEL',
			value: 'error',
			secret: false,
			serviceId: 'web',
		})
	})
})

// #1197: a reference is filled in at deploy when the server says so; one that
// refers to a name nothing here sets is kept as typed, and the screen says it.
describe('References', () => {
	it('says plainly when a value with ${NAME} is kept as typed', async () => {
		api('developer', {
			[`POST ${W}/environments/e1/variables`]: { body: { id: 'v9', version: 1, expand: false } },
		})
		await open()
		await userEvent.type(screen.getByRole('textbox', { name: 'Value' }), '${{NOPE}/x')
		await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'CALLBACK{Enter}')
		expect(
			await screen.findByText(
				'CALLBACK is kept as typed, not filled in: it refers to a name nothing here sets.',
			),
		).toBeInTheDocument()
	})

	it('says nothing more when the server fills it in', async () => {
		api('developer', {
			[`POST ${W}/environments/e1/variables`]: { body: { id: 'v9', version: 1, expand: true } },
		})
		await open()
		await userEvent.type(screen.getByRole('textbox', { name: 'Value' }), '${{PUBLIC_URL}/x')
		await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'CALLBACK{Enter}')
		await waitFor(() => expect(toast).toHaveBeenCalledWith('CALLBACK added. It waits for the next deploy.'))
		expect(screen.queryByText(/kept as typed/)).not.toBeInTheDocument()
	})

	it('a secret kept as typed says why, and only a whole reference counts', () => {
		expect(keptAsText('MAIL_PASSWORD', '${SMTP_PASS}', { expand: false }, true)).toBe(
			'MAIL_PASSWORD is a secret, so it is kept as typed, not filled in.',
		)
		expect(keptAsText('X', 'a ${FOO', { expand: false })).toBe('')
		expect(keptAsText('X', '$${FOO}', { expand: false })).toBe('')
		expect(keptAsText('X', 'plain', { expand: false })).toBe('')
	})

	it('says when $${ becomes ${ at deploy (review of #1221)', () => {
		expect(keptAsText('X', 'a$${B}', { expand: true })).toBe('X is filled in at deploy: $${ becomes ${.')
		expect(keptAsText('X', '${A}/$${B}', { expand: true })).toBe(
			'X is filled in at deploy from A, and $${ becomes ${.',
		)
		expect(keptAsText('X', 'a$${B}', { expand: false })).toBe('')
	})

	it('says when a value will be filled in, and why one is kept as typed (#1216)', () => {
		expect(keptAsText('LINKS', '${PUBLIC_URL}/l?k=${KEY:-a}', { expand: true })).toBe(
			'LINKS is filled in at deploy from PUBLIC_URL, KEY.',
		)
		expect(keptAsText('CONF', 'url=${DB}', { expand: false, kept: 'file' })).toBe(
			'CONF is a file, so it is kept as typed, not filled in.',
		)
		expect(keptAsText('T', 'host=${DB}', { expand: false, kept: 'before' })).toBe(
			'T was kept as typed before, so it still is.',
		)
		expect(keptAsText('T', 'host=${DB}', { expand: false, kept: 'asked' })).toBe('')
	})

	it('reads references as the server does: nested names and every Compose form (#1699)', () => {
		expect(keptAsText('APP_URL', '${SITE_URL:-${PUBLIC_URL}}', { expand: true })).toBe(
			'APP_URL is filled in at deploy from SITE_URL, PUBLIC_URL.',
		)
		expect(keptAsText('X', '${A:+x}', { expand: true })).toBe('X is filled in at deploy from A.')
		expect(keptAsText('X', '${A+${B}}', { expand: true })).toBe('X is filled in at deploy from A, B.')
		expect(keptAsText('X', '${A:-${B:-${C}}}/api', { expand: true })).toBe(
			'X is filled in at deploy from A, B, C.',
		)
		// A JSON default is text, read to its own closing brace (#1697).
		expect(keptAsText('X', '${CFG:-{"k":1}}', { expand: true })).toBe('X is filled in at deploy from CFG.')
		// A message is not read; $${ is text.
		expect(keptAsText('X', '${A:?${B}}', { expand: true })).toBe('X is filled in at deploy from A.')
		expect(keptAsText('X', '${A:-$${B}}', { expand: true })).toBe(
			'X is filled in at deploy from A, and $${ becomes ${.',
		)
		// A bare $NAME is kept as typed by a deploy.
		expect(keptAsText('X', '$HOME', { expand: false })).toBe('')
	})

	it('a line that refers to a name only in a default is saved after it (#1699)', () => {
		const lines = [
			{ name: 'APP_URL', value: '${SITE_URL:-${HOST_URL}}' },
			{ name: 'HOST_URL', value: 'https://x' },
			{ name: 'ON', value: '${FLAG:+${HOST_URL}}' },
			{ name: 'JSON', value: '${CFG:-{"u":"${HOST_URL}"}}' },
		]
		expect(namesFirst(lines).map((l) => l.name)).toEqual(['HOST_URL', 'APP_URL', 'ON', 'JSON'])
	})

	it('a pasted line that refers to a name set further down is saved after it', () => {
		const lines = [
			{ name: 'DATABASE_URL', value: 'postgres://app:${DB_PASSWORD}@db/app' },
			{ name: 'LOG', value: 'info' },
			{ name: 'SELF', value: '${SELF}' },
			{ name: 'DB_PASSWORD', value: 'x' },
		]
		expect(namesFirst(lines).map((l) => l.name)).toEqual(['DB_PASSWORD', 'DATABASE_URL', 'LOG', 'SELF'])
		const chain = [
			{ name: 'A', value: '${B}' },
			{ name: 'B', value: '${C}' },
			{ name: 'C', value: 'x' },
		]
		expect(namesFirst(chain).map((l) => l.name)).toEqual(['C', 'B', 'A'])
	})

	it('a changed value says it too', async () => {
		api('developer', {
			[`POST ${W}/environments/e1/variables/set-for`]: { body: { id: 'v1', version: 2, expand: false } },
		})
		await open()
		await userEvent.click(screen.getByRole('button', { name: 'Change LOG_LEVEL' }))
		const field = screen.getByRole('textbox', { name: 'New value for LOG_LEVEL' })
		await userEvent.type(field, '${{LEVEL}{Enter}')
		await waitFor(() =>
			expect(toast).toHaveBeenCalledWith(
				'Saved. It takes effect with the next deploy. LOG_LEVEL is kept as typed, not filled in: it refers to a name nothing here sets.',
			),
		)
	})
})

describe('a part with no address of its own (#1216)', () => {
	const parts = [
		{ id: 'p1', name: 'web', role: 'web' as const, kind: 'app' as const, public: true },
		{ id: 'p2', name: 'worker', role: 'worker' as const, kind: 'app' as const, public: false },
	]
	it('says it takes a changed app address only at its next deploy', () => {
		expect(addressAtNextDeploy('PUBLIC_URL', ['web', 'worker'], parts)).toBe(
			'worker takes a changed address at its next deploy',
		)
		expect(addressAtNextDeploy('PUBLIC_URL', ['web'], parts)).toBe('')
		expect(addressAtNextDeploy('PORT', ['web', 'worker'], parts)).toBe('')
		// A part whose address is not known is not called one without.
		expect(
			addressAtNextDeploy('PUBLIC_URL', ['api'], [{ id: 'p3', name: 'api', role: 'web', kind: 'app' }]),
		).toBe('')
	})
})

describe('secrets in previews (#2199)', () => {
	const STG = {
		...project,
		environments: [
			{ ...project.environments[0], id: 'e0', name: 'live', production: true, services: [] },
			{ ...project.environments[0], production: false },
		],
	}
	const edit = async (name: string, env = '') => {
		renderAt(`/w1/apps/p1/variables${env}`)
		await screen.findByRole('region', { name: 'Yours' })
		await userEvent.click(
			within(row(name)).getByRole('button', { name: new RegExp(`(Change|Edit) ${name}`) }),
		)
	}
	const staging = (role: Role, on: boolean) =>
		api(role, {
			[`GET ${W}/projects`]: { body: { projects: [STG] } },
			[`GET ${W}/environments/e1/variables`]: {
				body: {
					variables: [v('v-secret', 'STRIPE_KEY', { secret: true, value: undefined, inPreviews: on })],
				},
			},
			[`POST ${W}/variables/v-secret/in-previews`]: { body: {} },
		})
	const sent = (calls: ReturnType<typeof api>) =>
		calls.find((c) => c.path === `${W}/variables/v-secret/in-previews`)?.body

	it('an admin lets one in, after a question', async () => {
		const calls = staging('admin', false)
		await edit('STRIPE_KEY', '?env=production')
		await userEvent.click(screen.getByRole('switch', { name: 'Use in previews' }))
		expect(sent(calls)).toBeUndefined()
		const ask = await screen.findByRole('alertdialog', { name: 'Let previews use STRIPE_KEY?' })
		await userEvent.click(within(ask).getByRole('button', { name: 'Let previews use it' }))
		await waitFor(() => expect(sent(calls)).toEqual({ on: true }))
	})

	it('a developer can take one out, and not let one in', async () => {
		const calls = staging('developer', true)
		await edit('STRIPE_KEY', '?env=production')
		expect(within(row('STRIPE_KEY')).getByText('In previews')).toBeInTheDocument()
		await userEvent.click(screen.getByRole('switch', { name: 'Use in previews' }))
		await waitFor(() => expect(sent(calls)).toEqual({ on: false }))
		cleanup()
		staging('developer', false)
		await edit('STRIPE_KEY', '?env=production')
		expect(screen.getByRole('switch', { name: 'Use in previews' })).toHaveAttribute('aria-disabled', 'true')
	})

	it('says production’s never reach one, and asks nothing about a plain value', async () => {
		api('admin', {
			[`GET ${W}/projects`]: {
				body: {
					projects: [{ ...project, environments: [{ ...project.environments[0], production: true }] }],
				},
			},
		})
		await edit('BETTER_AUTH_SECRET')
		expect(screen.getByText('Never in previews')).toBeInTheDocument()
		expect(screen.queryByRole('switch', { name: 'Use in previews' })).toBeNull()
		cleanup()
		api('admin')
		await edit('LOG_LEVEL')
		expect(screen.queryByText(/in previews/i)).toBeNull()
	})
})

it('keeps a value typed under Needs a value when saving it fails (#2405)', async () => {
	const calls = api('developer', {
		[`GET ${W}/services/web`]: {
			body: { id: 'web', name: 'web', settings: { requiredVars: ['OLD_API_KEY'] } },
		},
		[`POST ${W}/environments/e1/variables`]: {
			status: 500,
			body: { error: { code: 'internal', message: 'Something went wrong.' } },
		},
	})
	await open()
	const needs = within(screen.getByRole('region', { name: 'Needs a value' }))
	const box = await needs.findByRole('textbox', { name: 'Value for OLD_API_KEY' })
	fireEvent.change(box, { target: { value: 'a-long-secret' } })
	fireEvent.submit(box.closest('form') as HTMLFormElement)
	await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
	await waitFor(() => expect(toast).toHaveBeenCalledWith('Something went wrong.'))
	expect(box).toHaveValue('a-long-secret')
})
