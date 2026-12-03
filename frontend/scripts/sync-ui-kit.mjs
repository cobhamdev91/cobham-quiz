#!/usr/bin/env node
/**
 * Syncs compiled release tarballs from a local cobham-ui-kit checkout into
 * frontend/vendor/packages/ with SHA-256 verification and offline --verify support.
 *
 * Usage:
 *   node scripts/sync-ui-kit.mjs [--source-repo /path/to/cobham-ui-kit] [--verify]
 */
import crypto from 'node:crypto'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const DEFAULT_FRONTEND_ROOT = path.resolve(__dirname, '..')

const UI_KIT_VERSION = '0.1.0'
const CORE_TARBALL = `cobham-ui-core-${UI_KIT_VERSION}.tgz`
const VUE_TARBALL = `cobham-ui-vue-${UI_KIT_VERSION}.tgz`

function resolveDefaultSourceRepo(frontendRoot = DEFAULT_FRONTEND_ROOT) {
  if (process.env.COBHAM_UI_KIT_DIR) {
    return path.resolve(process.env.COBHAM_UI_KIT_DIR)
  }
  const candidates = [
    path.resolve(frontendRoot, '..', '..', 'cobham-ui-kit'),
    path.resolve(frontendRoot, '..', '..', '..', '..', 'cobham-ui-kit'),
    path.resolve(frontendRoot, '..', '..', '..', 'cobham-ui-kit'),
  ]
  for (const candidate of candidates) {
    if (fs.existsSync(path.join(candidate, 'release', CORE_TARBALL))) {
      return candidate
    }
  }
  return candidates[0]
}

function sha256Buffer(buf) {
  return crypto.createHash('sha256').update(buf).digest('hex')
}

/**
 * Verifies vendored tarballs against vendor/cobham-ui-kit.lock.json completely offline,
 * and ensures installed node_modules/@cobham/ui-* manifests match the locked version.
 *
 * @param frontendRoot Path to the frontend package root directory.
 * @returns Parsed lock manifest object from vendor/cobham-ui-kit.lock.json.
 */
export function verifyVendored(frontendRoot = DEFAULT_FRONTEND_ROOT) {
  const vendorDir = path.join(frontendRoot, 'vendor')
  const packagesDir = path.join(vendorDir, 'packages')
  const lockPath = path.join(vendorDir, 'cobham-ui-kit.lock.json')
  const coreTgzDest = path.join(packagesDir, CORE_TARBALL)
  const vueTgzDest = path.join(packagesDir, VUE_TARBALL)

  for (const required of [lockPath, coreTgzDest, vueTgzDest]) {
    if (!fs.existsSync(required)) {
      throw new Error(`Missing vendored UI kit artifact: ${path.relative(frontendRoot, required)}`)
    }
  }

  const lock = JSON.parse(fs.readFileSync(lockPath, 'utf8'))
  const checks = [
    { key: 'coreTarball', filePath: coreTgzDest },
    { key: 'vueTarball', filePath: vueTgzDest },
  ]

  for (const { key, filePath } of checks) {
    const entry = lock.artifacts?.[key]
    if (!entry || typeof entry.sha256 !== 'string') {
      throw new Error(`Invalid lock entry for ${key} in ${lockPath}`)
    }
    const buf = fs.readFileSync(filePath)
    const actualSha = sha256Buffer(buf)
    if (actualSha !== entry.sha256 || buf.byteLength !== entry.byteLength) {
      throw new Error(
        `Integrity mismatch for ${path.relative(frontendRoot, filePath)}: sha=${actualSha} len=${buf.byteLength}, locked sha=${entry.sha256} len=${entry.byteLength}`,
      )
    }
  }

  for (const pkgName of ['ui-core', 'ui-vue']) {
    const pkgJsonPath = path.join(frontendRoot, 'node_modules', '@cobham', pkgName, 'package.json')
    if (fs.existsSync(pkgJsonPath)) {
      const installed = JSON.parse(fs.readFileSync(pkgJsonPath, 'utf8'))
      if (installed.version !== lock.version) {
        throw new Error(
          `Installed @cobham/${pkgName} version mismatch: got ${installed.version}, locked ${lock.version}. Run bun install.`,
        )
      }
    }
  }

  return lock
}

/**
 * Syncs release tarballs from a local cobham-ui-kit repository after verifying SHA256SUMS.
 *
 * @param sourceRepo Path to the local cobham-ui-kit repository containing release/ artifacts.
 * @param frontendRoot Path to the frontend package root directory.
 * @returns Updated lock manifest object written to vendor/cobham-ui-kit.lock.json.
 */
export function syncFromSource(sourceRepo, frontendRoot = DEFAULT_FRONTEND_ROOT) {
  const releaseDir = path.join(sourceRepo, 'release')
  const coreSrc = path.join(releaseDir, CORE_TARBALL)
  const vueSrc = path.join(releaseDir, VUE_TARBALL)
  const sumsSrc = path.join(releaseDir, 'SHA256SUMS')

  for (const req of [coreSrc, vueSrc, sumsSrc]) {
    if (!fs.existsSync(req)) {
      throw new Error(`Missing source artifact in ${sourceRepo}: ${req}`)
    }
  }

  const sumsText = fs.readFileSync(sumsSrc, 'utf8')
  const coreBuf = fs.readFileSync(coreSrc)
  const vueBuf = fs.readFileSync(vueSrc)
  const coreSha = sha256Buffer(coreBuf)
  const vueSha = sha256Buffer(vueBuf)

  if (!sumsText.includes(`${coreSha}  ${CORE_TARBALL}`) || !sumsText.includes(`${vueSha}  ${VUE_TARBALL}`)) {
    throw new Error(`SHA256SUMS verification failed in ${sumsSrc}`)
  }

  let commit = ''
  try {
    commit = execFileSync('git', ['-C', sourceRepo, 'rev-parse', 'HEAD'], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim()
  } catch {
    commit = ''
  }

  const vendorDir = path.join(frontendRoot, 'vendor')
  const packagesDir = path.join(vendorDir, 'packages')
  const lockPath = path.join(vendorDir, 'cobham-ui-kit.lock.json')

  fs.mkdirSync(packagesDir, { recursive: true })
  fs.writeFileSync(path.join(packagesDir, CORE_TARBALL), coreBuf)
  fs.writeFileSync(path.join(packagesDir, VUE_TARBALL), vueBuf)

  const lock = {
    version: UI_KIT_VERSION,
    sourceCommit: commit,
    artifacts: {
      coreTarball: { file: `packages/${CORE_TARBALL}`, sha256: coreSha, byteLength: coreBuf.byteLength },
      vueTarball: { file: `packages/${VUE_TARBALL}`, sha256: vueSha, byteLength: vueBuf.byteLength },
    },
  }
  fs.writeFileSync(lockPath, `${JSON.stringify(lock, null, 2)}\n`, 'utf8')
  return lock
}

function parseArgs(argv) {
  let sourceRepo = resolveDefaultSourceRepo()
  let verifyOnly = false
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '--verify') {
      verifyOnly = true
    } else if (arg === '--source-repo' && argv[i + 1]) {
      sourceRepo = path.resolve(argv[i + 1])
      i += 1
    }
  }
  return { sourceRepo, verifyOnly }
}

if (process.argv[1] && path.resolve(process.argv[1]) === __filename) {
  const { sourceRepo, verifyOnly } = parseArgs(process.argv.slice(2))
  if (verifyOnly) {
    const lock = verifyVendored()
    console.log(`Verified @cobham/ui-core & @cobham/ui-vue v${lock.version} (${lock.artifacts.coreTarball.sha256.slice(0, 12)})`)
  } else {
    const lock = syncFromSource(sourceRepo)
    verifyVendored()
    console.log(`Synced cobham-ui-kit v${lock.version} tarballs (commit=${lock.sourceCommit.slice(0, 7)})`)
  }
}
