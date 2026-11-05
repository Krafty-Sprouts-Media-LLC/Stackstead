// The start page until the real screens land (Tasks 16 and 17): it proves the
// dashboard, the API client and the control server are wired together.
import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import type { SetupStatus } from '../api/types'
import { PRODUCT_NAME } from '../brand'
import { Card } from '../ui/Card'
import { Status } from '../ui/Status'
import { MUTED } from '../ui/tone'
import { Verdict } from '../ui/Verdict'

/** Shows whether the control server answers and whether setup is still needed. */
export function HomePage() {
	const setup = useQuery({
		queryKey: ['setup-status'],
		queryFn: () => api<SetupStatus>('/api/v1/setup/status'),
	})
	return (
		<main className="mx-auto w-full max-w-[1100px] px-4 py-10 md:px-8">
			<h1 className="text-xl font-semibold tracking-tight md:text-2xl">{PRODUCT_NAME}</h1>
			<p className={`mt-1 text-[13px] ${MUTED}`}>Control centre</p>
			<div className="mt-6">
				<Card title="Control server">
					{setup.isPending && <Status tone="run" label="Checking" />}
					{setup.isError && <Verdict tone="err">{setup.error.message}</Verdict>}
					{setup.data && (
						<Verdict tone={setup.data.needed ? 'warn' : 'ok'}>
							{setup.data.needed
								? 'The control server is running and waiting for first-time setup. Open the setup link printed in its log.'
								: 'The control server is running and set up.'}
						</Verdict>
					)}
				</Card>
			</div>
		</main>
	)
}
