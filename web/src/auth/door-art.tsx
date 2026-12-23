// The picture beside the sign-in form (redesign/v10-refresh refresh-access.js gatePoster10): the product's
// layers with small ones around them, and a light running along the lines. Decoration only; the light
// stands still for people who ask for less motion.
const POINTS = [
	[102, 107],
	[474, 108],
	[96, 324],
	[480, 325],
	[288, 44],
	[288, 385],
] as const

/** The picture. */
export function DoorArt({ className }: { className?: string }) {
	return (
		<svg viewBox="0 0 576 430" aria-hidden className={className}>
			<defs>
				<linearGradient id="door-layer" x2=".8" y2="1">
					<stop stopColor="var(--door-art-1)" />
					<stop offset=".55" stopColor="var(--door-art-2)" />
					<stop offset="1" stopColor="var(--door-art-3)" />
				</linearGradient>
				<radialGradient id="door-glow">
					<stop stopColor="var(--door-art-glow)" stopOpacity=".66" />
					<stop offset="1" stopColor="var(--door-art-3)" stopOpacity="0" />
				</radialGradient>
			</defs>
			<ellipse cx="288" cy="226" rx="268" ry="192" fill="url(#door-glow)" />
			{POINTS.map(([x, y], i) => (
				<g key={`${x}-${y}`}>
					<path
						d={`M288 218 L${x} ${y}`}
						stroke="var(--door-art-line)"
						strokeOpacity=".6"
						strokeWidth="1.5"
					/>
					<path
						className="door-pulse"
						d={`M288 218 L${x} ${y}`}
						stroke="var(--door-art-spark)"
						strokeWidth="4"
						strokeLinecap="round"
						strokeDasharray="2 225"
						style={{ animationDelay: `-${i * 0.64}s` }}
					/>
					<g transform={`translate(${x} ${y})`}>
						<path
							d="M-35 0 0 -19 35 0v8L0 27-35 8Z"
							fill="var(--door-art-side)"
							stroke="var(--door-art-edge)"
						/>
						<path d="M-35 0 0 -19 35 0 0 19Z" fill="var(--door-art-top)" />
						<circle r="6" fill="var(--door-art-dot)" />
					</g>
				</g>
			))}
			{[255, 216, 177].map((y) => (
				<g key={y} transform={`translate(288 ${y})`}>
					<path
						d="M-106 0 0 -56 106 0V12L0 68-106 12Z"
						fill="var(--door-art-deep)"
						stroke="var(--door-art-top)"
					/>
					<path
						d="M-106 0 0 -56 106 0 0 56Z"
						fill="url(#door-layer)"
						stroke="var(--door-art-1)"
						strokeWidth="1.8"
					/>
					<path d="M0 56 106 0V12L0 68Z" fill="var(--door-art-deeper)" />
					{y === 177 && <path d="M-38 0 0 -20 38 0 0 20Z" fill="var(--door-art-dot)" />}
				</g>
			))}
		</svg>
	)
}
