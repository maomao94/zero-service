// 开放网关请求签名实现。
//
// 监控平台通过 HTTP 访问测试环境时不是安全上下文，浏览器可能不提供 crypto.subtle，
// 因此这里用纯 TypeScript 实现 SHA-256 / HMAC-SHA256，避免受部署协议限制。

const K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
])

const INITIAL_HASH = new Uint32Array([
  0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
])

function rotr(value: number, bits: number): number {
  return (value >>> bits) | (value << (32 - bits))
}

function utf8Bytes(value: string): Uint8Array {
  return new TextEncoder().encode(value)
}

function sha256Bytes(input: Uint8Array): Uint8Array {
  const paddedLength = Math.ceil((input.length + 9) / 64) * 64
  const padded = new Uint8Array(paddedLength)
  padded.set(input)
  padded[input.length] = 0x80

  const bitLength = input.length * 8
  const highBits = Math.floor(bitLength / 0x100000000)
  const lowBits = bitLength >>> 0
  const lengthOffset = paddedLength - 8
  padded[lengthOffset] = (highBits >>> 24) & 0xff
  padded[lengthOffset + 1] = (highBits >>> 16) & 0xff
  padded[lengthOffset + 2] = (highBits >>> 8) & 0xff
  padded[lengthOffset + 3] = highBits & 0xff
  padded[lengthOffset + 4] = (lowBits >>> 24) & 0xff
  padded[lengthOffset + 5] = (lowBits >>> 16) & 0xff
  padded[lengthOffset + 6] = (lowBits >>> 8) & 0xff
  padded[lengthOffset + 7] = lowBits & 0xff

  const hash = new Uint32Array(INITIAL_HASH)
  const words = new Uint32Array(64)
  for (let offset = 0; offset < padded.length; offset += 64) {
    for (let i = 0; i < 16; i += 1) {
      const index = offset + i * 4
      words[i] =
        ((padded[index] << 24) |
          (padded[index + 1] << 16) |
          (padded[index + 2] << 8) |
          padded[index + 3]) >>>
        0
    }
    for (let i = 16; i < 64; i += 1) {
      const w0 = words[i - 15]
      const w1 = words[i - 2]
      const s0 = (rotr(w0, 7) ^ rotr(w0, 18) ^ (w0 >>> 3)) >>> 0
      const s1 = (rotr(w1, 17) ^ rotr(w1, 19) ^ (w1 >>> 10)) >>> 0
      words[i] = (words[i - 16] + s0 + words[i - 7] + s1) >>> 0
    }

    let a = hash[0]
    let b = hash[1]
    let c = hash[2]
    let d = hash[3]
    let e = hash[4]
    let f = hash[5]
    let g = hash[6]
    let h = hash[7]
    for (let i = 0; i < 64; i += 1) {
      const s1 = (rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)) >>> 0
      const ch = ((e & f) ^ (~e & g)) >>> 0
      const temp1 = (h + s1 + ch + K[i] + words[i]) >>> 0
      const s0 = (rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)) >>> 0
      const maj = ((a & b) ^ (a & c) ^ (b & c)) >>> 0
      const temp2 = (s0 + maj) >>> 0
      h = g
      g = f
      f = e
      e = (d + temp1) >>> 0
      d = c
      c = b
      b = a
      a = (temp1 + temp2) >>> 0
    }

    hash[0] = (hash[0] + a) >>> 0
    hash[1] = (hash[1] + b) >>> 0
    hash[2] = (hash[2] + c) >>> 0
    hash[3] = (hash[3] + d) >>> 0
    hash[4] = (hash[4] + e) >>> 0
    hash[5] = (hash[5] + f) >>> 0
    hash[6] = (hash[6] + g) >>> 0
    hash[7] = (hash[7] + h) >>> 0
  }

  const output = new Uint8Array(32)
  for (let i = 0; i < 8; i += 1) {
    output[i * 4] = (hash[i] >>> 24) & 0xff
    output[i * 4 + 1] = (hash[i] >>> 16) & 0xff
    output[i * 4 + 2] = (hash[i] >>> 8) & 0xff
    output[i * 4 + 3] = hash[i] & 0xff
  }
  return output
}

function concatBytes(a: Uint8Array, b: Uint8Array): Uint8Array {
  const output = new Uint8Array(a.length + b.length)
  output.set(a, 0)
  output.set(b, a.length)
  return output
}

function toHex(bytes: Uint8Array): string {
  let output = ''
  for (let i = 0; i < bytes.length; i += 1) {
    output += bytes[i].toString(16).padStart(2, '0')
  }
  return output
}

export function sha256Hex(value: string | Uint8Array): string {
  return toHex(sha256Bytes(typeof value === 'string' ? utf8Bytes(value) : value))
}

export function hmacSha256Hex(message: string, key: string): string {
  const keyBytes = utf8Bytes(key)
  const normalizedKey = keyBytes.length > 64 ? sha256Bytes(keyBytes) : keyBytes
  const block = new Uint8Array(64)
  block.set(normalizedKey)
  const ipad = new Uint8Array(64)
  const opad = new Uint8Array(64)
  for (let i = 0; i < 64; i += 1) {
    ipad[i] = block[i] ^ 0x36
    opad[i] = block[i] ^ 0x5c
  }
  const inner = sha256Bytes(concatBytes(ipad, utf8Bytes(message)))
  return toHex(sha256Bytes(concatBytes(opad, inner)))
}

export function createNonce(): string {
  const bytes = new Uint8Array(16)
  const cryptoApi = globalThis.crypto
  if (cryptoApi && typeof cryptoApi.getRandomValues === 'function') {
    cryptoApi.getRandomValues(bytes)
  } else {
    for (let i = 0; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256)
    }
  }
  return toHex(bytes)
}

export function buildGatewaySignHeader(appId: string, signKey: string, bodyText: string): string {
  const bodyHash = sha256Hex(bodyText)
  const canonical = ['v1', appId, '/v1/gateway', bodyHash].join('\n')
  return `v1:${hmacSha256Hex(canonical, signKey)}`
}
