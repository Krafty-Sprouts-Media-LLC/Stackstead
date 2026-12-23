// What a chosen icon is drawn from (redesign/v10-refresh identity.js colours82, glyphs82). The names
// and how many colours there are must match internal/icons/icons.go.
import type { GlyphName } from '@/components/glyph'

/** The colours initials may stand on, by their place. */
export const COLOURS: { name: string; css: string }[] = [
	{ name: 'Violet', css: 'var(--pick-violet)' },
	{ name: 'Blue', css: 'var(--pick-blue)' },
	{ name: 'Green', css: 'var(--pick-green)' },
	{ name: 'Pink', css: 'var(--pick-pink)' },
	{ name: 'Orange', css: 'var(--pick-orange)' },
	{ name: 'Purple', css: 'var(--pick-purple)' },
	{ name: 'Teal', css: 'var(--pick-teal)' },
	{ name: 'Slate', css: 'var(--pick-slate)' },
]

/** An icon of the library: its name, its colour, and its own lines or one of the dashboard's icons. */
export type LibraryIcon = {
	title: string
	css: string
	glyph?: GlyphName
	/** Paths in a 24 box; `solid` ones are filled, the others are lines. */
	paths?: { d: string; solid?: boolean; stroke?: string; width?: number }[]
}

export const LIBRARY: Record<string, LibraryIcon> = {
	wordpress: {
		title: 'WordPress',
		css: 'var(--lib-wordpress)',
		paths: [
			{ d: 'M12 2.2a9.8 9.8 0 1 0 0 19.6 9.8 9.8 0 0 0 0-19.6z' },
			{ d: 'M3 7h5m1 0h5M5 7l4.5 12 3-8M11 7l5 12 3-9q1-3-1-4' },
		],
	},
	laravel: {
		title: 'Laravel',
		css: 'var(--lib-laravel)',
		paths: [
			{
				d: 'm3 6 4-2 4 2v8l5-2V8l3-1.5L22 8v5l-4 2v3l-7 3-8-4zM3 6l4 2 4-2M7 8v8l4 2 7-3m-7 3v3m5-13 3 1.5L22 8m-3 1.5v4L16 12M7 16l4-2',
			},
		],
	},
	docker: {
		title: 'Docker',
		css: 'var(--lib-docker)',
		paths: [
			{
				solid: true,
				d: 'M2 12h15q2 0 2-3 2 0 2 2h2l-1 2-3 1q-3 6-10 5-6 0-7-7M3 9h2.5v2H3zm3.5 0H9v2H6.5zM10 9h2.5v2H10zm3.5 0H16v2h-2.5zm-7-3H9v2H6.5zM10 6h2.5v2H10zm0-3h2.5v2H10z',
			},
		],
	},
	postgres: {
		title: 'PostgreSQL',
		css: 'var(--lib-postgres)',
		paths: [
			{
				d: 'M8 6Q2 2 2 9l2 8q1 2 5-3M16 6q7-3 6 3l-3 7q-1 2-4 0M8 13Q4 4 12 4q8 0 4 10l-1 5q-2 4-4 1v-6l-3 3H5m11-3q1 4 5 3-3 3-6 1M9 9h.5m5 0h.5',
			},
		],
	},
	redis: {
		title: 'Redis',
		css: 'var(--lib-redis)',
		paths: [{ d: 'm2 8 10-4 10 4-10 4zM2 12l10 4 10-4M2 16l10 4 10-4' }],
	},
	valkey: { title: 'Valkey', css: 'var(--lib-valkey)', paths: [{ d: 'm3 5 9 15 9-15M8 5l4 7 4-7' }] },
	clickhouse: {
		title: 'ClickHouse',
		css: 'var(--lib-clickhouse)',
		paths: [{ d: 'M4 4v16M9 4v16m5-16v16m5-10v4', stroke: 'var(--lib-clickhouse-ink)', width: 2.6 }],
	},
	github: { title: 'GitHub', css: 'var(--lib-github)', glyph: 'github' },
	server: { title: 'Server', css: 'var(--lib-server)', glyph: 'server' },
	cloud: { title: 'Cloud', css: 'var(--lib-cloud)', glyph: 'cloud' },
	database: { title: 'Database', css: 'var(--lib-database)', glyph: 'database' },
	terminal: { title: 'Terminal', css: 'var(--lib-terminal)', glyph: 'terminal' },
	globe: { title: 'Website', css: 'var(--lib-globe)', glyph: 'globe' },
	box: { title: 'Package', css: 'var(--lib-box)', glyph: 'box' },
	rocket: { title: 'Launch', css: 'var(--lib-rocket)', glyph: 'rocket' },
	layers: { title: 'Stack', css: 'var(--lib-layers)', glyph: 'layers' },
	cpu: { title: 'Processor', css: 'var(--lib-cpu)', glyph: 'cpu' },
	zap: { title: 'Cache', css: 'var(--lib-zap)', glyph: 'zap' },
	chart: { title: 'Analytics', css: 'var(--lib-chart)', glyph: 'chart' },
	files: { title: 'Files', css: 'var(--lib-files)', glyph: 'files' },
}
