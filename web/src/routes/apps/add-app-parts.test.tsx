// A database's name in Add an app (#2402).
import { render, screen } from '@testing-library/react'
import type { ComponentProps } from 'react'
import { expect, it } from 'vitest'
import { PartRow } from '@/routes/apps/AddAppParts'

type Part = ComponentProps<typeof PartRow>['part']
const part = (engine: string, version: string) =>
	({ name: 'db', kind: 'database', engine, version, what: 'A database', memoryMb: 512 }) as Part

it.each([
	['clickhouse', '26.8', 'ClickHouse 26.8'],
	['clickhouse', '26.8.78.4', 'ClickHouse 26.8'],
	['postgres', '18.1', 'PostgreSQL 18'],
])('%s %s is %s', (engine, version, name) => {
	render(
		<PartRow part={part(engine, version)} suggested={512} askPort={false} room={null} onChange={() => {}} />,
	)
	expect(screen.getByText(name)).toBeInTheDocument()
})
