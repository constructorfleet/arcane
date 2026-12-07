# HiveMind agent guide

HiveMind is a Docker management platform.

- **Backend:** Go
- **Frontend:** SvelteKit
- **Also:** headless agent modes and a Cobra CLI

## Ground rules (every change)

- Follow [AI_POLICY.md](./AI_POLICY.md), including the maintainer exemption.
- Outside contributors: disclose AI use and meet the policy's dev and human verification rules.
- **Git:** follow [RELEASING.md](RELEASING.md). Work on a named branch, keep commits coherent, open a Gitea PR, and squash-merge only after required checks pass.
  - Never push directly or force-push to `main`, bypass protections, or mix unrelated changes.
  - Every PR advances `RELEASE` and updates `RELEASE_NOTES.md`; the workflow creates the release and image links.
  - GitHub is a mirror; Gitea owns review, merges, and releases.
- **Dev stack:** maintainers do not start, restart, or rebuild it unless the user asks.
- **Search first:** check the owning domain and existing helpers before adding functions, services, API clients, components, or utils.
  - Update existing logic and its callers directly.
- **No clutter:** no stubs, compatibility shims, pass-through wrappers, or duplicates. Call existing helpers directly.
- **Tests:**
  - Write and run acceptance checks before implementation. Follow [test-first acceptance](#test-first-acceptance) for features, fixes, and refactors.
  - Never add handler tests. Test business behavior at the service layer or its owning logic package.
  - Keep existing handler tests.
- **Checks:** after every change, including docs, run `just format all`, then `just lint all`.
  - Fix every issue. Keep the formatter's output.
- **Reporting:** state what you verified and any blockers.
  - Never claim manual verification that did not happen.

## Integrate inherited Arcane workflows

For every change, inspect inherited Arcane pages, entry points, components, drawers, popups, and workflows touched by the work. Retire superseded surfaces in the same change and record any remaining overlap in the current cleanup checklist.

1. Before editing, inventory every affected entry point, component, action, route, permission, setting, and storage or API flow. Trace both the new and inherited paths, including navigation, detail pages, dialogs, and deep links.
2. Use shared HiveMind components and entry points for the same user intent. Build workflows on pages with links that preserve context and return navigation. Do not reuse inherited Arcane popups or plug inherited Arcane feature workflows into HiveMind features. Replace overlapping inherited workflows and retire their superseded entry points. Keep type-specific fields and runtime behavior inside the shared HiveMind workflow. Use the shared FileBrowser component from Managed Storage for every file-browsing workflow.
3. Write acceptance checks for new and inherited entry points before changing them. Verify supported resource types, permissions, empty and populated states, and the result of each action. Record any unresolved overlap in the current checklist and keep the integration open until it is resolved.

## QA findings and follow-up

1. Capture each QA finding and related discussion in the current work's cleanup checklist, such as [RESOURCE_QA.md](RESOURCE_QA.md). Update a matching entry when one exists. Start with a checkbox and one line describing what happened and what was expected. Add reproduction steps and related screens as the item is triaged. Refer to the checklist in the same discussion.
2. Keep the current task moving. Mark findings outside its scope as deferred in the checklist. Confirm the intended behavior, scope, and timing before implementing a fix. An explicit request to make a defined fix counts as confirmation. When the user reprioritizes active work, record its checkpoint and remaining steps so it can resume.
3. Reuse a relevant Gitea issue if one already exists. Create a new one only when the user requests it or agrees that a finding needs tracking beyond the current work. Link it from the checklist and update the same record.
4. Record the fix, verification, and any applicable PR or release evidence. Check off the entry or close the linked issue only after verifying the expected behavior. Keep pending items visible and follow up in the discussion where they were raised.

## Keep changes focused

- **Ownership:** new features go in the domain that owns them.
- **One job per file:** no god files in services, components, or CLI commands.
- **File layout:** use the standard domain file set.
  - Substantial child features go in `children/<feature>/`.
  - Split by responsibility, not line count.
- **Avoid:** trivial packages, needless abstractions, unrelated restructuring.
- **Comments:** keep them short. If the structure needs a paragraph, simplify the code.
- **Ternaries:** no nested or chained ones. Use `if`/`else` or `switch`.

### Go imports and shared code

- **Imports:** default names. Alias only to fix a real conflict.
- **Shared contracts:** top-level `types/`. Persistence models stay in their domain.
- **Helpers:** a purpose-named package directly under `backend/pkg/`.

### Go style

- **Literals:** one keyed literal per value. Never assign fields after construction.
- **Defaults:** `cmp.Or`, not `if x == "" { x = … }`.
- **Pointers:** `kit.FromPtr` or `new(v)`. No `p != nil && *p` chains.
- **Injected deps:** no nil checks. Tests pass fakes.
- **No wrappers:** no forwarding wrappers or one-line helpers.
- **Params:** no bool flags or long param lists on exported funcs. Use an options struct.
- **Constructors:** 5+ deps means an `fx.In` params struct.
- **Slices and maps:** no nil-to-empty guards. json v2 encodes them as `[]` and `{}`.

## Backend

Organized by domain. Each domain owns its behavior and routes.

```text
backend/
├── cmd/                 process entrypoint
├── api/                 API assembly and exceptional HTTP/stream/WebSocket routes
├── internal/
│   ├── <domain>/        module, routes, business logic, and persistence models
│   ├── bootstrap/       application lifecycle, router, jobs, and startup wiring
│   ├── di/              Fx dependency graph and providers
│   ├── config/          environment configuration
│   ├── database/        database setup and shared persistence primitives
│   └── middleware/      authentication, authorization, and environment proxying
├── pkg/                 reusable engines, infrastructure, and helpers
├── resources/           migrations, email templates, and runtime assets
└── frontend/            embedded frontend build
```

### Domain files

Under `backend/internal/<domain>/`:

- `module.go`: composition and route registration
- `service.go`: business operations and orchestration
- `model.go`: persistence models
- `handler.go`: HTTP input and output
- `helpers.go`: package-local helpers with a clear purpose

- Create a file only when it has a real responsibility.
- No placeholders.

### Child features

- **Location:** `<domain>/children/<feature>/`, same file set.
- **`children/` itself:** no Go files.
- **Imports:** only the immediate parent imports a child.
  - Siblings, ancestors, other domains, DI, bootstrap, and API use the parent's API.
  - This rule applies recursively.
- **Children never import their parent.**
- **Parent role:** coordinates children and keeps child instances private.
- **Exposure:** never expose child types in parent signatures or inject them outside.
- **Examples:**
  - Image patching: `image/children/patch`
  - System recovery backups: `system/children/backup`, with snapshots and system-managed volumes beneath it
- **Shared models:** persistence models go in the parent's `model.go`. Shared contracts go in top-level `types/`.

### Filenames and test pairing

- **Names:** single words, no underscores.
- **Build tags:** may append the tag. Examples: `service_playwright.go`, `service_buildables.go`, `helpers_unix.go`.
- **`!unix` implementation:** `helpers_nonunix.go`.
- **Tests:** beside the production file, using the exact basename plus `_test.go`.

```text
service.go              → service_test.go
service_playwright.go   → service_playwright_test.go
```

- Never create a production file just to justify a test name.
- **Scope:** business domains and their children.
- **Excluded:** `bootstrap`, `common`, `config`, `database`, `di`, `scheduler`, `backend/pkg`, CLI packages, shared types.
- **Middleware:** descriptive single-word names like `cors.go`, `csrf.go`, `environment.go`, with the same test pairing.

### Wiring and API assembly

- **DI:** wire dependencies in `internal/di`.
- **Bootstrap:** startup order, lifecycle hooks, migration wiring, and router assembly live in `internal/bootstrap`.
- **`api/`:** API assembly, diagnostics, streams, WebSockets, webhook dispatch.
- **REST:** ordinary endpoints go in their domains.
- **Don't:** grow `api/handlers` into a central layer, or recreate a global `internal/services` or models package.

### HTTP and business logic

- **Router:** Echo v5.
- **Typed REST/OpenAPI:** Huma v2.
- **Permissions:** register permissioned endpoints with `middleware.RegisterWithPermission`.
- **Direct Echo routes, only for:**
  - WebSockets, including diagnostics streams
  - The agent tunnel connection
  - The environment proxy
  - Embedded frontend delivery
- **Everything else goes through Huma,** including webhooks, pprof, and Playwright support.
- **Handlers:** translate HTTP data and call services. No business logic.
- **Services:** get dependencies through constructors or Fx.
- **Use:**
  - `slog` for structured logging
  - Standard `errors` and `fmt.Errorf("…: %w")` for wrapping
  - `internal/common.Classify` for semantic errors
  - `types/base.FieldError` for validation fields

### Existing helpers

Search these before adding backend logic:

- `kit.getarcane.app/docker` (Kit): Docker names, labels, clients, logs, streams
- `backend/pkg/projects`: Compose parsing, discovery, image refs
- `backend/pkg/pagination`: in-memory and database pagination
- `backend/pkg/agent`, `backend/pkg/ws`: agent tunnel and WebSocket transport
- `backend/pkg/httpx`, `backend/pkg/handlerutil`: outbound HTTP and handler helpers
- `backend/pkg/registry`: registry auth, hosts, and rate limiting
- `backend/pkg/volumes`: volume helper containers and renames
- `backend/pkg/*`: one package per purpose; check for an existing one before adding

### Persistence

- **Models:** use `database.BaseModel` and DB helpers.
- **Relations:** reuse GORM relationships and `Preload`.
- **Separation:** keep persistence models apart from `types/` API contracts.

### Migrations

- **Location:** Goose Go migrations in `backend/internal/database/migrations`.
- **Baseline:** version 94 is Arcane v2.17.1, loaded from `baseline/{sqlite,postgres}.sql`.
  - Older databases upgrade to v2.17.1 first.
- **Naming:** `NNNNN_name.go`. Goose reads the version from the filename.
- **Registration:** in `init()` with `goose.AddMigrationContext(run(…), run(…))`.
- **SQL:**
  - Raw SQL only. Never import GORM, domain packages, or `types/`. Lint enforces this.
  - Keep SQL in top-level constants.
  - `run(sqlite, postgres)` picks the dialect. Pass the same constant twice when they match.
- **Transactions:** use `goose.AddMigrationNoTxContext` only for work that can't run in a transaction, like SQLite rebuilds with `PRAGMA foreign_keys=OFF`.
- **Down:** provide a real `down`, unless the change is an irreversible data cleanup.
- **Tests:** add an up/down test in `backend/internal/database/database_test.go`.

## CLI and shared types

```text
cli/
├── main.go              CLI entrypoint
├── pkg/                 Cobra root and domain command packages
└── internal/
    ├── client/          shared API client
    ├── config/          CLI configuration
    ├── cmdutil/         command support
    ├── output/          output rendering
    └── ...              prompts, runtime state, and other internal support

types/                   shared domain and API contracts, grouped by domain
```

- **Commands:** update existing ones. Reuse the CLI client, config, and output code.
- **Scope:** commands handle input, API calls, and output only.
- **Business logic:** lives in its owning backend domain.
- **`types/`:** stays independent of backend persistence and wiring.

## Frontend

- **Stack:** SvelteKit v3, Svelte 5.
- **Config:** `frontend/vite.config.ts`.

```text
frontend/src/
├── routes/              SvelteKit pages and layouts
└── lib/
    ├── components/      shared UI components
    ├── config/          navigation and access-surface configuration
    ├── hooks/           reusable reactive behavior
    ├── layouts/         shared layout components
    ├── query/           shared query keys
    ├── paraglide/       generated message code
    ├── services/        API clients extending BaseAPIService
    ├── stores/          rune-based application state
    ├── types/           frontend-only TypeScript types
    └── utils/           frontend utilities
```

### Components and state

- **Runes:** use `$props`, `$state`, `$derived`, `$effect`.
- **Banned:** `export let`, `$:`, `on:event`, `$$props`, `$$restProps`, legacy slots.
- **Services:** extend `BaseAPIService`. Reuse existing services and query/mutation patterns.
- **Types:** precise TypeScript. No `any`.
- **Components:** reuse shared ones before making page-local variants.

### Error handling

Don't stop at `console.error`. Pick the matching path:

- **One-shot actions:** `handleApiResultWithCallbacks`.
- **No `Result` fit** (e.g. TanStack `onError`): `toast.error(headline, { description: extractApiErrorMessage(err) })`.
- **Streams and polling:** show an inline unavailable state where the data renders.
- **Page loads:** rethrow through `throwPageLoadError`.
- **Messages:** `APIError.message` already holds the server message. Show it, not a canned string.

### Translations

- **Strings:** every rendered string goes through Paraglide.
- **Reuse:** check `frontend/messages/en.json` for a matching key first.
- **New keys:** add only to `en.json`. Crowdin handles other locales.
- **Naming:** snake_case from the English text, no domain prefix.
  - `"apply": "Apply"`
  - `"view_details": "View Details"`
  - Full sentences get a short descriptive key, like `"engine_info_description": "Detailed information about your container installation"`.
- **Placement:** append new keys at the end. Existing keys keep their names until touched.

## Environments and authorization

### Environment-scoped behavior

- **Local Docker:** legacy manager mode uses environment ID `"0"`. Control-plane mode retires that entry; every node, including the manager host, uses an independent agent UUID.
- **Paths:** `/agents/{id}/...`.
- **Before requests:** await `environmentStore.ready` or `getCurrentEnvironmentId()`.
- **Switching:** redirect environment-specific detail pages when the environment changes.

### Permissions

- **Authority:** backend permission middleware. Frontend gates are UX only.
- **Layers:** keep these separate:
  - Permission catalog
  - Access-surface registry
  - Frontend navigation gates
- **Global admin:** use `PermissionSet.IsGlobalAdmin()` or the user DTO's `isGlobalAdmin`.
  - Never infer it from a role ID.

## Runtime modes and jobs

- **Control plane:** `ARCANE_CONTROL_PLANE=true` serves the UI and manages agents without a Docker socket. Readiness checks only the database.
- **Node agent:** `ARCANE_AGENT=true` with `ARCANE_MANAGER_API_URL` dials the manager. Deploy globally, including the manager host; keep Docker access and identity storage on each node.
- **Legacy manager:** with both flags false, serves the UI and local Docker environment. Readiness checks the database and Docker.
- Control-plane and agent modes are mutually exclusive. `ARCANE_EDGE_AGENT` is obsolete and is not a supported config variable.

### Background jobs

- **Contract:** implement the scheduler job contract.
- **Wiring:** `internal/di`, then register in `internal/bootstrap/jobs_bootstrap.go`.
- **Multi-step, fan-out, or resumable jobs:** use `backend/internal/scheduler/flow` (Francis workflows in coordinator runs).
  - Follow the migration recipe in the package doc.
  - Steps are idempotent service methods.
  - The last step returns `scheduler.Outcome`.
  - The job registers a `flow.Job`.
  - `flowtest.AssertDefinitions` guards version bumps.
- **Single-operation jobs:** keep them ordinary.

## Validation

### Test-first acceptance

1. Translate the agreed behavior into executable acceptance checks before editing implementation. Extend an existing check when it covers the same workflow. Use the actual user entry point, including populated Playwright routes for UI changes.
2. Run the checks against the current build. For a new feature or fix, confirm that the check fails for the expected reason. If the behavior already passes, reconcile the finding before changing code. For a behavior-preserving refactor, establish a passing baseline.
3. Implement the agreed change, then rerun the same checks and the affected existing coverage. Report the baseline and final results and any pending QA.

### Tests

- Adding tests and running tests are separate. Verify every change anyway.
- Run the narrowest relevant existing coverage first.
- Then pick a repo target:

```bash
just test backend
just test cli
```

- `just test e2e`: browser coverage, when the environment is ready.
- `just test all`: includes E2E and needs its prerequisites.
- Never start a dev stack just to satisfy a test target.
- Docs-only changes need no new tests.

### New page browser coverage

- Add Playwright coverage through the actual route for every new page. Populate every section, tab, list, and editor with fixtures or isolated test data covering each supported content type and materially different state. Cover empty and populated views, and include read-only, loading, or error states where the page exposes them. For backups and managed storage, include the supported backup and storage types, repository roles, imported resources, browsable bundles and files, and editor contents.
- Check that displayed data belongs to the selected resource and scope. Exercise every link and action across the applicable page states, including row menus, cards, dialogs, and editor controls. Follow links and assert that the destination shows the intended resource and serves the active workflow. Confirm action labels and availability match the workflow, then verify the actual result. For example, open Configure schedule, save a change, and verify the schedule after reloading.
- Run the page's browser coverage before presenting it for QA. Record fixture results and live preview results separately, and identify any checks still pending.

### Required checks

After every change, including docs, run in order:

```bash
just format all
just lint all
```

- Fix every reported issue.
- Keep the formatter's output.

### Reporting

- Say what ran, what passed, and what you could not verify.
- Outside contributors must also meet the dev and human testing rules in `AI_POLICY.md` before submitting.
