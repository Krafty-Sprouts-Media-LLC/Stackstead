// The IDs people see (#2493), as the server's own names carry them (proto.ShortID): the last letters of
// a copy's id for an app, of its own for a part.

const last = (id: string, n: number) => id.replaceAll('-', '').slice(-n)

/** A copy of an app: in ss-vol-<id>-<name> and ss-env-<id>. */
export const copyId = (env: string) => last(env, 12)

/** A part: in ss-<id>-<version>-<n>. */
export const partId = (service: string) => last(service, 8)
