// What a machine is and what it reports about itself (redesign/v10-refresh refresh.js hostInfo10): its
// size, system, helper, Docker, proxy, firewall and the rest, each a name, a value and what to know.
// Something wrong has its state's colour.
import type { ReactNode } from 'react'
import { Dot, type DotTone } from '@/components/dot'
import { Jump, Panel } from '@/components/panel'

/** One detail. */
export interface Detail {
	id: string
	label: string
	value: ReactNode
	note?: ReactNode
	/** Shown as a dot before the value, for what the machine reports. */
	tone?: DotTone
}

/** The panel; `name` is the machine's. */
export function SystemDetails({
	name,
	details,
	settings,
}: {
	name: string
	details: Detail[]
	/** Where its Settings are. */
	settings: string
}) {
	return (
		<Panel title="System details" v7="details" action={<Jump href={settings}>Settings</Jump>}>
			<dl
				aria-label={`What ${name} is`}
				className="m-0 grid grid-cols-3 gap-4.5 px-5.5 py-5 @max-host-m/page:grid-cols-2 @max-host-s/page:p-4 @max-host-xs/page:grid-cols-1"
			>
				{details.map((d) => (
					<div key={d.id} data-v7="detail" className="min-w-0">
						<dt className="mb-1 text-fine text-ink-2">{d.label}</dt>
						<dd className="m-0 flex items-baseline gap-1.5 text-ui font-jump wrap-anywhere">
							{d.tone && d.tone !== 'ok' && <Dot tone={d.tone} className="self-center" />}
							<span className="min-w-0">{d.value}</span>
						</dd>
						{d.note && <dd className="m-0 mt-0.5 text-fine text-ink-3">{d.note}</dd>}
					</div>
				))}
			</dl>
		</Panel>
	)
}
