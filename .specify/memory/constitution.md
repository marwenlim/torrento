<!--
Sync Impact Report (temporary; remove before committing the amended constitution)
- Version change: unratified template (unfilled placeholders) -> 1.0.0
- Modified principles (template placeholders filled in):
    principle 1 -> I. Clean Code
    principle 2 -> II. Clean Architecture
    principle 3 -> III. Simple UX
    principle 4 -> IV. Responsive Design
    principle 5 -> V. Minimal Dependencies
- Added principles: VI. Behaviour-Driven Tests (NON-NEGOTIABLE)
- Added sections: Technology Stack; Development Workflow & Quality Gates
- Removed sections: none
- Deferred TODOs: none
-->

# torrento Constitution

## Core Principles

### I. Clean Code
Code MUST be easy to read, small, and free of residue. Every change MUST
leave its touched code simpler than it found it.
- Functions MUST be single-purpose and small; names MUST describe what they do.
- No magic numbers or strings; extract named constants.
- No dead code, commented-out blocks, or shipped `TODO`/`FIXME` residue.
- Idiomatic per language: Go MUST pass `gofmt` and `go vet`; Svelte/TypeScript
  MUST pass `svelte-check` and `tsc`.
- Errors MUST be handled at boundaries and propagated clearly; no ignored
  returns or empty catch blocks.
- Prefer the fewest abstractions that solve the problem (YAGNI); accept a little
  duplication over a premature abstraction.
Rationale: readable, consistent code reduces defects and onboarding cost.

### II. Clean Architecture
Source dependencies MUST point inward, toward the domain and use-case layer;
outer layers MUST NOT import inward layers.
- Layers, outer to inner: Wails bindings & platform API -> Svelte presentation
  -> Go use-case/service layer (e.g. `GreetService`) -> domain.
- The use-case/domain layer MUST be free of UI and framework types and MUST be
  testable without a running Wails window or browser.
- The frontend reaches Go exclusively through Wails-generated bindings
  (`frontend/bindings`) and registered events; no other transport.
- UI types MUST NOT leak into the backend and backend types MUST NOT leak into
  the frontend except through the defined bindings.
Rationale: keeping logic inward keeps it portable, testable, and insulated from
platform and framework churn.

### III. Simple UX
Every screen MUST let the user do one obvious thing without searching.
- Each screen MUST surface a single, obvious primary action.
- Each state (empty, loading, error, success) MUST have an explicit
  presentation; no silent or ambiguous states.
- Feedback MUST be immediate; confirmations and destructive actions MUST be
  acknowledged.
- Keep cognitive load low: one task per screen, progressive disclosure for
  advanced options, and accessible controls (sufficient contrast, keyboard
  reachable, semantic).
Rationale: a simple UX reduces user error and support load.

### IV. Responsive Design
The UI MUST remain usable at any window size, because the Wails window is
resizable.
- Layouts MUST reflow to fit; they MUST NOT clip or overflow the viewport.
- Use flexible layout (flex/grid) and relative units; content wider than its
  container MUST scroll inside its own container, not the page.
- Layouts MUST be checked at the minimum and maximum expected window dimensions
  on each target platform.
Rationale: a resizable desktop webview must stay usable whether small or large.

### V. Minimal Dependencies
Add a dependency only when its absence would cost clearly more than its presence.
- Prefer the language standard library and the Wails/Svelte/Vite defaults.
- Every direct dependency MUST be actively maintained, version-pinned, and its
  purpose documented; a transitive dependency MUST NOT be promoted to direct use.
- Introducing a new major framework or runtime library MUST go through a
  constitution amendment.
Rationale: fewer dependencies mean a smaller attack surface, simpler builds, and
less churn.

### VI. Behaviour-Driven Tests (NON-NEGOTIABLE)
Every main use case MUST have exactly one BDD scenario suite written in
Given/When/Then, and no other test style is permitted.
- Each suite MUST cover the happy path and the key error paths in plain,
  user-facing language, not implementation details.
- No unit, integration, smoke, or other non-BDD tests are allowed; the BDD
  suites are the only tests in the project.
- Every new or changed main use case MUST add or update its BDD scenario in the
  same change.
Rationale: one human-readable test style captures intent and keeps the whole
change set anchored to a single, auditable form.

## Technology Stack
The platform is fixed so that decisions, bindings, and tests stay consistent.
- Backend: Go (>= 1.26) using Wails3 (v3) for the application shell and the
  Go-to-JavaScript bindings.
- Frontend: Svelte (v5) with TypeScript, built with Vite, rendered in the Wails
  webview.
- The frontend communicates with Go only through Wails-generated bindings and
  registered events.
- No other major framework, runtime, or transport may be introduced without an
  amendment to this constitution.
Rationale: a fixed stack prevents drift and keeps the binding contract stable.

## Development Workflow & Quality Gates
These gates enforce the principles mechanically and in human review.
- The BDD scenarios for an affected use case MUST pass before that use case is
  considered done.
- `gofmt`, `go vet`, `svelte-check`, and `tsc` MUST pass on every change.
- Minimal-dependency and inward-dependency-direction rules MUST be verified in
  review; complexity MUST be justified, not assumed.
- A change MUST NOT merge if it violates any principle in this constitution.
Rationale: gates turn the principles from guidance into enforceable rules.

## Governance
This constitution supersedes all conflicting local practices. Where a task
conflicts with a principle, the principle wins unless an amendment is made.
- Amendments require a written change description, a version bump, and a
  recorded amendment date.
- Versioning follows semantic versioning: MAJOR for removal of a principle or a
  contradictory redefinition; MINOR for a new or materially expanded principle;
  PATCH for clarifying wording, typo fixes, and other non-semantic refinements.
- Compliance is reviewed on every change that touches the affected principle.
- Wails3 and Svelte/TypeScript official documentation are the runtime
  development references alongside this constitution.
Rationale: explicit, versioned amendment keeps governance stable and traceable.

**Version**: 1.0.0 | **Ratified**: 2026-12-29 | **Last Amended**: 2026-12-29
