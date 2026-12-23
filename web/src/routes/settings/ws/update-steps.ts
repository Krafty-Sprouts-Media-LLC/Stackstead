// The steps of an update of Stackstead, shown on the control server's Overview and on Updates.

/** The four steps, in order: its name, what it does, and which of the update's own words puts it there. */
export const UPDATE_STEPS: { name: string; what: string; at: string }[] = [
	{
		name: 'Download release',
		what: 'Fetch it and check that it is signed by Stackstead.',
		at: 'downloading',
	},
	{ name: 'Back up Stackstead', what: 'Save its database and settings.', at: 'backing up' },
	{ name: 'Install the update', what: 'Restart the control server and reconnect.', at: 'updating' },
	{ name: 'Check server helpers', what: 'Each server’s helper connects again.', at: '' },
]

/** Each step as done, running or waiting, from the update's own step (the real status). */
export function updateSteps(step: string, finished = false): ('ok' | 'run' | 'wait')[] {
	const at = UPDATE_STEPS.findIndex((s) => s.at !== '' && s.at === step)
	return UPDATE_STEPS.map((_, i) => (finished || (at >= 0 && i < at) ? 'ok' : i === at ? 'run' : 'wait'))
}
