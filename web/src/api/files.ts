// The Files tab's API (issue #815, internal/api/files_handlers.go): a part's
// volumes, one folder of a volume, a text file, and the changes (save, new
// folder, rename, delete, upload). Each call names the part (service) and the
// volume; paths are relative to the volume's root and are built only from
// names the listing gave or a name typed without "/" (so never "../").
import { queryOptions } from '@tanstack/react-query'
import { ApiError, api } from './client'

/** A volume a part mounts: its name, where the part sees it, and whether this part may only read it. */
export interface PartVolume {
	name: string
	path: string
	readOnly: boolean
}

/** One name in a folder (proto.FileEntry). */
export interface FileEntry {
	name: string
	kind: 'file' | 'dir' | 'link' | 'other'
	size: number
	changed: string
}

/** One folder: what is in it, and whether the listing stopped at 1,000 names. */
export interface Folder {
	volume: string
	path: string
	readOnly: boolean
	entries?: FileEntry[]
	truncated?: boolean
}

const base = (ws: string, id: string) => `/api/v1/workspaces/${ws}/services/${id}/files`
const q = (volume: string, path?: string) =>
	new URLSearchParams({ volume, ...(path !== undefined ? { path } : {}) }).toString()

/** The volumes a part mounts. */
export const partVolumesQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'files'],
		queryFn: () => api<{ volumes: PartVolume[] }>(base(ws, id)),
	})

/** One folder of a volume, through the part that mounts it. */
export const folderQuery = (ws: string, id: string, volume: string, path: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'files', volume, path],
		queryFn: () => api<Folder>(`${base(ws, id)}?${q(volume, path)}`),
	})

/** A text file's contents (up to 1 MiB). */
export const textQuery = (ws: string, id: string, volume: string, path: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'files', volume, path, 'content'],
		queryFn: () => api<{ content: string; version: string }>(`${base(ws, id)}/content?${q(volume, path)}`),
		retry: false,
	})

/**
 * Saves a text file opened at version. The control server refuses (409,
 * files_changed) when the file changed since it was opened (#1234).
 */
export const saveText = (
	ws: string,
	id: string,
	volume: string,
	path: string,
	content: string,
	version: string,
) => api(`${base(ws, id)}/content?${q(volume)}`, { method: 'PUT', body: { path, content, version } })

/**
 * The text as it goes back to the file: a file that had Windows line endings
 * (CRLF) keeps them, though the editor shows plain line ends (#1234).
 */
export function withLineEnds(original: string, edited: string) {
	if (!original.includes('\r\n')) return edited
	return edited.replace(/\r?\n/g, '\r\n')
}

/** Makes a folder at path. */
export const makeFolder = (ws: string, id: string, volume: string, path: string) =>
	api(`${base(ws, id)}/folders?${q(volume, path)}`, { method: 'POST' })

/** Renames path to `to` (both from the volume's root). */
export const renameFile = (ws: string, id: string, volume: string, path: string, to: string) =>
	api(`${base(ws, id)}/rename?${q(volume)}`, { method: 'POST', body: { path, to } })

/** Deletes a file or a folder with what is in it. */
export const deleteFile = (ws: string, id: string, volume: string, path: string) =>
	api(`${base(ws, id)}?${q(volume, path)}`, { method: 'DELETE' })

/** Where a file or a folder (as .tar.gz) is downloaded from. */
export const downloadURL = (ws: string, id: string, volume: string, path: string, folder: boolean) =>
	`${base(ws, id)}/${folder ? 'archive' : 'download'}?${q(volume, path)}`

/**
 * Where a file is uploaded to (its bytes are the body). Without replace a
 * name that is there is refused (409, files_exists), so the tab asks first (#1234).
 */
export const uploadURL = (ws: string, id: string, volume: string, path: string, replace = false) =>
	`${base(ws, id)}/upload?${q(volume, path)}${replace ? '&replace=1' : ''}`

/**
 * Asks, before any byte is sent, whether an upload of size bytes to path would
 * be taken. It fails with the same refusals the upload would (files_exists,
 * files_too_big, files_space), so a large file is never sent only to be
 * refused; the upload itself checks again (#1234).
 */
export const uploadFits = (
	ws: string,
	id: string,
	volume: string,
	path: string,
	size: number,
	replace = false,
) => api(`${base(ws, id)}/upload-check?${q(volume, path)}&size=${size}${replace ? '&replace=1' : ''}`)

/**
 * Uploads one file, telling how far it is. A failure is an ApiError with the
 * control server's words; a dropped connection replaces nothing (the server
 * needs every byte it was told of).
 */
export function upload(url: string, file: File, onProgress: (sent: number) => void): Promise<void> {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest()
		x.open('PUT', url)
		x.withCredentials = true
		x.setRequestHeader('Content-Type', 'application/octet-stream')
		x.upload.onprogress = (e) => onProgress(e.loaded)
		x.onload = () => {
			if (x.status >= 200 && x.status < 300) return resolve()
			let e: { code?: string; message?: string } | undefined
			try {
				e = JSON.parse(x.responseText).error
			} catch {
				// not JSON: the words below
			}
			reject(
				new ApiError(
					x.status,
					e?.code ?? 'upload',
					e?.message ?? `The upload was refused (HTTP ${x.status}).`,
				),
			)
		}
		x.onerror = () =>
			reject(
				new ApiError(0, 'network', 'The connection to the control server dropped. Nothing was replaced.'),
			)
		x.send(file)
	})
}

/** Whether a name typed for a new folder or a rename is one name inside this folder. */
export function goodName(name: string) {
	const n = name.trim()
	return n !== '' && n !== '.' && n !== '..' && !n.includes('/') && !n.includes('\\') && !n.includes('\0')
}

/** A name's path from the volume's root, inside folder (a name never holds "/"). */
export const inFolder = (folder: string, name: string) => (folder ? `${folder}/${name}` : name)

/** One volume's SFTP (#815, internal/api/sftp_handlers.go): off, or on with how to connect. */
export interface Sftp {
	on: boolean
	/** The person may turn it on or off (an owner or admin). */
	canTurn: boolean
	/** The server's helper runs SFTP. */
	helper: boolean
	host?: string
	readOnly: boolean
	port?: number
	user?: string
	auth?: 'key' | 'password'
	/** When it ends by itself (RFC 3339). */
	until?: string
	since?: string
	/** The server's host key, as SHA256:... */
	hostKey?: string
	/** What the server last said: running, or why not. */
	running?: boolean
	problem?: string
	lasts: string
	runsAs: string
	firewall?: string
	/** Turned off, but the server may still answer it: why, in words. */
	closing?: string
}

const sftpBase = (ws: string, id: string, volume: string) => `${base(ws, id)}/sftp?${q(volume)}`

/** The SFTP card of a volume, through the part that mounts it. */
export const sftpQuery = (ws: string, id: string, volume: string) =>
	queryOptions({
		queryKey: ['services', ws, id, 'files', volume, 'sftp'],
		queryFn: () => api<Sftp>(sftpBase(ws, id, volume)),
	})

/** Turns SFTP on for 7 days with a new sign-in, given here once: a private key, or a password. */
export const sftpOn = (ws: string, id: string, volume: string, auth: 'key' | 'password') =>
	api<{ sftp: Sftp; privateKey?: string; password?: string }>(sftpBase(ws, id, volume), {
		method: 'POST',
		body: { auth },
	})

/** Turns SFTP off at once, ending every open session. */
export const sftpOff = (ws: string, id: string, volume: string) =>
	api<{ sftp?: Sftp }>(sftpBase(ws, id, volume), { method: 'DELETE' })
