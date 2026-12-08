// NFR-P8 : count.js 의 압축 전송 크기는 3KB 이하여야 한다.
import { readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const limit = 3 * 1024
const size = gzipSync(readFileSync(new URL('./dist/count.js', import.meta.url))).length
console.log(`count.js gzip ${size} bytes (limit ${limit})`)
if (size > limit) process.exit(1)
