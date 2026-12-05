# Resource authoring QA

The tracker records user-reported behavior, the screens that share each contract,
and what a regression test must prove. Live QA observations and browser fixtures
are different evidence. A fixture pass does not verify a live deployment.

This pass belongs to [UX-02](FEATURES.md) for shared resource actions and links,
along with the managed Compose source work. The current findings are tracked
here while the branch is under local verification.

## Current findings

| Finding                                                                        | Related surfaces to check                                                                                                                                   | Regression contract                                                                                                                                                                                                       |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A container onboarding draft claimed all changes were saved                    | Container list and detail entry points, Compose workload creation, saved workload editor, stack discovery, service discovery, owned stack config onboarding | Generated source reports Unsaved changes and offers Save. A successful save reopens persisted source. A failed save keeps the draft. Saving performs no runtime action.                                                   |
| Save opened a menu with unrelated actions                                      | New and existing stack, service, and Compose workload editors, including file tabs                                                                          | Save is a plain button with enabled, disabled, and busy states. Save as template is independent.                                                                                                                          |
| Task View Details was disabled and the task cell stopped opening its container | Global Tasks page, service Tasks tab, stack Tasks tab, node Tasks tab                                                                                       | The cell and menu both open the task's running container Overview on the verified node. Retry works after a failed lookup. Stopped and mismatched containers do not open.                                                 |
| Creating or using a template lost the resource type                            | Source editors, template create screen, template gallery table and cards, template detail                                                                   | Templates carry the type, show it in each view, and open the matching unsaved editor. A service template captures the selected service only. Template creation and use are separate from saving or deploying an instance. |
| New and onboarding editors exposed Up, Redeploy, and generic Actions           | All draft editors, plus the saved Compose tab reached after container onboarding                                                                            | A draft offers Save and a way back. A saved editor offers a single explicit deployment action. Dirty source can be saved and deployed in order. A failed save prevents deployment.                                        |
| Deploy saved source was inconsistent between resource actions                  | Stack, service, and Compose workload detail actions, list menus, and saved editors                                                                          | A deploy action uses the persisted source. Deploying from a stack-owned service states that it applies to the owning stack. Owners without saved source offer onboarding.                                                 |
| Service list and detail lacked Scale                                           | Service list, stack Services tab, service detail, desktop menus, mobile cards                                                                               | Replicated services and replicated jobs can change the live replica count. Global modes omit Scale. Scaling makes a runtime request and leaves saved Compose unchanged.                                                   |
| Template type appeared in the table but was missing in the mobile card layout  | Template gallery cards, desktop grid and table, template detail                                                                                             | All gallery layouts and details identify the template type.                                                                                                                                                               |

A companion check caught a service list action-menu crash when a service had no owning stack. The discovered/global service test opens that menu and verifies the available actions.

## Detail-to-editor headers

Editors now use the detail title row, including the resource icon and heading
size and a bordered Back button. Editing a service or protected file keeps
the resource identity visible even though the Compose source belongs to a
stack. The desktop and mobile browser tests compare the detail and editor
heading styles and verify the Back destination. The save status sits above
the editor divider, in a row shared with the detail tabs. The tests check
divider alignment and verify that the shared-variable hint sits in the
workspace below the divider. On narrow screens, editor actions use icons with
accessible names. The default mobile notification position stays clear of
those actions so a failed save can be retried.

## Resource list top spacing

Resource list actions sat too close to the top of the page. Resource lists
now share the responsive top inset used by System API Keys, Authentication,
and Backups. The browser check compares Swarm list headers to the API Keys
header on desktop and mobile.

## Container onboarding follow-up

A container with a saved Compose source still showed Onboard in the list.
Clicking it reopened the saved project. The list and details now use the exact
container ID recorded in the saved source to identify the owning workload.
Save completes onboarding. Once saved, the container shows Edit and links to
its Compose source. The container and stack onboarding editors share the
toolbar and action order. Swarm source titles show the resource name without
a node prefix. Standalone Compose shows the deploy target below the title,
with long names truncated. Docker labels and runtime state are untouched.

In the isolated preview, the container that reproduced the issue now shows
Edit and opens its existing source. A fresh container stayed running with the
same ID while its source was saved. The list then showed Edit and reopened
that exact saved project.

## Earlier QA to carry forward

| Finding                                                                                              | Related surfaces and existing coverage                                                                                                                                                                                                   |
| ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Adding fields collapsed a form, changing types crashed, and YAML-to-form stayed on Loading           | The shared Compose editor in stack and service editing and Compose workflows. `swarm-pages.spec.ts` tests field activation, arrays, type changes, invalid YAML recovery, stalled schema loading, and cancellation of the recovery draft. |
| Service list Edit opened the old editor or landed on Overview                                        | Service list, stack Services tab, deep links from service detail and standalone onboarding. `swarm-pages.spec.ts` tests the first navigation for discovered and managed services.                                                        |
| Resource editing jumped to Stacks and Back lost the prior screen                                     | Service, container, stack-owned network, volume, config, and secret entry points. Verify contextual Back when starting from a list and from a detail page.                                                                               |
| Config and secret editing opened different dialogs or showed a Compose reference instead of the file | Config and Secret lists and details, owning stack workspaces, shared/external resources and protected files. `swarm-pages.spec.ts` tests owned config editing, explicit secret reveal, and external resource behavior.                   |
| Stack onboarding left editable configs external                                                      | Managed and discovered stacks, Compose overrides, shared configs. Existing browser tests check bundle staging and save without deployment.                                                                                               |
| Raw Inspect was easier to read than reconstructed configuration                                      | Inspect tabs across resource detail pages. Stacks display saved or observed Compose. Existing resource conformance tests check navigation and the read-only stack source.                                                                |
| Preview Save returned access denied, and Logs and Console worked only on the live site               | Preview proxy and authorization, saved and unsaved source flows, Logs and Console entry points. Browser fixtures cover save authorization and error feedback. Live streaming and console remain separate QA checks.                      |

## Verification boundaries

The browser tests use isolated API fixtures and assert which endpoint receives
each write. They exercise the actual editor and menus in both desktop and mobile
layouts. The stack-editor test checks that a rejected save never calls deploy.
The scale tests check that list, stack tab, and service detail send only the
runtime replica update.

## Isolated preview verification

The updated QA preview on port 3005 passed browser checks against the isolated
Swarm. A fresh container draft showed Unsaved changes, then saved and reopened
its Compose source after a reload without deploying. The discovered service
editor offered Save and Save as template, while the managed service editor
offered Deploy saved source. The service actions menu opened Scale with the
live replica count. A task in the service Tasks tab opened the running
container Overview. A temporary service template was saved, reopened as a new
Swarm draft, and removed from the template library. The browser checks did not
deploy source or submit a scale change.

## Agent routing

The route coverage check passes with the source read, create, and protected
file operations mapped for agent forwarding. One-time Git import uses
repository credentials on the manager. Local native Compose imports and
external-directory adoption write to the configured Projects store on the
host serving that workflow.

## Resource lifecycle matrix

The test fixtures used the QA Docker manager and a temporary worker. Each
fixture attached a named volume, a network, a config, and a synthetic secret.
Runtime verification read the files inside containers and inspected the
actual task nodes, networks, mounts, and replica counts.

| Entry point                          | Observed coverage                                                                                                                                                                                                                                                          |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Swarm stack from Git or creation     | SwarmCD bundle and SOPS at rest, deploy, scale from two to three to one, save config and secret changes, move to the worker on redeploy, down/up, and removal.                                                                                                             |
| Discovered Swarm stack               | Adopted without changing the running service, then exercised the same lifecycle. Stack-owned configs entered the bundle. Write-only Docker secrets required replacement values.                                                                                            |
| Discovered independent Swarm service | Created with the service API and independently with Docker, then adopted without changing the original service ID. Exercised scale, constrained redeploy on the worker, down/up, and removal. The independent service keeps its own managed source.                        |
| Native Compose                       | Created, discovered from the configured project directory, and imported once from Git. Verified file mounts, edit/redeploy, scale to three and one through Compose, and removal. Native Compose runs on the selected engine rather than using Swarm placement constraints. |

The discovered-secret Edit action stages a new protected file in the owning
bundle. Save waits for the replacement, and deployment remains explicit.
Chromium verified the list and detail entry points, masked reveal, encryption
at rest, and updated bytes after deployment.

Native Compose originally passed SOPS envelopes through to containers. The
deployment path now decrypts in memory and supplies contents through Docker
Compose's file injection. Workspace reads mask protected inputs unless
explicitly revealed. Workspace edits preserve SOPS protection, and new
uploads under `secrets/` use the configured age recipients.

The template gallery gained an independent resource-type filter. Raw templates
were created and viewed in Chromium for Compose workloads, Swarm services, and
Swarm stacks. For each type, a raw template with bundle files and a copy from
an existing resource were filtered in the gallery API, opened in the editor,
and saved as separate sources. All six deployed into Docker with the expected
mounts and file payloads. Each passed replica changes and payload updates.
Swarm instances also moved to the worker on redeploy. A Docker config naming
failure from long generated names was fixed and retested with those names.

## Onboarding follow-up

- Projects offers **Import Compose from Git**. The import copies the directory
  once without a GitOps record or Docker deployment. The QA API verified flat
  Compose and SwarmCD bundle layouts with protected files. A SwarmCD directory
  can still contain runtime settings that need editing for standalone Compose.
- A global administrator can select **Adopt Compose source** on a running
  Compose container outside the configured project folders. The application host
  must be able to read the recorded directory. QA verified that adoption leaves
  the old directory and containers untouched, then deployed the managed copy.
- Services offers its own source editor and **Saved service sources** list.
  Independent services store bundles under `services/`, use an independent
  Docker ownership label, and remain listed when stopped. QA created and
  imported service bundles, updated and redeployed them, brought them down and
  up, and removed them. A stack and service with the same name were stored
  independently. Existing managed service sources stored as stacks remain
  accessible through their original stack ownership.
- The new native Compose copy workflows were verified on a local host. Remote
  native Compose import and adoption through an agent are outside this coverage.

## Where the regression tests live

- `tests/conformance/resource-authoring.spec.ts` covers cross-resource authoring and template flows.
- `tests/conformance/swarm-pages.spec.ts` covers observed source, service editing, stack configuration, protected files, and form behavior.
- `tests/conformance/node-project-pages.spec.ts` covers task-to-container routing, stale target checks, Compose detail navigation, and template browsing.
- `backend/internal/template/bundle_test.go` covers typed template storage and rejecting unsafe bundle paths and plaintext secret files.
- `TEMPLATE_WORKFLOW.md` records how templates are stored, classified, saved, and used.

### Managed stack import and continuous deployment

The isolated QA Swarm used two replicas for both storage lanes. The import
repository contained `minimal/compose.yml`, a sibling `env_file` outside the
stack directory, a relative config, an optional missing env file, and a
SOPS-encrypted secret. Import saved a normalized bundle under
`stacks/<name>/{compose,files,secrets}` and created no Docker services.

| Check                    | Result                                                                                                                                                                                                                                                                                                                                                                                                      |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Filesystem timer         | An unchanged tick reapplied the source without replacing tasks. Editing the saved backing config directly rotated the config on the next tick. A Save replaced the secret under SOPS, and a subsequent tick deployed it. An explicit stop survived the next tick.                                                                                                                                           |
| Git-backed timer         | HiveMind published Save to a dedicated Git branch. A separate checkout pushed a backing-file edit. The next tick fetched that commit and rotated the config. An unchanged tick kept the running tasks, Save rotated the secret on a later tick, and an explicit stop survived the next tick. The final preview also recreated a service that was removed outside HiveMind using the newer committed config. |
| Imported secret recovery | The QA manager initially lacked the source key. The source flagged the secret, reveal and deployment were blocked, and ciphertext matched the import byte for byte. Adding the test key unlocked reveal and deployment without rewriting ciphertext. Separately, the editor saved a replacement as SOPS and deployment read the new plaintext.                                                              |
| Registry policy          | An authenticated private QA registry served an updated digest under the same tag. `always` resolved and deployed the new digest. `changed` kept the previous digest for the unchanged reference.                                                                                                                                                                                                            |
| Dependency readiness     | A missing dependency and a running dependency without a health check both blocked deployment. A healthy dependency allowed deployment.                                                                                                                                                                                                                                                                      |
| Explicit pruning         | Removed generated configs and secrets with no references. The live and previous versions remained available for running tasks and rollback.                                                                                                                                                                                                                                                                 |
| Independent recovery     | Decrypted the imported secret in a protected scratch copy and ran native `docker stack deploy` on it. Both replicas read the imported environment, config, and secret values. The managed ciphertext remained byte-identical.                                                                                                                                                                               |
| Authenticated browser    | The stack Source tab displayed the unresolved-secret warning. The editor kept the value hidden, accepted a replacement, and saved it without deploying. The timed deployment dialog persisted enablement, interval, and image policy.                                                                                                                                                                       |

The preview tests used the local Swarm manager, a separate Git remote, and
synthetic secrets and images. Agent route coverage checks the proxy allowlist.

Backend package tests and backend and frontend lint passed. Browser conformance
reported 716 passed and 8 skipped across the configured desktop and mobile
profiles.

### Legacy bidirectional Git sync retirement

Upgraded the isolated QA preview from schema 117 to 118 with a synthetic
two-way sync, a linked project, and an enabled webhook. The upgrade retained
the sync record, released the project for editing, and disabled automatic sync,
backup on save, and the webhook. The authenticated browser displayed the record
as Retired and exposed history without an edit or run action. The API rejected
both a new bidirectional sync and a manual run of the retired record.

Imported a flat Compose repository with file-backed config and SOPS secret into
each managed store. Import created neither a sync record nor a Docker service.
After initial deployment, pushed a conflicting config change to each original
import branch and a different config change to its saved bundle. The next
scheduled deployment on both filesystem and Git-backed storage rolled two
Swarm replicas onto the saved config and preserved the replacement secret.
The original import branches had no effect on either deployment.

## Observed workload ownership

Tracking: #306 (owner onboarding) and #307 (template action).

The cf.120 production QA pass verified resource links, config viewing, and live
service scaling before onboarding. It also found Edit in the service and
container menus for an unsaved stack, and Save as template in the config editor.

- An observed Swarm service or task in a stack opens onboarding for the whole
  stack. Saving returns to the originating resource without issuing a deploy.
- An observed independent Swarm service or Compose workload onboards as its own
  unit. A Swarm task never creates a standalone Compose workload.
- Review is read-only until Save succeeds. Edit on a task resolves the saved
  owning service. Config and secret file editors require a saved owner.
- Save as template belongs on the workload definition and is absent from
  config, secret, and other individual workspace file views.

## Backup sources and managed storage after PR #311

- **System → Backups** is the entry point. System, Volumes and Resources identify
  the data being protected. A backup configuration records scope, destination,
  schedule, last run and status. Offer destinations based on the source.
  Consolidate Git backups here and preserve links to existing configurations.
- Resource backups cover persisted stacks, standalone Swarm services and Compose
  workloads. Preserve relative Compose, config and env paths and keep SOPS
  secrets encrypted. Volume contents use volume backups. Managed storage is the
  primary copy. A Git backup publishes a separate copy to its configured destination.
- Managed Storage lists content type, storage type, effective management path
  and bundle count. Swarm storage follows cluster scope. Compose workspaces
  retain host identity. Use the shared table and menu, with repository details
  when available, scoped related resources and read-only Browse through the
  existing editors. A configured Git datastore appears in both Managed Storage
  and Git Repositories. A backup destination role requires an actual job.
- Audit Storage & Limits against the backend. Explain primary Compose writes
  versus discovery, the Swarm bundle root, and SOPS recipients and key
  availability. Move backup-only defaults and retention to the backup workflow.
  Remove a setting only once all consumers are accounted for.

| QA scope                   | Acceptance                                                                                                                                                                                                                                                                                                                                               |
| -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Git-backed managed storage | Use a fresh checkout with a separate writable upstream and an import-only repository. Exercise UI creation, Docker CLI deployment followed by discovery/adoption, and registered repository import where supported. Verify the upstream tree, backing file contents, SOPS ciphertext, repository role, read-only browsing and deploy from saved sources. |
| Backup destinations        | Use independent destinations for system state and bundles. Run backups, check the resulting destination contents, then check history and the available restore paths. Run destructive restore tests against disposable targets.                                                                                                                          |
| Storage settings           | Verify each retained setting through save, reload and its observable effect. Cover filesystem and Git, locks, inaccessible paths, cluster and host scope, and repository permissions.                                                                                                                                                                    |

### Verified in a fresh QA workspace

- Created a stack, standalone Swarm service and standalone Compose workload in
  the UI. Created equivalent workloads with Docker CLI commands in the isolated
  QA engine, then onboarded each through the UI.
- Imported a stack, service and Compose workload from a registered Git repository
  containing a minimal Compose directory, relative config and SOPS ciphertext.
  The Swarm bundles published to the writable upstream under
  `stacks/<name>` and `services/<name>`. Compose workloads saved to their
  configured project workspace. Checked upstream contents and ciphertext.
- Changed the backing config in a second Git checkout and pushed upstream. The
  one-minute schedule fetched the new commit and rotated the running service's
  Docker config. Verified the new config bytes by inspecting Docker.
- Ran a Compose project Git backup to a separate repository with its backing
  files selected. Verified Compose, config, ciphertext and Git backup history.
- Ran an encrypted local system backup and restored a changed project file from
  it. Ran a local volume backup and restored a changed volume file. Both restores
  recovered the original bytes. Full-instance recovery was outside this run.

### Open after this slice

- Store standalone Compose primary bundles in the configured Git datastore.
- Add backup configurations for Swarm bundles and a Git destination for encrypted
  system backups. The QA system Git repository was created for that test and has
  only its seed commit. Expand filesystem/shared storage destination choices.
- Move backup-specific settings into Backups and complete the save/reload and
  effect checks for every retained Storage & Limits setting. Keep the binary
  copy limit until its remaining repository-copy caller is retired.

### Follow-up UI checks for backups and repository onboarding

- Keep one backup header and summary layout on all three source tabs.
- Repository badges describe confirmed storage and backup roles. Backup and
  datastore rows link to their own scoped views. Offer stack browsing from
  eligible, unassigned repositories. Direct stack-browser links to storage or
  backup repositories show their role-specific destinations.
- Browse candidates in the shared table. Put branch selection and scan in the
  page header, allow individual row selection, keep per-row Onboard, and confirm
  the number of eligible bundles before Onboard all. Saved sources can be
  reviewed before deployment.
- Bundle names open managed workload details. Browse remains available from the
  bundle action menu. Saved standalone services without a Docker service open
  their saved source.
- Replace the saved services popup with a searchable, paginated table under
  Services. Verify source links and preserve the originating environment scope.
- Show saved standalone services in the main Services table. Verify combined
  pagination, a distinct Not deployed state, source links, and replacement by a
  single Docker service row after deployment. Keep deployed services at zero
  replicas distinct from saved-only rows.

### Legacy Git and backup navigation audit

- Verify View Details opens the repository overview, with storage and backup
  links for the repository's configured uses.
- Verify desktop and mobile backup names have no Compose project navigation.
  Configure and run backups from the schedule list. Old backup-to-project URLs
  return to Resource backups.
- Remove Sync from Git and remote editor actions from Compose workload menus
  and editors. Old deployment and bidirectional sync creation URLs open the
  backup list without a form. Repository import still opens the import workflow.

### Repository workflow coverage

- [x] **QA-REPO-01 — Exercise repository workflows from the populated UI.**
      The existing browser suite covers stack import requests, repository
      details, and opening the backup schedule dialog. It stops short of
      following some visible links or saving and reloading a schedule.
      Before changing repository behavior, add Playwright acceptance cases for
      the affected paths and run them against the current build. Cover
      unassigned, managed-storage, backup, and dual-use repositories, including
      disabled repositories and restricted access. From the populated list,
      exercise Add, Edit, Test Connection, Remove, and Browse Stacks. Follow
      View Details, Back, Managed Storage, and Backups and verify the intended
      resource and scope at each destination. Verify that importing saves the
      expected bundle without deploying, and that changing a resource backup
      schedule persists after reload. Keep fixture results and QA preview
      results separate. Leave this item open until coverage and any confirmed
      fixes are verified.

  - Baseline on cf.123: nine checks passed. The direct stack browser still
    offered Find Compose files to a repository reader with no authorized
    Swarm destination. It now requires an eligible manager before showing
    scan and onboarding controls.
  - Browser fixtures: all 40 runs passed across desktop and mobile in light
    and dark mode, including repository actions, scoped destinations,
    save-only import, and backup schedule persistence.
  - QA preview: verified the direct link with a temporary repository-reader
    account. Verified repository add, test, edit and removal, opened scoped
    storage and backups, and saved and reloaded a backup schedule before
    restoring it. A disposable import wrote Compose, config, and SOPS secret
    files to the QA Git datastore and reported zero deployed services after
    reload. Removed the disposable bundle, repository, account, and role.

### Backup schedule consistency

- [x] **QA-BACKUP-01 — Use the same schedule section, table, and primary row actions on System, Volumes, and Resources.** Verify schedule edits persist on all three tabs. Check that Resources retains its Git destination and interval or on-save triggers.

  - Desktop baseline: System and Volume edits passed. Resources lacked the
    shared Scope column. The three tabs now use one schedule section, table,
    mobile card, and Configure schedule / Run now row actions.
  - Browser coverage: 56 workflow and table checks passed across desktop and
    mobile. System and Volume cron edits and the Resource interval persisted
    after reload. Resources still showed its Git destination and on-save trigger.
  - QA runtime: Resource and Volume backups completed on scheduler ticks in
    the main preview. The main preview's Docker daemon could not mount its
    System backup data path. System recovery backup completed on a scheduler
    tick in the backup QA environment with that path mounted.

### Repository, storage, and backup preview follow-up

- [x] **QA-REPO-02 — Declare repository use on Add/Edit and enforce it in pickers.**
      QA shows Managed Storage on the datastore and Backup destination on the
      bundle-backup repo. The import and system-backup repos have blank Use cells.
      Today tags come from storage references and Resource backup jobs. There is no
      import role. The system-backup repo is a seed fixture for Git support tracked
      above. Decide how declared uses and configured references appear, then verify
      the repository list and every picker offer the appropriate roles.
- [x] **QA-STORAGE-01 — Open saved bundle directories from Managed Storage.**
      The location table's Browse action reveals a plain, unpaginated bundle list.
      Clicking a bundle name opens a workload, while an additional Browse action
      opens its files. Use the shared, bounded file browser for directory navigation
      and reuse existing file views for individual files.
- [x] **QA-BACKUP-02 — Show an actual Backup schedules table on Resources.**
      System and Volumes had a dedicated schedule table. The reported
      Resources workflow lacked the equivalent table. Check for the shared
      columns, real schedule rows and row actions on all three tabs, and
      a clear schedule-table empty state when there are no policies.
- [x] **QA-BACKUP-03 — Add a file-browser entry point for backup directories.**
      Resource backup rows show the Git destination and may link out to the forge.
      System and Volumes expose restore-oriented file actions where available.
      Verify Browse opens the scoped, read-only backup contents for each supported
      destination without starting a restore.
- [x] **QA-IMPORT-01 — Use one discovery-first import flow for all workload types.**
      Stacks, Services, and Compose workloads call the same dialog with different
      kinds. It shows all enabled repositories and asks for a destination name and
      Compose path before discovery. Only Stacks can switch to the repository
      browser. Verify all entry points browse eligible import sources, discover
      Compose files for the selected branch, suggest an editable destination name,
      and open the saved workload of the selected kind without deploying it.

Verification in the QA preview:

- Added and edited declared repository uses and verified that they persisted
  after reload. Checked the actual import and Resource backup pickers against
  the declared roles. Assigned roles to the existing QA repositories.
- Opened a saved bundle directory from Managed Storage, navigated its folders,
  and opened a file in the existing read-only editor.
- Opened System, Volumes, and Resources with empty schedules and verified the
  schedule tables and their empty states. Populated all three and verified
  the scope, destination, schedule, last run, status, and row actions in
  each table. The history section is present on all three tabs.
- Browsed actual Git and Volume backup directories read-only. Browsed files
  from an encrypted System snapshot in the backup QA environment.
- Discovered the same Compose file through Stack, Service, and Compose
  workload import, confirmed the suggested name, and opened each saved source
  without deploying. A deployed check caught the Compose endpoint rejecting
  the discovery revision. It now accepts and validates it like the other
  imports, and the live check passed after the fix. Removed the temporary
  repositories, schedules, and imported resources.
- The expanded desktop conformance run passed 83 checks. The final repository
  and backup acceptance suite passed 60 checks across desktop and both mobile
  themes. The initial mobile pass caught overlapping role checkbox touch
  targets, which the final build corrected.

- [x] **QA-BACKUP-04 — Share backup entry points and history search.**
      [Issue #312](https://gitea.home.prettybaked.com/constructorfleet/arcane/issues/312).
      All three tabs share Create backup, Create schedule, Backup storage targets,
      Refresh, and searchable history. Recovery controls appear on System.
      Compose detail links open the same Resources workflows with the source selected.
      Resource backups support saved Compose workloads, stacks, and standalone Swarm
      services. The scheduled workflow waits for a scheduled or manual run.
      The Swarm backup includes the entire saved bundle and keeps SOPS ciphertext.
      Verified the former UI and backend failures before implementation, then passed
      50 desktop and mobile browser checks and the related backend suites. At port
      3008, System and Volumes saved schedules and completed new backups. A stack and
      standalone service each saved a schedule, ran it from the row, and recorded a
      Git revision. Checked Compose, backing config, and encrypted secret bytes in
      the Git destination.

- [ ] **QA-BACKUP-05 — System backup fails on the primary QA preview.**
      Port 3006 records a failed run because its Docker daemon cannot see that
      instance's data directory. Port 3008 uses the mount-capable QA engine and
      completed a new encrypted System snapshot through Create backup. The original
      preview still needs compatible mounts. Production execution was not verified.

- [x] **QA-BACKUP-06 — Replace read-only backup browser popups with a page.**
      Open the shared file browser from the Resources destination and System and
      Volume history. Keep folder navigation, a return link, and read-only actions.
      The old preview failed the navigation checks as expected. The shared page
      passed both desktop and mobile route checks with all three backup sources.

- [ ] **QA-BROWSER-01 — Adopt the Managed Storage browser across HiveMind.**
      Use the shared page-level FileBrowser for the remaining repository file
      selection, volume files, and workspace file navigation entry points. System
      and volume selective restore need a shared selection mode. Resource backup
      history needs to open the browser at the selected Git revision.

- [x] **QA-BROWSER-02 — Add Finder-style folder disclosure.**
      Expand and collapse folders inside the shared file list while keeping sibling
      rows visible. Retain folder navigation and breadcrumbs. Verified inline
      expansion and collapse against QA backup data.
- [x] **QA-BACKUP-07 — Add Resources backup history row actions.**
      Browse the selected Git revision in the shared file browser and verify it
      stays scoped to the configured backup directory. Backend tests verify that an
      older revision lists its original files and rejects paths outside the backup.
      Verified the row menu and the selected revision in the QA preview.
