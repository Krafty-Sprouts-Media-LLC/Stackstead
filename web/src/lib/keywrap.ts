// Opening a key wrapped by a helper (internal/keywrap in Go), for "Show
// recovery key": the browser makes a one-time key pair, sends the public half,
// a helper wraps the backup key to it, and only this page can open it. The
// private key can't be exported and lives only as long as the page keeps it.
//
// Format: ephemeral public key (65) || nonce (12) || AES-256-GCM ciphertext;
// AES key = HKDF-SHA256(ECDH secret, salt empty, info "stackstead backup key
// v1"); additional data = the recipient's 65-byte public key.

const INFO = new TextEncoder().encode('stackstead backup key v1')

/** A one-time P-256 key pair; the private key can't be exported. */
export async function newPair(): Promise<{ publicRaw: Uint8Array<ArrayBuffer>; privateKey: CryptoKey }> {
	const pair = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, false, ['deriveBits'])
	const publicRaw = new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey))
	return { publicRaw, privateKey: pair.privateKey }
}

/** Opens a wrapped secret; publicRaw is the recipient's (this page's) public key. */
export async function unwrap(
	privateKey: CryptoKey,
	publicRaw: Uint8Array<ArrayBuffer>,
	wrapped: Uint8Array<ArrayBuffer>,
): Promise<Uint8Array<ArrayBuffer>> {
	if (wrapped.length < 65 + 12 + 16) throw new Error('The wrapped key is too short.')
	const eph = await crypto.subtle.importKey(
		'raw',
		wrapped.slice(0, 65),
		{ name: 'ECDH', namedCurve: 'P-256' },
		false,
		[],
	)
	const shared = await crypto.subtle.deriveBits({ name: 'ECDH', public: eph }, privateKey, 256)
	const hkdf = await crypto.subtle.importKey('raw', shared, 'HKDF', false, ['deriveKey'])
	const aes = await crypto.subtle.deriveKey(
		{ name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(), info: INFO },
		hkdf,
		{ name: 'AES-GCM', length: 256 },
		false,
		['decrypt'],
	)
	const out = await crypto.subtle.decrypt(
		{ name: 'AES-GCM', iv: wrapped.slice(65, 77), additionalData: publicRaw },
		aes,
		wrapped.slice(77),
	)
	return new Uint8Array(out)
}

/**
 * Wraps secret to a helper's public key (to, 65 raw bytes), in the format
 * unwrap and Go's keywrap.Unwrap open: so a helper can check a key from a kit
 * without the control server ever reading it.
 */
export async function wrap(
	to: Uint8Array<ArrayBuffer>,
	secret: Uint8Array<ArrayBuffer>,
): Promise<Uint8Array<ArrayBuffer>> {
	const recipient = await crypto.subtle.importKey('raw', to, { name: 'ECDH', namedCurve: 'P-256' }, false, [])
	const eph = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, false, ['deriveBits'])
	const ephRaw = new Uint8Array(await crypto.subtle.exportKey('raw', eph.publicKey))
	const shared = await crypto.subtle.deriveBits({ name: 'ECDH', public: recipient }, eph.privateKey, 256)
	const hkdf = await crypto.subtle.importKey('raw', shared, 'HKDF', false, ['deriveKey'])
	const aes = await crypto.subtle.deriveKey(
		{ name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(), info: INFO },
		hkdf,
		{ name: 'AES-GCM', length: 256 },
		false,
		['encrypt'],
	)
	const nonce = crypto.getRandomValues(new Uint8Array(12))
	const sealed = new Uint8Array(
		await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce, additionalData: to }, aes, secret),
	)
	const out = new Uint8Array(ephRaw.length + nonce.length + sealed.length)
	out.set(ephRaw)
	out.set(nonce, ephRaw.length)
	out.set(sealed, ephRaw.length + nonce.length)
	return out
}

/** base64url without padding, as the API and the Go vector use. */
export function toB64(b: Uint8Array): string {
	let s = ''
	for (const x of b) s += String.fromCharCode(x)
	return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** Reads base64 or base64url, with or without padding. */
export function fromB64(s: string): Uint8Array<ArrayBuffer> {
	const std = s.replace(/-/g, '+').replace(/_/g, '/')
	const bin = atob(std + '='.repeat((4 - (std.length % 4)) % 4))
	return Uint8Array.from(bin, (c) => c.charCodeAt(0))
}
