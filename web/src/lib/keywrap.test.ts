// The browser opens what Go wraps (internal/keywrap): the shared vector in
// internal/keywrap/testdata/vector.json was made by the Go test, which keeps
// this copy (testdata/keywrap-vector.json) the same.
import { describe, expect, it } from 'vitest'
import { fromB64, newPair, toB64, unwrap } from './keywrap'
import vectorJSON from './testdata/keywrap-vector.json'


const vector = vectorJSON as {
	jwk: JsonWebKey
	public: string
	wrapped: string
	secret: string
}

describe('keywrap', () => {
	it('unwrap opens the Go vector', async () => {
		const key = await crypto.subtle.importKey(
			'jwk',
			{ ...vector.jwk, ext: true },
			{ name: 'ECDH', namedCurve: 'P-256' },
			false,
			['deriveBits'],
		)
		const got = await unwrap(key, fromB64(vector.public), fromB64(vector.wrapped))
		expect(toB64(got)).toBe(vector.secret)
	})

	it('unwrap refuses a changed byte', async () => {
		const key = await crypto.subtle.importKey(
			'jwk',
			{ ...vector.jwk, ext: true },
			{ name: 'ECDH', namedCurve: 'P-256' },
			false,
			['deriveBits'],
		)
		const w = fromB64(vector.wrapped)
		w[70] ^= 1
		await expect(unwrap(key, fromB64(vector.public), w)).rejects.toThrow()
	})

	it('newPair gives a 65-byte public key and a private key that cannot be exported', async () => {
		const p = await newPair()
		expect(p.publicRaw.length).toBe(65)
		expect(p.privateKey.extractable).toBe(false)
	})
})
