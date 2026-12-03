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

const files = walk(SRC).filter(
  (f) => !f.endsWith('.spec.ts') && (f.endsWith('.vue') || f.endsWith('.ts') || f.endsWith('.css')),
)
const issues = []

const LEGACY_GBA_CLASS_RE = /\bgba-(?:btn|panel|card|badge|tag|input|select|dialog|modal|alert|tab|grid|paper|ink|wood)\b/
const REDUCED_MOTION_WILDCARD_RE = /@media[^{]*prefers-reduced-motion[^{]*\{[^}]*\*/
const LEGACY_WRAPPER_IMPORT_RE =
  /from\s+['"]@\/shared\/components\/(?:Cyber[A-Za-z0-9]*|PixelIcon|pixelIcons)['"]|cyber-theme\.css/

for (const file of files) {
  const rel = relative(ROOT, file)
  const text = readFileSync(file, 'utf8')
  const uncommented = text.replace(/\/\*[\s\S]*?\*\//g, '')
  const lines = text.split('\n')

  if (/--cb-px-/.test(text)) {
    issues.push(`${rel}: legacy --cb-px-* token reference`)
  }
  if (/::-webkit-scrollbar/.test(text)) {
    issues.push(`${rel}: forbidden ::-webkit-scrollbar override (use .cb-scroll)`)
  }
  if (REDUCED_MOTION_WILDCARD_RE.test(uncommented)) {
    issues.push(`${rel}: forbidden wildcard * selector inside prefers-reduced-motion`)
  }
  if (LEGACY_WRAPPER_IMPORT_RE.test(text)) {
    issues.push(`${rel}: forbidden reference to removed legacy wrapper or cyber-theme.css`)
  }

  if (rel.endsWith('.vue')) {
    if (/v-html\s*=/.test(text)) {
      issues.push(`${rel}: forbidden v-html usage`)
    }
    if (LEGACY_GBA_CLASS_RE.test(text)) {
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

