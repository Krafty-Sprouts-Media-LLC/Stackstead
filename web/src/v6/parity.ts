// The parity map: every route of the dashboard, and whether its screen is v6
// yet. The drift test (src/test/drift.test.ts) fails when a route is missing
// here, when an entry names a route that no longer exists, or when a v6
// screen's files use anything but v6's tokens and pieces.
// A screen turns 'v6' in the same change that deletes its old version.
// Design: docs/superpowers/specs/2026-11-23-dashboard-v6-design.md, section 8.

/** One screen: its route as the router writes it, its name on screen, its state, the files that draw it. */
export type Screen = { path: string; name: string; state: 'old' | 'v6'; files: string[] }

export const PARITY: Screen[] = [
	{ path: '/', name: 'Sign-in landing', state: 'v6', files: ['v6/auth/NoWorkspacePage.tsx'] },
	{ path: '/setup', name: 'Setup', state: 'v6', files: ['v6/auth/SetupPage.tsx'] },
	{ path: '/signin', name: 'Sign in', state: 'v6', files: ['v6/auth/SignInPage.tsx'] },
	{ path: '/signin/code', name: 'Two-step code', state: 'v6', files: ['v6/auth/CodePage.tsx'] },
	{ path: '/invite/$token', name: 'Invitation', state: 'v6', files: ['v6/auth/InvitePage.tsx'] },
	{ path: '/reset/$token', name: 'Password reset', state: 'v6', files: ['v6/auth/ResetPage.tsx'] },
	{ path: '/github', name: 'GitHub connected', state: 'v6', files: ['v6/settings/GitHubLanding.tsx'] },
	{
		path: '/w/$ws',
		name: 'Home',
		state: 'v6',
		files: ['v6/home/HomePage.tsx', 'v6/home/FirstRun.tsx', 'v6/home/attention.ts'],
	},
	{ path: '/w/$ws/new/app', name: 'Add an app', state: 'v6', files: ['v6/apps/AddAppPage.tsx'] },
	{ path: '/w/$ws/projects', name: 'Apps', state: 'v6', files: ['v6/apps/AppsPage.tsx'] },
	{
		path: '/w/$ws/projects/$id',
		name: 'One app',
		state: 'v6',
		files: ['v6/apps/AppPage.tsx', 'v6/app/parts-map.tsx', 'v6/app/part-panel.tsx', 'v6/app/app-header.tsx'],
	},
	{
		path: '/w/$ws/projects/$id/$section',
		name: "An app's section",
		state: 'v6',
		files: ['v6/apps/AppSection.tsx', 'v6/apps/SharedVariables.tsx', 'v6/apps/EnvironmentBranch.tsx'],
	},
	{
		path: '/w/$ws/services/$id',
		name: 'A part',
		state: 'v6',
		files: ['v6/part/PartPage.tsx', 'v6/part/Overview.tsx', 'v6/part/Settings.tsx', 'v6/part/StagedBar.tsx'],
	},
	{
		path: '/w/$ws/services/$id/$section',
		name: "A part's section",
		state: 'v6',
		files: ['v6/part/PartPage.tsx', 'v6/part/Overview.tsx', 'v6/part/Settings.tsx', 'v6/part/StagedBar.tsx'],
	},
	{ path: '/w/$ws/databases', name: 'Databases', state: 'v6', files: ['v6/databases/DatabasesPage.tsx'] },
	{
		path: '/w/$ws/databases/$id',
		name: 'A database part',
		state: 'v6',
		files: ['v6/databases/DatabasePage.tsx'],
	},
	{
		path: '/w/$ws/databases/$id/$section',
		name: "A database part's section",
		state: 'v6',
		files: ['v6/databases/DatabasePage.tsx'],
	},
	{
		path: '/w/$ws/deployments',
		name: 'Deployments',
		state: 'v6',
		files: ['v6/deployments/DeploymentsPage.tsx'],
	},
	{
		path: '/w/$ws/deployments/$id',
		name: 'One deployment',
		state: 'v6',
		files: ['v6/deployments/DeploymentPage.tsx', 'v6/deployments/Timeline.tsx', 'v6/deployments/StepLog.tsx'],
	},
	{ path: '/w/$ws/servers', name: 'Servers', state: 'v6', files: ['v6/servers/ServersPage.tsx'] },
	{ path: '/w/$ws/servers/$id', name: 'One server', state: 'v6', files: ['v6/servers/ServerPage.tsx'] },
	{
		path: '/w/$ws/servers/$id/$section',
		name: "A server's section",
		state: 'v6',
		files: ['v6/servers/ServerSection.tsx', 'v6/servers/Builds.tsx', 'v6/servers/head.tsx'],
	},
	{ path: '/w/$ws/activity', name: 'Activity', state: 'v6', files: ['v6/activity/ActivityPage.tsx'] },
	{
		path: '/w/$ws/settings',
		name: 'Settings',
		state: 'v6',
		files: ['v6/settings/ws/WorkspaceSettings.tsx', 'v6/settings/engine.tsx'],
	},
	{
		path: '/w/$ws/settings/$section',
		name: 'A settings section',
		state: 'v6',
		files: ['v6/settings/ws/WorkspaceSettings.tsx', 'v6/settings/engine.tsx'],
	},
	{
		path: '/w/$ws/settings/control/$sub',
		name: "The control server's settings",
		state: 'v6',
		files: ['v6/settings/ws/ControlServerSettings.tsx', 'v6/settings/engine.tsx'],
	},
	{
		path: '/w/$ws/backups',
		name: 'Backups',
		state: 'v6',
		files: [
			'v6/backups/BackupsPage.tsx',
			'v6/backups/Coverage.tsx',
			'v6/backups/Runs.tsx',
			'v6/backups/Policies.tsx',
			'v6/backups/Storage.tsx',
			'v6/backups/Key.tsx',
		],
	},
	{
		path: '/w/$ws/backups/$section',
		name: 'A backups section',
		state: 'v6',
		files: [
			'v6/backups/BackupsPage.tsx',
			'v6/backups/Coverage.tsx',
			'v6/backups/Runs.tsx',
			'v6/backups/Policies.tsx',
			'v6/backups/Storage.tsx',
			'v6/backups/Key.tsx',
		],
	},
	{
		path: '/w/$ws/backups/restores/$id',
		name: 'One restore',
		state: 'v6',
		files: ['v6/backups/RestorePage.tsx'],
	},
	{ path: '/w/$ws/alerts', name: 'Alerts', state: 'v6', files: ['v6/alerts/AlertsPage.tsx'] },
	{ path: '/w/$ws/alerts/history', name: 'Alerts history', state: 'v6', files: ['v6/alerts/AlertsPage.tsx'] },
	{
		path: '/w/$ws/uptime',
		name: 'Uptime',
		state: 'v6',
		files: ['v6/uptime/UptimePage.tsx', 'v6/uptime/Checkins.tsx'],
	},
	{ path: '/w/$ws/uptime/$id', name: 'One uptime check', state: 'v6', files: ['v6/uptime/CheckPage.tsx'] },
	{
		path: '/w/$ws/uptime/checkins',
		name: 'Check-ins',
		state: 'v6',
		files: ['v6/uptime/UptimePage.tsx', 'v6/uptime/Checkins.tsx'],
	},
	{
		path: '/w/$ws/imports',
		name: 'Moving in from Dokploy',
		state: 'v6',
		files: ['v6/imports/ImportsPage.tsx'],
	},
	{
		path: '/w/$ws/imports/$id',
		name: 'One move',
		state: 'v6',
		files: [
			'v6/imports/ImportPage.tsx',
			'v6/imports/steps/Hosts.tsx',
			'v6/imports/steps/Report.tsx',
			'v6/imports/steps/Moving.tsx',
			'v6/imports/steps/Finish.tsx',
		],
	},
]
