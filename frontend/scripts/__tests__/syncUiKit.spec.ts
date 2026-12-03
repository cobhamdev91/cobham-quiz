import crypto from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
// @ts-expect-error ESM script module verified directly by Vitest
import { syncFromSource, verifyVendored } from '../sync-ui-kit.mjs'

function sha256(buf: Buffer): string {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

describe('sync-ui-kit vendoring verification', () => {
  it('verifies valid synced tarballs and fails on tampered tarball or lock mismatch', () => {
    const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'cobham-quiz-uikit-'))
    try {
      const sourceDir = path.join(tmpRoot, 'source-kit')
      const releaseDir = path.join(sourceDir, 'release')
      const consumerDir = path.join(tmpRoot, 'consumer-frontend')
      fs.mkdirSync(releaseDir, { recursive: true })
      fs.mkdirSync(consumerDir, { recursive: true })

      const coreBuf = Buffer.from('mock-core-tgz-payload')
      const vueBuf = Buffer.from('mock-vue-tgz-payload')
      fs.writeFileSync(path.join(releaseDir, 'cobham-ui-core-0.1.0.tgz'), coreBuf)
      fs.writeFileSync(path.join(releaseDir, 'cobham-ui-vue-0.1.0.tgz'), vueBuf)
      fs.writeFileSync(
        path.join(releaseDir, 'SHA256SUMS'),
        `${sha256(coreBuf)}  cobham-ui-core-0.1.0.tgz\n${sha256(vueBuf)}  cobham-ui-vue-0.1.0.tgz\n`,
      )

      syncFromSource(sourceDir, consumerDir)
      const verified = verifyVendored(consumerDir)
      expect(verified.version).toBe('0.1.0')

      // Tamper with vendored core tarball -> verifyVendored must throw
      fs.writeFileSync(path.join(consumerDir, 'vendor', 'packages', 'cobham-ui-core-0.1.0.tgz'), Buffer.from('tampered'))
      expect(() => verifyVendored(consumerDir)).toThrow(/Integrity mismatch/i)
    } finally {
      fs.rmSync(tmpRoot, { recursive: true, force: true })
    }
  })

  it('fails when node_modules installed package version drifts from lockfile', () => {
    const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'cobham-quiz-uikit-nm-'))
    try {
      const sourceDir = path.join(tmpRoot, 'source-kit')
      const releaseDir = path.join(sourceDir, 'release')
      const consumerDir = path.join(tmpRoot, 'consumer-frontend')
      fs.mkdirSync(releaseDir, { recursive: true })
      fs.mkdirSync(path.join(consumerDir, 'node_modules', '@cobham', 'ui-core'), { recursive: true })

      const coreBuf = Buffer.from('core-v010')
      const vueBuf = Buffer.from('vue-v010')
      fs.writeFileSync(path.join(releaseDir, 'cobham-ui-core-0.1.0.tgz'), coreBuf)
      fs.writeFileSync(path.join(releaseDir, 'cobham-ui-vue-0.1.0.tgz'), vueBuf)
      fs.writeFileSync(
        path.join(releaseDir, 'SHA256SUMS'),
        `${sha256(coreBuf)}  cobham-ui-core-0.1.0.tgz\n${sha256(vueBuf)}  cobham-ui-vue-0.1.0.tgz\n`,
      )

      syncFromSource(sourceDir, consumerDir)
      fs.writeFileSync(
        path.join(consumerDir, 'node_modules', '@cobham', 'ui-core', 'package.json'),
        JSON.stringify({ name: '@cobham/ui-core', version: '0.0.9' }),
      )

      expect(() => verifyVendored(consumerDir)).toThrow(/version mismatch/i)
    } finally {
      fs.rmSync(tmpRoot, { recursive: true, force: true })
    }
  })
})
