// Table: rows, plus the empty, loading and failed states.
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { type Column, Table } from './Table'

type Row = { name: string; cpu: number }
const columns: Column<Row>[] = [
	{ id: 'name', header: 'Name', cell: (r) => r.name },
	{ id: 'cpu', header: 'CPU', cell: (r) => `${r.cpu}%` },
]

describe('Table', () => {
	it('renders headers and rows', () => {
		render(<Table columns={columns} rows={[{ name: 'edge-01', cpu: 12 }]} rowKey={(r) => r.name} />)
		expect(screen.getByRole('columnheader', { name: 'CPU' })).toBeInTheDocument()
		expect(screen.getByRole('cell', { name: '12%' })).toBeInTheDocument()
	})

	it('shows the empty message', () => {
		render(<Table columns={columns} rows={[]} rowKey={(r) => r.name} empty="No servers yet." />)
		expect(screen.getByText('No servers yet.')).toBeInTheDocument()
	})

	it('shows loading and failure states instead of rows', () => {
		const { rerender } = render(<Table columns={columns} rows={undefined} rowKey={(r) => r.name} loading />)
		expect(screen.getByText('Loading...')).toBeInTheDocument()
		rerender(
			<Table columns={columns} rows={undefined} rowKey={(r) => r.name} error="Could not load servers." />,
		)
		expect(screen.getByRole('alert')).toHaveTextContent('Could not load servers.')
	})
})
