// Tests of select.mjs (#1818). Run: node --test e2e/match/select.check.mjs (from web/).
// Not named *.test.* on purpose: vitest (npm test) picks those up, and this runs on node alone.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { PAGES } from './pages.mjs'
import {
	choose,
	drawingOf,
	importsOf,
	OWNS,
	ownersOf,
	pageCost,
	resolveImport,
	shardOf,
	specOwnership,
	widthsOf,
} from './select.mjs'
import { loadSpecs } from './select-cli.mjs'

const names = PAGES.map((p) => p.name)
const owners = ownersOf(PAGES, await loadSpecs())
const cost = Object.fromEntries(PAGES.map((p) => [p.name, pageCost(p)]))
const pr = (files, headRef = 'feat/x') => choose({ event: 'pull_request', headRef, files }, names, owners)
const pick = (files) => pr(files).pages

test('a push runs every page', () => {
	for (const event of ['push', 'workflow_dispatch', '']) {
		const r = choose({ event, files: ['web/src/routes/apps/AppFiles.tsx'] }, names, owners)
		assert.equal(r.all, true)
		assert.deepEqual(r.pages, names)
	}
})

test('a release pull request runs every page', () => {
	const r = pr(['web/src/routes/apps/AppFiles.tsx'], 'release/1.14.1')
	assert.equal(r.all, true)
	assert.deepEqual(r.pages, names)
})

test("a page's own route file picks only that page", () => {
	assert.deepEqual(pick(['web/src/routes/apps/AppFiles.tsx']), ['files'])
	// Variables is held to two drawings: its list, and what stands beside it.
	for (const f of ['AppVariables.tsx', 'variable-rows.tsx', 'variable-names.ts'])
		assert.deepEqual(pick([`web/src/routes/apps/${f}`]), ['variables', 'variable-needs'], f)
	assert.deepEqual(pick(['redesign/variables/index.html']), ['variables'])
	assert.deepEqual(pick(['redesign/app-settings/index.html']), ['settings'])
	assert.deepEqual(pick(['redesign/app-alerts/index.html']), ['app-alerts'])
	assert.deepEqual(pick(['web/src/routes/alerts/ended.tsx']), ['app-alerts', 'alerts'])
	assert.deepEqual(pick(['redesign/ids/index.html']), ['ids'])
	assert.deepEqual(pick(['web/src/routes/apps/on-server.tsx']), ['ids'])
	// Metrics and Logs are one page in two orders.
	assert.deepEqual(pick(['web/src/routes/apps/AppDiagnostics.tsx']), ['logs', 'metrics'])
	assert.deepEqual(pick(['web/src/routes/home/FirstRun.tsx']), ['home-empty'])
})

test("a page's spec file and drawing view pick that page", () => {
	assert.deepEqual(pick(['web/e2e/match/environments.mjs']), ['environments'])
	assert.deepEqual(pick(['web/e2e/match/restore.mjs']), ['restore'])
})

test('the overview files pick overview, map and map-proxy; AppDeployments picks deployments and frame', () => {
	for (const f of ['overview-blocks.tsx', 'overview-how.tsx'])
		assert.deepEqual(pick([`web/src/routes/apps/${f}`]), ['overview', 'map', 'map-proxy'], f)
	assert.deepEqual(pick(['web/src/routes/apps/AppDeployments.tsx']), ['frame', 'deployments'])
})

test('the dev stack means every page', () => {
	for (const f of ['deploy/dev/compose.yml', 'tools/task/main.go', 'tools/task/dev.go'])
		assert.deepEqual(pick([f]), names, f)
	assert.deepEqual(pick(['deploy/install.sh']), [])
})

test('importsOf follows every kind of import and folds ../ away', () => {
	const t = `import a from './a.mjs'
import { b } from "./b.mjs"
import './c.mjs'
export * from '../match/d.mjs'
const e = await import('./e.mjs')
import x from 'node:path'`
	const r = importsOf(t)
	assert.deepEqual(r.files, ['./a.mjs', './b.mjs', './c.mjs', '../match/d.mjs', './e.mjs'])
	assert.equal(r.readable, true)
	assert.equal(resolveImport('web/e2e/match/x.mjs', '../match/d.mjs'), 'web/e2e/match/d.mjs')
	assert.equal(importsOf('await import(name)').readable, false)
	assert.equal(importsOf('await import(`./\x24{name}.mjs`)').readable, false)
})

test('a spec whose imports cannot be read touches every page', () => {
	const page = { name: 'p', drawing: 'v10', states: [] }
	const other = { name: 'q', drawing: 'v10', states: [] }
	const specs = {
		'web/e2e/match/p.mjs': { text: "import './fix.mjs'", exports: [page] },
		'web/e2e/match/q.mjs': { text: 'await import(x)', exports: [other] },
		'web/e2e/match/fix.mjs': { text: '', exports: [] },
	}
	const own = ownersOf([page, other], specs, { p: [], q: [] })
	const ask = (f) => choose({ event: 'pull_request', files: [f] }, ['p', 'q'], own).pages
	assert.deepEqual(ask('web/e2e/match/fix.mjs'), ['p']) // a side-effect import is followed
	assert.deepEqual(ask('web/e2e/match/q.mjs'), ['p', 'q']) // unreadable: everything
	// An import of a file that is not there cannot be followed either.
	const gone = specOwnership([page], {
		'web/e2e/match/p.mjs': { text: "import './nope.mjs'", exports: [page] },
	})
	assert.equal(gone.p.unreadable, true)
})

test('a fixture imported by several specs picks every page importing it', () => {
	// One file with several pages counts for each of them.
	const tools = pick(['web/e2e/match/app-tools.mjs'])
	for (const n of ['deployments', 'logs', 'metrics', 'terminal', 'files', 'variables', 'addresses'])
		assert.ok(tools.includes(n), n)
	assert.ok(!tools.includes('restore') && !tools.includes('settings'))
	assert.deepEqual(pick(['web/e2e/match/settings.mjs']), [
		'settings',
		'ws-settings',
		'server-settings',
		'control-settings',
		'people',
	])
})

test('the pages of two changed files add up', () => {
	assert.deepEqual(pick(['web/src/routes/apps/AppVariables.tsx', 'web/e2e/match/environments.mjs']), [
		'variables',
		'variable-needs',
		'environments',
	])
})

test('a dashboard file no page claims picks every page', () => {
	for (const f of [
		'web/src/routes/apps/AppSection.tsx',
		'web/src/components/table.tsx',
		'web/src/styles.css',
		'web/src/routes/brand-new/Thing.tsx',
	])
		assert.deepEqual(pick([f]), names, f)
})

test('shared drawing and test files pick every page', () => {
	for (const f of [
		'web/e2e/match.mjs',
		'web/e2e/match/pages.mjs',
		'web/e2e/match/select.mjs',
		'web/e2e/match/a-new-file.mjs',
		'web/package.json',
		'web/package-lock.json',
		'web/vite.config.ts',
		'.github/workflows/ci.yml',
		'internal/api/seed.go',
		'go.mod',
	])
		assert.deepEqual(pick([f]), names, f)
})

test('a claimed file together with an unclaimed one picks every page', () => {
	assert.deepEqual(pick(['web/src/routes/apps/AppVariables.tsx', 'web/src/styles.css']), names)
})

test('files that no page shows pick nothing', () => {
	const r = pr([
		'docs/site/index.md',
		'README.md',
		'redesign/README.md',
		'web/src/routes/apps/overview.test.tsx',
	])
	assert.equal(r.all, false)
	assert.deepEqual(r.pages, [])
})

test('the reason names the files that chose the pages', () => {
	assert.ok(
		pr(['web/src/routes/apps/AppVariables.tsx']).lines.join('\n').includes('AppVariables.tsx -> variables'),
	)
	assert.ok(pr(['web/src/styles.css']).reason.includes('web/src/styles.css'))
})

test('every page has an entry of owned dashboard files, and no entry is left over', () => {
	for (const n of names) assert.ok(Array.isArray(OWNS[n]), `${n} has no OWNS entry`)
	for (const k of Object.keys(OWNS)) assert.ok(names.includes(k), `OWNS names ${k}, which is not a page`)
})

test('every page owns its spec file and every spec is readable, so a new page cannot go unclaimed', () => {
	for (const n of names) {
		assert.ok(owners[n].files.length > 0, `${n} has no spec file`)
		assert.equal(owners[n].unreadable, false, `${n} has an import that cannot be followed`)
	}
	// Every spec file that defines a page is picked by that page alone or with its sharers.
	for (const n of names) assert.ok(pick([owners[n].files[0]]).includes(n), n)
})

test('page names are unique and have no spaces', () => {
	assert.equal(new Set(names).size, names.length)
	for (const n of names) assert.match(n, /^[\w-]+$/)
})

test('cost counts every state and width', () => {
	const v10 = { name: 'a', drawing: 'v10' }
	assert.equal(pageCost({ ...v10, states: [] }), 3)
	assert.equal(pageCost({ ...v10, states: [{ widths: [1440] }, {}] }), 3 + 1 + 3)
})

test('sharding covers every page exactly once, in every shard count', () => {
	for (const total of [1, 2, 3, 4, 5]) {
		const seen = []
		for (let i = 1; i <= total; i++) seen.push(...shardOf(names, (n) => cost[n], i, total).names)
		assert.deepEqual([...seen].sort(), [...names].sort(), `total ${total}`)
	}
})

test('sharding is deterministic and does not depend on the input order', () => {
	const a = shardOf(names, (n) => cost[n], 2, 4).names
	assert.deepEqual(a, shardOf(names, (n) => cost[n], 2, 4).names)
	assert.deepEqual([...a].sort(), [...shardOf([...names].reverse(), (n) => cost[n], 2, 4).names].sort())
})

test('sharding balances by cost, not by page count', () => {
	const { costs } = shardOf(names, (n) => cost[n], 1, 4)
	const total = costs.reduce((a, b) => a + b, 0)
	assert.equal(
		total,
		names.reduce((s, n) => s + cost[n], 0),
	)
	assert.ok(
		Math.max(...costs) - Math.min(...costs) <= Math.max(...names.map((n) => cost[n])),
		costs.join(','),
	)
	// The heaviest page alone does not make one shard carry everything.
	assert.ok(Math.max(...costs) < total / 2)
})

test('a shard with no page gets none', () => {
	assert.deepEqual(shardOf(['a'], () => 2, 3, 4).names, [])
	assert.deepEqual(shardOf([], () => 2, 1, 4).names, [])
})

test('a page names its drawing, and none or an unknown one stops the run', () => {
	assert.throws(() => drawingOf({ name: 'a' }), /no drawing/)
	assert.equal(drawingOf({ name: 'a', drawing: 'v10' }), 'v10')
	assert.throws(() => drawingOf({ name: 'a', drawing: 'v9' }), /no drawing v9/)
	assert.deepEqual(widthsOf({ name: 'a', drawing: 'v10' }), [1440, 1920, 390])
	assert.deepEqual(widthsOf({ name: 'a', drawing: 'v10', widths: [390] }), [390])
	assert.equal(
		pageCost({ name: 'a', drawing: 'v10', states: [{ name: 's' }, { name: 't', widths: [390] }] }),
		7,
	)
})

test('a change to a drawing picks the pages held to it, and only those', () => {
	const own = { one: { ...owners.logs, drawing: 'v10' }, two: { ...owners.logs, drawing: 'v10-refresh' } }
	const run = (f) => choose({ event: 'pull_request', files: [f] }, ['one', 'two'], own).pages
	assert.deepEqual(run('redesign/v10/orbit.js'), ['one'])
	assert.deepEqual(run('redesign/v10-refresh/refresh.js'), ['two'])
	delete own.two
	assert.deepEqual(
		choose({ event: 'pull_request', files: ['redesign/v10-refresh/refresh.js'] }, ['one'], own).pages,
		[],
	)
})
