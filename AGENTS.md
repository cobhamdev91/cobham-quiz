<!-- workflowhub:doc-conventions:start -->
## WorkflowHub Doc Conventions

WorkflowHub project docs live in the repository under contexts/ and are synced into the app automatically.
- Layout: contexts/<category>/<YYYY-MM-DD>/<HHMMSS>-<slug>.md, using the local date and time when the doc is written. Markdown files directly under contexts/ belong to category "general".
- Categories: task = execution logs and milestones; plan = implementation plans; specs = designs and architecture decisions; issue, bug, architecture = only if the project already uses them. Do not create a new category folder unless the user asks for it.
- Put the title on the first line as "# <Title>". Never add YAML frontmatter.
- These locations override skill defaults: write specs to contexts/specs/<YYYY-MM-DD>/<HHMMSS>-<topic>-design.md and plans to contexts/plan/<YYYY-MM-DD>/<HHMMSS>-<feature>.md. Never write to docs/superpowers/.
- Docs synced from contexts/ are read-only inside WorkflowHub: change them by editing or deleting the file in the repository.

Categories currently present in contexts/: (none yet)
<!-- workflowhub:doc-conventions:end -->

<!-- workflowhub:skills:start -->
## WorkflowHub Managed Skills

- **design** (`design`, `.workflowhub/skills/design/SKILL.md`): Comprehensive design skill: brand identity, design tokens, UI styling, logo generation (55 styles, Gemini, Atlas Cloud, or MuAPI AI), corporate identity program (50 deliverables, CIP mockups), HTML presentations (Chart.js), banner design (22 styles, social/ads/web/print), icon design (15 styles, SVG, Gemini 3.1 Pro), social photos (HTML→screenshot, multi-platform). Actions: design logo, create CIP, generate mockups, build slides, design banner, generate icon, create social photos, social media images, brand identity, design system. Platforms: Facebook, Twitter, LinkedIn, YouTube, Instagram, Pinterest, TikTok, Threads, Google Ads.
- **ui-ux-pro-max** (`ui-ux-pro-max`, `.workflowhub/skills/ui-ux-pro-max/SKILL.md`): UI/UX design intelligence for web, mobile, and desktop. This skill should be used when designing, building, reviewing, or fixing interfaces, including pages, components, design systems, accessibility, interaction, responsive layout, typography, color, charts, and stack-specific UI implementation. Searchable local data: 79 searchable styles (50 active), 192 product palettes and reasoning profiles, 74 font pairings, 119 UX guidelines, 105 icons, 17 GSAP presets, 25 chart types, and 22 stacks.
<!-- workflowhub:skills:end -->

<!-- workflowhub:rules:start -->
## WorkflowHub Managed Rules

### Engineering Standards (`engineering-standards`)
> Tech-agnostic engineering standards covering SSOT, SOLID, modular feature boundaries, config/constants separation, i18n, contract docs, error resilience, security hygiene, and verification discipline across any repository.

# Universal Engineering Standards

Apply these non-negotiable engineering principles regardless of programming language, framework, or runtime. Before writing or modifying code, map these standards onto the target repository's native idioms and tooling.

---

## 0. Stack Discovery Protocol

Before making architectural or syntax choices in any repository:
1. Inspect existing build manifests, lockfiles, and linters (`package.json`, `go.mod`, `pyproject.toml`, `Cargo.toml`, `pom.xml`, `Makefile`, CI workflows).
2. Match the project's established folder layout, formatter, type-checker, and test runner.
3. Never invent new conventions or pull in external dependencies if the repository already provides equivalent utilities or patterns.

---

## 1. Single Source of Truth (SSOT)

- Define every constant, enum, route, RPC/API path, permission code, schema, and error code in **one authoritative module** and import/reuse it everywhere else.
- Never scatter duplicate magic strings, magic numbers, or parallel type definitions across modules.
- **Boundary Contracts:**
  - Prefer generated or schema-driven contracts (OpenAPI, Protobuf, JSON Schema, SQL migrations, codegen bindings) as the single definition between client, server, CLI, and tools.
  - Register tool/endpoint schemas once; transport adapters proxy rather than duplicate definitions.

## 2. SOLID Principles

- **Single Responsibility (SRP):** Keep each module focused on one concern—separate transport/controller handling, domain orchestration, and persistence/storage.
- **Open/Closed & Dependency Inversion (OCP / DIP):** Depend on small abstractions/ports/interfaces rather than concrete peer implementations or storage drivers so behavior can be extended and unit-tested cleanly.
- **Interface Segregation & Liskov Substitution (ISP / LSP):** Keep interfaces narrow and capability-oriented for each consumer; avoid bloated "god interfaces" and ensure implementations honor contract invariants.

## 3. Readability, Maintainability & Clean Diffs

- Prefer small, single-purpose functions with shallow nesting and early returns.
- Extract shared helpers or data-driven tables when two blocks share structure; avoid copy-pasted special cases.
- Organize files by **domain responsibility / cohesive subdomain** rather than arbitrary line-count limits.
- Strictly adhere to the repository's formatting rules (`.editorconfig`, indentation, trailing EOF newline).
- Leave zero dead code, unused imports, or "what" comments—document **why** when non-obvious invariants or trade-offs exist.

## 4. Feature / Domain-Based Modularity & Decoupling

- Structure business code into cohesive **feature / domain slices** (models, domain services, repositories, handlers/views grouped by capability) rather than sprawling cross-coupled technical folders.
- **Decoupling Rule:** Feature modules must **never** directly import internal implementation details, repositories, or private state of sibling features.
- Cross-feature communication must flow through explicit **contracts / interfaces**, shared core abstractions, or domain events.
- Keep shared/platform primitives free of domain business logic and free of upward imports into feature modules.

## 5. Configuration, Constants & UI State Separation

- Isolate static constants, lookup tables, route definitions, and validation schemas in dedicated constant/config modules.
- In frontend/UI stacks: separate pure **presentational components** (props/events only), **visual side effects** (resize/scroll/focus observers), **DOM/template refs**, and **business orchestration** (composables/hooks/stores).
- Never bypass transport/service adapters inside pure UI leaf components.

## 6. Localization & Zero Hardcoded User-Facing Copy (i18n)

- Never hardcode user-visible strings (labels, buttons, headings, placeholders, tooltips, empty states, human-readable error sentences) in UI templates, business services, or CLI output when the app supports localization or external consumers.
- Core/backend/domain layers should return **structured error codes + metadata**, allowing presentation layers (UI/CLI) to translate messages cleanly in the active locale.

## 7. Contract Documentation

- Document all exported/public types, interfaces, functions, services, and boundary contracts using the language's idiomatic documentation standard:
  - **TypeScript / JavaScript:** JSDoc (`/** ... @param ... @returns ... */`)
  - **Go:** GoDoc (`// SymbolName ...`)
  - **Python:** Google/NumPy docstrings with full type annotations
  - **Rust / Java / C#:** Rustdoc (`///`), Javadoc, XML doc comments

## 8. Error Handling & Resilience

- Fail explicitly on invalid inputs, permission violations, and broken invariants; never swallow errors silently.
- Preserve error context/wrapping across layers and map internal errors to stable public boundary codes.
- Design optional integrations and external providers for graceful degradation without corrupting core state.

## 9. Security & Secret Hygiene

- Never hardcode or commit API keys, tokens, passwords, or private user data; resolve secrets exclusively from approved secret stores or environment configuration.
- Validate, normalize, and confine untrusted file paths, URLs, queries, and payloads at every boundary (prevent path traversal, injection, and privilege escalation).
- Enforce authorization checks at authoritative core/server boundaries, never solely in client UI state.

## 10. Testability & Verification Discipline

- Design business logic and adapters to be testable in isolation (dependency injection, deterministic clocks/seeds, clean unit boundaries).
- Cover happy paths, edge cases, permission failures, and regressions with automated tests alongside every feature or fix.
- **Verification Before Completion:** Never claim tests, lints, type-checks, or builds pass without running the actual commands after the final edit and reporting their exact observed scope and results.
<!-- workflowhub:rules:end -->
