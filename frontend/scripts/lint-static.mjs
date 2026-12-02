import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'

const ROOT = process.cwd()
const SRC = join(ROOT, 'src')
const STRICT = process.argv.includes('--strict')

function walk(dir) {
  const out = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    const st = statSync(full)
    if (st.isDirectory()) {
      out.push(...walk(full))
    } else {
      out.push(full)
    }
  }
  return out
}

const files = walk(SRC).filter((f) => !f.endsWith('.spec.ts') && (f.endsWith('.vue') || f.endsWith('.ts')))
const issues = []

for (const file of files) {
  const rel = relative(ROOT, file)
  const text = readFileSync(file, 'utf8')
  const lines = text.split('\n')

  if (rel.endsWith('.vue')) {
    if (/v-html\s*=/.test(text)) {
      issues.push(`${rel}: forbidden v-html usage`)
    }
    if (/gba-/.test(text)) {
      issues.push(`${rel}: legacy gba-* class reference`)
    }
    if (/window\.confirm\s*\(/.test(text)) {
      issues.push(`${rel}: forbidden native window.confirm()`)
    }
    const templateMatch = text.match(/<template[\s\S]*<\/template>/)
    if (templateMatch) {
      const hexMatches = templateMatch[0].match(/#[0-9a-fA-F]{3,8}\b/g)
      if (hexMatches) {
        issues.push(`${rel}: raw hex literals in template (${hexMatches.length})`)
      }
    }
  }

  // Enforce no cross-module sibling imports outside router/
  const moduleMatch = rel.match(/^src\/modules\/([^/]+)\//)
  if (moduleMatch) {
    const ownMod = moduleMatch[1]
    for (let i = 0; i < lines.length; i++) {
      const imp = lines[i].match(/from ['"]@\/modules\/([^/'"]+)/)
      if (imp && imp[1] !== ownMod) {
        issues.push(`${rel}:${i + 1}: forbidden sibling import from @/modules/${imp[1]}`)
      }
    }
  }
}

if (issues.length > 0) {
  const header = STRICT ? 'STATIC AUDIT ERRORS:' : 'STATIC AUDIT WARNINGS (non-blocking until --strict):'
  console.log(header)
  for (const item of issues) {
    console.log(` - ${item}`)
  }
  if (STRICT) {
    process.exit(1)
  }
} else {
  console.log('Static frontend audit clean (0 issues).')
}

