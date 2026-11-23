// What v6 has replaced. No file may use these again (src/test/drift.test.ts).
// Add a line, with the reason, whenever a v6 screen retires an old piece.

/** A string no source file may contain, and why. */
export type Retired = { find: string; why: string }

export const RETIRED: Retired[] = [{ find: 'cobalt-', why: "demo v2's accent, replaced by brand (v6)" }]

/** Files allowed a raw colour or a Tailwind palette colour, each with the reason. */
export const COLOUR_OK: { file: string; why: string }[] = [
	{ file: 'styles.css', why: 'where the tokens are defined' },
	{ file: 'shadcn.css', why: "shadcn's own base styles" },
	{ file: 'components/ui/dialog.tsx', why: "shadcn's backdrop, bg-black/10, the same in light and dark" },
	{ file: 'components/ui/sheet.tsx', why: "shadcn's backdrop, bg-black/10, the same in light and dark" },
	{
		file: 'components/ui/alert-dialog.tsx',
		why: "shadcn's backdrop, bg-black/10, the same in light and dark",
	},
	{
		file: 'components/ui/chart.tsx',
		why: "shadcn's selectors that restyle recharts' own default colours ([stroke='#ccc'])",
	},
	{
		file: 'routes/settings/TwoStepSettings.tsx',
		why: 'a QR code must be dark on white to scan, in either theme',
	},
]

/**
 * Old screens that still use Tailwind's own palette (text-emerald-500 and the like).
 * This list only shrinks: a file leaves it when its v6 version lands, and no file joins it.
 */
export const PALETTE_OLD: string[] = [
	'auth/layout.tsx',
	'components/kit.tsx',
	'routes/databases/DatabasePage.tsx',
	'routes/deployments/Banners.tsx',
	'routes/deployments/StepIcon.tsx',
	'routes/deployments/StepLog.tsx',
	'routes/deployments/Timeline.tsx',
	'routes/servers/AddServerDialog.tsx',
	'routes/servers/ServersPage.tsx',
	'routes/services/DeploymentsTab.tsx',
	'routes/services/LogSearch.tsx',
	'routes/services/LogsTab.tsx',
	'routes/services/RunsTab.tsx',
	'routes/services/StagedBar.tsx',
	'shell/Bell.tsx',
]
