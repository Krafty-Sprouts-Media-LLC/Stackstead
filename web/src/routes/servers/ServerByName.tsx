// A server's address carries its name (issue 453; names are unique among a
// workspace's servers). This finds its id in the servers list, which the pages
// use with the API; an id in the address works too.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { serversQuery } from '@/routes/servers/queries'
import { useCurrentWorkspace } from '@/workspace'

/** Renders children with the id of the server named name; while the list loads, nothing. */
export function ServerByName({ name, children }: { name: string; children: (id: string) => ReactNode }) {
	const w = useCurrentWorkspace()
	const list = useQuery(serversQuery(w.id))
	if (list.isPending) return null
	const found = list.data?.find((s) => s.name === name || s.id === name)
	// Not in the list: the page asks the API with what it has and says it is not found.
	return <>{children(found?.id ?? name)}</>
}
