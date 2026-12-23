/** Apps' find box, still held to v7 (step 7 rebuilds the page). */
export const appsFind7 = {
	name: 'apps-find',
	draw: '#/apps',
	live: '/apps',
	elements: [
		{
			name: 'find',
			draw: '.searchbox:has(#appq)',
			live: 'label:has(input[aria-label="Find an app or a part"])',
		},
		{ name: 'find-input', draw: '#appq', live: 'input[aria-label="Find an app or a part"]' },
	],
}
