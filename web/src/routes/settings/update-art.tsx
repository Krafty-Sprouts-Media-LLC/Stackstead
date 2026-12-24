// The picture on Updates (redesign/v10-refresh update.js upArtwork10): a new layer settling on a server.
// Decoration only; it moves while an update runs, and never for people who ask for less motion.
import { cn } from '@/lib/utils'

const TRACES = [
	'M179 157 118 125H51L7 100',
	'M182 175 109 214H65L8 245',
	'M268 155 332 121H398L453 91',
	'M268 176 353 222H418L465 248',
	'M222 189V226L195 242V268',
	'M239 182V214L286 241H308L345 265',
]
const KNOTS = [
	[118, 125],
	[109, 214],
	[332, 121],
	[353, 222],
	[195, 242],
	[286, 241],
]

/** One layer: its front, its right side and its top. */
function Plate({ y, n }: { y: number; n: 1 | 2 | 3 }) {
	const top = n === 3
	return (
		<g transform={`translate(224 ${y})`}>
			<path d="M-82 0V12 Q-82 16 -76 19L-8 55Q0 59 8 55L76 19Q82 16 82 12V0Z" fill={`var(--up-front-${n})`} />
			<path d="M0 45V57L8 55L76 19Q82 16 82 12V0Z" fill={`var(--up-side-${n})`} />
			<path
				d="M-77 -5 -8 -42Q0 -46 8 -42L77 -5Q87 0 77 5L8 42Q0 46 -8 42L-77 5Q-87 0 -77 -5Z"
				fill={top ? 'url(#up-top)' : 'url(#up-plate)'}
				stroke={top ? 'var(--up-edge-top)' : 'var(--up-edge)'}
				strokeWidth="1.2"
			/>
			{top ? (
				<g
					transform="matrix(1 .52 -1 .52 0 0)"
					fill="none"
					stroke="var(--up-light)"
					strokeWidth="5.6"
					strokeLinecap="round"
					strokeLinejoin="round"
				>
					<path d="M-20 2a20 20 0 0 1 35-15l4 5m0-12v12H7M20-2a20 20 0 0 1-35 15l-4-5m0 12V8h12" />
				</g>
			) : (
				<>
					<path d="M21 39 58 19" stroke="var(--up-line)" strokeLinecap="round" strokeWidth="3" />
					<circle cx="68" cy="14" r="2.6" fill="var(--up-lamp)" />
					<path d="m-67 16 5 3m5 3 5 3" stroke="var(--up-light)" strokeWidth="3" strokeLinecap="round" />
				</>
			)}
		</g>
	)
}

/** The picture; `moving` while an update runs. */
export function UpdateArt({ moving }: { moving: boolean }) {
	return (
		<svg
			aria-hidden
			data-match="up-art"
			viewBox="0 0 456 266"
			fill="none"
			className="absolute top-1/2 right-0 max-h-24/25 w-11/25 -translate-y-1/2 text-up-trace @max-host-m/page:w-19/50 @max-host-s/page:top-15.75 @max-host-s/page:w-9/25 @max-host-s/page:translate-y-0 @max-up-xs/page:top-16.75 @max-up-xs/page:w-37/100"
		>
			<defs>
				<linearGradient id="up-top" x1="0" y1="0" x2=".92" y2="1">
					<stop stopColor="var(--up-top-1)" />
					<stop offset="1" stopColor="var(--up-top-2)" />
				</linearGradient>
				<linearGradient id="up-beam" x2="0" y2="1">
					<stop stopColor="var(--up-top-1)" stopOpacity=".55" />
					<stop offset="1" stopColor="var(--up-top-1)" stopOpacity=".03" />
				</linearGradient>
				<linearGradient id="up-plate">
					<stop stopColor="var(--up-plate-1)" />
					<stop offset="1" stopColor="var(--up-plate-2)" />
				</linearGradient>
				<radialGradient id="up-shadow">
					<stop stopColor="var(--up-shadow)" stopOpacity=".32" />
					<stop offset="1" stopColor="var(--up-shadow)" stopOpacity="0" />
				</radialGradient>
			</defs>
			<ellipse cx="224" cy="188" rx="144" ry="66" fill="url(#up-shadow)" />
			{TRACES.map((d, i) => (
				<g key={d}>
					<path d={d} stroke="currentColor" opacity=".33" strokeWidth="1.5" />
					<path
						className={cn(moving && 'up-current')}
						d={d}
						stroke="currentColor"
						strokeWidth="3"
						strokeDasharray="5 200"
						strokeLinecap="round"
						style={{ animationDelay: `-${i * 0.43}s` }}
					/>
				</g>
			))}
			{KNOTS.map(([x, y]) => (
				<circle key={x} cx={x} cy={y} r="4" stroke="currentColor" strokeWidth="2" fill="var(--surface)" />
			))}
			<path d="m224 111 109 58-109 58-109-58Z" stroke="currentColor" strokeDasharray="4 5" opacity=".6" />
			<Plate y={159} n={1} />
			<Plate y={137} n={2} />
			<path d="M145 70v68l79 43 79-43V70Z" fill="url(#up-beam)" />
			<path d="M145 72v65m158-65v65m-79-22v65" stroke="currentColor" opacity=".6" strokeDasharray="3 4" />
			<g className={cn(moving && 'up-float')}>
				<Plate y={69} n={3} />
			</g>
			<path
				d="M118 55v16m-8-8h16m212-15v22m-11-11h22m-40 10v9m-5-4h10"
				stroke="currentColor"
				strokeWidth="2.5"
				strokeLinecap="round"
			/>
		</svg>
	)
}
