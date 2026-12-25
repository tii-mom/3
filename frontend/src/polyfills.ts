// @ton/core/@tonconnect/ui use the Node Buffer API in browser builds.
import { Buffer } from 'buffer'

const globalScope = globalThis as typeof globalThis & { Buffer?: typeof Buffer }
if (!globalScope.Buffer) {
  globalScope.Buffer = Buffer
}
