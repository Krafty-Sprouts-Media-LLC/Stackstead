// Tests of select.mjs (#1818). Run: node --test e2e/v7/select.check.mjs (from web/).
// Not named *.test.* on purpose: vitest (npm test) picks those up, and this runs on node alone.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { PAGES } from './pages.mjs'
import { choose, OWNS, ownersOf, pageCost, shardOf } from './select.mjs'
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
	assert.deepEqual(pick(['web/src/routes/apps/AppMetrics.tsx']), ['metrics'])
	assert.deepEqual(pick(['web/src/routes/home/FirstRun.tsx']), ['home-empty'])
	assert.deepEqual(pick(['web/src/routes/apps/AppFiles.tsx']), ['files', 'files-none'])
})

test("a page's spec file and drawing view pick that page", () => {
	assert.deepEqual(pick(['web/e2e/v7/terminal.mjs']), ['terminal'])
	assert.deepEqual(pick(['web/e2e/v7/restore.mjs']), ['restore'])
	assert.deepEqual(pick(['redesign/v7/views/restore.js']), ['restore'])
	assert.deepEqual(pick(['redesign/v7/views/logs7.js']), ['logs'])
	assert.deepEqual(pick(['redesign/v7/views/home-empty7.js']), ['home-empty'])
})

test('a fixture imported by several specs picks every page importing it', () => {
	const r = pick(['web/e2e/v7/deploys-data.mjs'])
	for (const n of ['deployments', 'logs', 'metrics', 'variables', 'settings']) assert.ok(r.includes(n), n)
	assert.ok(!r.includes('restore') && !r.includes('terminal'))
	// A fixture one level further down (logs-data imports deploys-data; metrics-deploys too).
	assert.deepEqual(pick(['web/e2e/v7/logs-data.mjs']), ['logs'])
	assert.deepEqual(pick(['web/e2e/v7/metrics-deploys.mjs']), ['metrics'])
	const shared = pick(['web/e2e/v7/settings-shared.mjs'])
	for (const n of ['ws-settings', 'server-settings', 'control-settings', 'apps-find'])
		assert.ok(shared.includes(n), n)
})

test('the pages of two changed files add up', () => {
	assert.deepEqual(pick(['web/src/routes/apps/AppMetrics.tsx', 'web/e2e/v7/terminal.mjs']), [
		'metrics',
		'terminal',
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
		'redesign/v7/app.css',
		'redesign/v7/data.js',
		'redesign/v7/views/apps.js',
		'redesign/v7/views/not-named-by-any-spec.js',
		'web/e2e/v7-match.mjs',
		'web/e2e/v7/pages.mjs',
		'web/e2e/v7/select.mjs',
		'web/e2e/v7/a-new-file.mjs',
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
	assert.deepEqual(pick(['web/src/routes/apps/AppMetrics.tsx', 'redesign/v7/app.css']), names)
})

test('files that no page shows pick nothing', () => {
	const r = pr([
		'docs/site/index.md',
		'README.md',
		'redesign/v6/index.html',
		'web/src/routes/apps/overview.test.tsx',
	])
	assert.equal(r.all, false)
	assert.deepEqual(r.pages, [])
})

test('the reason names the files that chose the pages', () => {
	assert.ok(pr(['web/src/routes/apps/AppMetrics.tsx']).lines.join('\n').includes('AppMetrics.tsx -> metrics'))
	assert.ok(pr(['redesign/v7/app.css']).reason.includes('redesign/v7/app.css'))
})

test('every page has an entry of owned dashboard files, and no entry is left over', () => {
	for (const n of names) assert.ok(Array.isArray(OWNS[n]), `${n} has no OWNS entry`)
	for (const k of Object.keys(OWNS)) assert.ok(names.includes(k), `OWNS names ${k}, which is not a page`)
})

test('every page owns its spec file and a drawing view, so a new page cannot go unclaimed', () => {
	for (const n of names) {
		assert.ok(owners[n].files.length > 0, `${n} has no spec file`)
		assert.ok(
			owners[n].views.length + owners[n].src.length + owners[n].files.length > 0,
			`${n} claims nothing`,
		)
	}
	// Every spec file that defines a page is picked by that page alone or with its sharers.
	for (const n of names) assert.ok(pick([owners[n].files[0]]).includes(n), n)
})

test('page names are unique and have no spaces', () => {
	assert.equal(new Set(names).size, names.length)
	for (const n of names) assert.match(n, /^[\w-]+$/)
})

test('cost counts every state and width', () => {
	assert.equal(pageCost({ states: [] }), 2)
	assert.equal(pageCost({ states: [{ widths: [1536] }, {}] }), 2 + 1 + 2)
	assert.equal(cost.logs, 2 + 1 + 1 + 2 * 10)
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
