// The dashboard's only way to call the control server API. Requests send the
// session cookie and JSON; every failure becomes an ApiError whose message is
// written for people (what happened and what to do).

/** A failed API call. `message` is safe to show as is; `detail` is technical. */
export class ApiError extends Error {
	readonly status: number
	readonly code: string
	readonly detail?: string

	constructor(status: number, code: string, message: string, detail?: string) {
		super(message)
		this.name = 'ApiError'
		this.status = status
		this.code = code
		this.detail = detail
	}
}

/** Request options: like fetch, but `body` is any JSON-serialisable value. */
export type ApiInit = Omit<RequestInit, 'body'> & { body?: unknown }

/** Calls the API and returns the parsed JSON body, or throws ApiError. */
export async function api<T>(path: string, init: ApiInit = {}): Promise<T> {
	const { body, headers, ...rest } = init
	const h = new Headers(headers)
	h.set('Accept', 'application/json')
	// Every change is marked as JSON, even one without a body: the control
	// server refuses changes without it, which is what stops request forgery.
	const method = (rest.method ?? 'GET').toUpperCase()
	if (body !== undefined || (method !== 'GET' && method !== 'HEAD')) h.set('Content-Type', 'application/json')

	let res: Response
	try {
		res = await fetch(path, {
			...rest,
			headers: h,
			credentials: 'include',
			body: body === undefined ? undefined : JSON.stringify(body),
		})
	} catch {
		throw new ApiError(
			0,
			'network',
			'Could not reach the control server. Check your connection, then try again.',
		)
	}

	const text = await res.text()
	let data: unknown
	try {
		data = text ? JSON.parse(text) : {}
	} catch {
		throw new ApiError(
			res.status,
			'unexpected_response',
			'The control server sent an answer the dashboard could not read. Try again in a moment.',
			`HTTP ${res.status}`,
		)
	}

	if (!res.ok) {
		const e = (data as { error?: { code?: string; message?: string; detail?: string } }).error
		throw new ApiError(
			res.status,
			e?.code ?? 'unexpected_response',
			e?.message ?? 'Something went wrong on the control server.',
			e?.detail,
		)
	}
	return data as T
}
