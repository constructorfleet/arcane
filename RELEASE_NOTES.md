# 3.0.1-cf.141

- Save Swarm Stack and standalone Service bundles through the manager. Managed Storage and Resource backups use the configured store. Deployment agents apply the saved revision to Docker.
- Keep saved Swarm sources available when agents are offline. Report a clear error if Docker deployment needs an unavailable agent.
- Use native Compose environment handling for Projects. The editor saves environment settings to `.env`. An explicitly referenced `project.env` works as a regular workspace file.
- Choose an Events refresh interval, pause updates while reviewing an event, and resume when ready.
- Isolated QA verified Git and filesystem Stack saves, backup bundle contents, timed deployment, and saved source access after manager restart with the agents offline. Project bundles still use their deploy host’s workspace.

# 3.0.1-cf.140

- Create compressed, encrypted SQLite System backups from a control plane without a Docker socket. Select a registered Git backup repository and branch in System → Backups.
- Restore a Git System backup on the next manager restart. The prior database is preserved locally. Saved resource files and Docker volume contents use their respective backup workflows.
- Recover from a Git checkout with `arcane stage-system-restore <archive.sqlite.gz.age>` against the manager’s data volume and database configuration. The recovery key opens the archive. Start the manager with its original application encryption key to read encrypted configuration restored from the database.

# 3.0.1-cf.139

- Open saved Projects in a dedicated editor using the shared Compose workspace. Back returns to the originating view, and the Deploy tab shows a read-only Compose preview.
- Use the same Stack and Project template picker to open an editable draft. Align their lifecycle menus and use Pull & Redeploy for image refresh.
- Offer Service Rollback consistently when Docker has a previous configuration, and show Unpause and Kill consistently for paused Containers.
- Report the generated config and secret versions removed by Stack prune, including reasons for versions retained by Docker.
- Isolated QA verified saving a running Project without replacing its container, rolling back to a config retained by prune, and resuming a paused container.

# 3.0.1-cf.138

- Let discovered Stack review retain existing secrets and use network names in observed Compose. Improve validation feedback for missing bundle files and undefined networks.
- Use Stack and Project template workflows, remove standalone Container and Service creation shortcuts, and preserve the operational actions on those inventories.
- Add desktop navigation shortcuts and update the mobile dock. Remove redundant refresh buttons from inventories verified to receive external Docker changes. Restore Container row actions in linked-node views.
- Clarify Stack Deploy rule settings and support removing a rule from the Deploy tab. Improve link contrast on Stack Tasks.
- Use consistent subjects and reasons for error toasts, page errors, and repeated warning banners. Emphasize nodes by name in load warnings and retain their specific failure reasons and recovery actions.
- QA exercised observed Stack saving, template editing and deployment, inventory updates from external Docker changes, node-scoped Container actions, Stack rule removal, and error recovery. Project bundle relocation and control-plane System backup recovery remain tracked separately.

# 3.0.1-cf.137

- Use title case for shared English action labels. View Details opens Overview, More Views opens other views for the current resource, and Related Resources opens linked resource views.
- Verified navigation on Stacks, Services, Projects, Containers, Nodes, and Images against the isolated QA Swarm. Browser checks also covered empty menus, permissions, and common repository and backup actions.

# 3.0.1-cf.136

- Keep Stack Deploy on the correct saved Compose during navigation and when returning from Continuous Deployment configuration. Use the standard spacing between the rule and the document.
- Explain reusable values, local overrides, and recovery copies of external Swarm configs and secrets on the Reusable values tab.
- Keep lifecycle actions on individual Projects and Containers. Remove inventory selection and page-wide update actions.
- Offer Force update for running Services and image refresh for managed running Stacks and Services. Image refresh resolves the current deployed tag, applies only digest changes, and preserves pending source edits. Explicit digest pins and previously deployed digest references whose original tag cannot be verified are skipped.
- Keep Arcane's inherited Container and Project updater on the configured image tag. Change tags by editing the deployment source.
- Verified the affected workflows in desktop and mobile browser checks. Isolated Swarm registry tests covered single-Service and Stack digest refresh, pinned images, unchanged Service settings, saved source preservation, and repeated refresh of an unchanged digest.

# 3.0.1-cf.135

- Clear Stack import warnings as each secret becomes deployable. HiveMind can provision a cluster deployment key when a temporary repository key unlocks a secret and the cluster has no key. Choosing to keep the repository key uses it directly.
- Verified both options in isolated QA with two secrets encrypted by different keys. Saving preserved encrypted backing files and left running workloads alone. Explicit deployment could read both saved secrets.

# 3.0.1-cf.134

- Align Stack and Project inventory and detail views with shared status dots, runtime counts, source labels, and timestamps.
- Use shared Deploy layouts for saved and observed Compose. Set the deploy host of a stopped Project without starting it or moving host-local data. The original stopped source is archived for recovery.
- Manage saved Stack schedules under Configuration → Continuous Deployment and from the Stack Deploy tab. Add, edit, pause, resume, or remove schedules and see the latest run.
- On an isolated two-host QA deployment, verified manual Stack deploy, a successful scheduled redeploy, rule management, stopped-only Project host transfer, destination collisions, SOPS re-encryption, and explicit deployment on the new host.

# 3.0.1-cf.133

- Preserve repository ciphertext when the import key works but the deploy agent cannot re-encrypt the secret for later use. Keep the input flagged and explain what is needed before deployment.
- Offer a fresh-tab recovery link when a browser cannot load a page module.

- Use shared Select and Review tabs to import Stacks and Projects from Git. Keep the source name and Compose path together, with a separate editable destination name.
- Review secret files before saving. Each key can unlock part of a bundle, and the card turns green once all required files are resolved. Replacements and unlocked files are saved encrypted.
- Manage multiple Swarm age keys under Cluster → Secrets & Keys. Project imports use the selected deploy host’s SOPS configuration.
- Isolated QA verified partial and complete key resolution for both resource types, and confirmed that saving does not start or replace Docker workloads.

# 3.0.1-cf.132

- Import Projects on the chosen deploy host. A same-named Project on another host stays independent. Saving source leaves running containers alone.
- Use the shared resource header and table controls for Stack and Project imports. Repository and Branch sit together above searchable candidates.

# 3.0.1-cf.131

- Resolve a Compose Project include’s own environment and working directory during repository discovery and import. Keep include and backing file paths inside the repository source.
- Document native recovery order for shared Swarm overlays and external configs and secrets using the recovery copies in saved bundles.

# 3.0.1-cf.130

- Open Add Repository and Edit on a shared repository configuration page. Return to the originating list or details page after saving.
- Keep repository uses and authentication in the same form. Verify the direct links respect create and update permissions.
- Filter SwarmCD stack bundles out of Project repository imports. Projects can save repository imports on a control plane without a local Docker agent.
- Remove repository import from standalone Services. Existing service import links return to Services.

# 3.0.1-cf.129

- Show standalone Compose projects discovered on connected hosts in the Projects inventory before onboarding.
- Open observed Project details and onboard on the original Docker host. Saving source replaces the observed entry without deploying or restarting its containers.
- Verified desktop and mobile navigation, discovery and pagination, and save-only onboarding with a disposable two-service project.

# 3.0.1-cf.128

- Give Swarm node labels a dedicated Labels tab and link to it from the node row’s Edit labels action.
- Desktop and mobile browser checks covered editing and read-only access. Verified adding, editing, and removing a temporary label on the isolated QA Swarm node.

# 3.0.1-cf.127

- Share the file browser and editor across Managed Storage, Git repositories, backup browsing and restore pickers, image build context selection, and saved workload and template editors.
- Show Compose and Inspect in the shared read-only code viewer. Keep the schema-backed Form and YAML modes for Compose authoring, and open configs and secrets directly in the file editor.
- Preview individual text files in System, Volume, and Resource backups. Return from nested Managed Storage files to the inventory with the header Back button.
- Desktop and mobile QA covered populated backup, repository, storage, and editor workflows. Selective System and Volume restore verified that only the selected fixture files changed. Legacy archive preview has Go test coverage.

# 3.0.1-cf.126

- Link configs and secrets in saved Swarm stacks and standalone services to shared inputs. A shared edit writes each inheriting bundle. A local override writes one bundle and can resume inheritance.
- Track external Swarm config and secret names and keep recovery files in their owning bundles. External references continue to resolve the original named Docker objects on deploy.
- Persist bindings in the database, protect shared secrets at rest, and write SOPS ciphertext to bundles. Failed writes remain pending and must be resolved before deploying the affected bundle.
- Isolated QA verified propagation and overrides on filesystem and Git-backed storage, explicit deployment from saved inputs, and named external configs and secrets on both Swarm owner types.
- Require the managed Git checkout’s upstream to match an enabled Git Repositories entry with the Managed storage use. The repository and its branch appear in Managed Storage.
- Use Projects consistently in managed storage, repository imports, templates, backups, and container actions.
- Use the same New menu for stacks, services, and projects. Repository imports discover named candidates automatically and allow individual or batch imports.
- Filter repository candidates by workflow, Compose compatibility, and resolvable backing files. Stack imports accept the SwarmCD layout and named Compose directories that pass Docker’s v3 checks.

# 3.0.1-cf.125

- Move Cluster under Configuration. Separate fleet health in Overview from agent connectivity and Swarm membership in Hosts.
- Use the shared table for hosts. Open Node details only when the connected agent reports the matching Swarm node ID.
- Open host membership and Easy Join on dedicated pages. Easy Join uses the same page from Cluster and Agents and preserves the return path.
- Desktop and mobile Chromium tests covered the Cluster flows. In the isolated QA Swarm, a disposable host joined as a worker and its Hosts link opened Node details for the verified Docker node ID.

# 3.0.1-cf.124

- Move the settings from Storage & Limits to Managed Storage, Cluster host settings, System Limits, and Backups. Old Storage & Limits links open Managed Storage settings with their selected target.
- Label repository import limits according to the current workflow. Preserve per-target settings and environment locks.
- QA covered navigation, permissions, scoped saves, and enforcement of image upload and repository import caps.

# 3.0.1-cf.123

- Onboard running Swarm stacks without changing the running services. Copy readable configs into the saved bundle and resolve outstanding secrets in the stack editor.
- Review one-time repository imports in the repository browser. Match a running stack or managed bundle, show differences and missing inputs, and preserve unreadable SOPS ciphertext. A supplied age identity can recover an input for encryption under the managed store's configured recipients.
- Keep Projects, Templates, and Variables under Deploy and Git Repositories under Configuration. Project resource tabs use shared tables and link to the Compose workspace.
- Enable `ARCANE_MANUAL_STACK_RELEASE=true` on the manager and agents for the manual release profile. This keeps stack timers off and shows a reduced System and Settings menu. One-time repository import and Git-backed managed storage remain available.
- QA verified saved-source deploy and redeploy on an isolated Swarm through both local and remote manager paths, including SOPS recovery and task mounts. This release does not change production configuration.

# 3.0.1-cf.122

- Give Git repositories explicit Import source, Managed storage, and Backup destination uses. Scope repository actions to those uses and remove retired Git sync actions.
- Discover Compose files from a reviewed Git revision and import stacks, standalone services, or Compose workloads into managed storage without deploying them.
- Show saved standalone services as Not deployed in the Services table, with Deploy saved source available from the row menu.
- Inventory managed bundles by storage type and scope. Open saved files in the existing read-only editor.
- Share backup creation, scheduling, storage targets, and history search across System, Volumes, and Resources. Back up managed stacks and standalone services to Git with the saved Compose, backing files, and SOPS ciphertext.
- Browse backup files in the shared full-page browser with expandable folders. Resource backup history opens the selected Git revision.
- QA covered repository-backed storage and imports, System and Volume backup runs, managed workload backup contents, and browsing an exact Git revision. System snapshot QA used a local SQLite instance with a Docker-visible data mount. Control-plane snapshot execution remains unsupported.
- Refs #304 and #312.

# 3.0.1-cf.121

- Consolidate stack review in Compose, move Git import to Create stack, and keep timed deployment settings on managed stacks’ Overview.

- Reconstruct one Compose service for matching observed replicas, preserve their count, and link each replica to the saved workload.
- Use Inspect for raw container configuration and direct old Configuration links to Inspect.

- Offer onboarding through the owning stack, standalone service, or Compose workload. Enable editing after the source is saved.
- Keep observed onboarding previews read-only. Return to the original resource after saving and keep deployment separate.
- Route config and secret edits through saved sources. Continue to show observed config contents and allow live service scaling. Reserve Save as template for workload definitions.

# 3.0.1-cf.120

- Use a shared Compose form and YAML editor for managed Swarm stacks, services, and standalone Compose workloads. Onboard discovered sources and classify templates by workload type.
- Import a repository once into a saved bundle. Retire recurring deployment syncs and use the saved bundle for manual and scheduled deployments.
- Support filesystem and Git-backed stack storage, SOPS-backed secret files, config and secret rotation, and Swarm health gates. Keep native Compose recovery available for compatible bundles.
- QA covers save-only onboarding, old sync rejection, both storage backends, protected inputs, and timed deployments from saved source. Production acceptance remains open.

# 3.0.1-cf.119

- Show flapping Barnabee while HiveMind initializes and use a static image when reduced motion is requested.
- Give the 3D HiveMind wordmark the full available width of the expanded sidebar. Uploaded branding takes precedence over the bundled artwork.
- Validation included formatting, lint, the frontend build, and eight focused browser checks covering desktop and mobile in both themes with and without reduced motion.

# 3.0.1-cf.118

- Apply the Agents-style bordered icon holder throughout shared table identity cells and mobile row cards. Keep the icon stable, place secondary content beside it, and use a corner dot for observed runtime or health state. Usage alone does not show a health dot.
- Simplify the Containers list State column. Move the color-coded healthcheck icon beside the badge at the Updates icon size, align status text below the badge, and remove inline Start and Stop buttons from the column.
- Validation: formatting, lint, and the frontend build passed. Focused browser reruns passed across desktop and mobile in light and dark mode, including shared table enforcement, icon centering, long image names, and Containers state alignment. The development frontend was also checked against live data. Release CI and deployed acceptance follow the PR.

# 3.0.1-cf.117

- Apply the approved Nerd Fonts interface catalog through the existing shared SVG exports, including distinct resource icons across navigation, lists, related menus and details. Fixes #275 (UX-01 / UX-02).
- Require a registered schema for every application table and one shared identity renderer for resource and record rows, including detail tabs, dashboard, administration, diagnostics, backups and files. Fixes #279 (UX-02). Reject unregistered tables, native table bypasses and missing or incorrect identity icons in conformance checks.
- Match resource-name icons to the larger Containers list size through one shared style owner. Preserve authoritative state colors and application-specific logos.
- Replace the rejected loading glyph with the approved thin rotating ring and honor reduced-motion preferences.
- Remove the account Icon Catalog control and document the fixed interface icon contract.
- Validation: Full formatting/lint, the production frontend build, all 47 frontend unit tests, the release contract and its 7 tests, and 514 Playwright conformance checks passed locally (six desktop-only cases are intentionally skipped on mobile). Coverage includes 204 compiled application-route checks, 244 shared schema/icon variants, actual release-note rendering, menus, overlay interactions and source enforcement. Schema fixtures demonstrate shared behavior rather than rendering all 51 owning pages. Full environment-backed integration suites were not run; live rollout is observed after publication.

# 3.0.1-cf.116

- Keep full image repository names on one line without a fixed-width cap; allocate spare width to identity and scroll within the table when the complete columns need more space. Fixes #273 (UX-02 / RES-02).
- Use shared table, linked-cell and leading row-menu components for the dashboard Agents table while preserving live metrics, unavailable states and action permissions. Make shared cell links cover the entire cell. Fixes #274 (UX-02).
- Expose log autoplay in Account → Preferences → Logs, enabled by default and saved on the user account. The viewer Display shortcut updates the same preference for container, service and project logs. Fixes #276 (UX-02).
- Add a visual resource icon proposal to the wireframe for review. Application icon substitutions remain pending approval in #275.
- Validation: full formatting/lint, 47 frontend tests, the production build, targeted user-service persistence coverage and 192 Chromium conformance checks passed locally (four desktop-table cases are skipped on mobile). The full container/project integration suites require their dev environment and were not run. No live deployment has been performed for this branch.

# 3.0.1-cf.115

- Standardize resource-list name cells through shared desktop and mobile primitives, including consistent name color, hover/focus feedback, cell hit areas, and independent links for multi-destination cells.
- Align resource list columns, icons, status treatments, task container verification, image text wrapping, details/related menus, and detail-page resource links with the approved resource contracts.
- Autoplay container logs by default with a global user preference; keep task container verification automatic and visible-row bounded.
- Extend design and implementation contracts and Chromium checks for list behavior, task/container navigation, resource relationships, and desktop/mobile light/dark presentation.
- Validation: `just format all`, `just lint all`, the release contract and its 7 tests, backend/CLI/shared Go tests, 47 frontend tests, test TypeScript check, the production build, and all 152 Chromium conformance tests passed. No live QA deployment was performed; Harbor publication and SwarmCD rollout occur after the main merge.

# 3.0.1-cf.114

- Apply the approved resource page contracts: Overview landing pages, compact operational headers, complete default/optional columns, and consistent Details and Related resources menus across Docker, Swarm, projects and templates.
- Add scoped stack Networks, Volumes, Secrets and Configs views, service secret/config views, and metadata Overview/Services pages for secrets and configs. Resolve references by resource identity within the verified cluster; distinguish ownership and references without treating every reference as external.
- Add verified container stack/service ownership and scoped image/volume consumers. Preserve node-local volume attachment identity and distinguish unavailable observations from empty results. Count image consumers from running containers across observed copies.
- Color elected node roles and service replica health; keep task node placement as plain text. Hide completed shutdown history from the main task list, retain failure diagnostics and service history, and verify the running container before offering navigation.
- Saving stack Compose now saves only. Deploy saved source remains an explicit action. Stack reconstruction/import and repository publication remain separate follow-up features.
- Expand the isolated Chromium suite from shared-menu fixtures to actual compiled application routes with mocked API data. This does not start the Docker development stack or prove real-fleet runtime behavior.
- Validation: full formatting/lint, the backend race/coverage suite, affected owning-domain tests, 47 frontend unit tests, the production frontend build and all 152 Chromium checks passed locally. Browser coverage includes the actual compiled routes plus shared menu fixtures in desktop/mobile and light/dark, with scope, permission, contrast, geometry and task-container revalidation assertions. No Docker dev stack was started; live fleet acceptance and the pre-existing shell contrast issue #269 remain separate.
