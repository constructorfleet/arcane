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

- [x] **QA-BACKUP-08 — Create and recover a System Git backup on the control plane.**
      [Issue #312](https://gitea.home.prettybaked.com/constructorfleet/arcane/issues/312).
      The manual release profile in QA ran the manager in control-plane mode
      with persistent SQLite, a data volume, and no Docker socket. The
      UI compressed and encrypted a 149 MiB database and committed only
      the resulting archive to private Gitea over SSH with a write deploy
      key. A wrong recovery key was rejected. The correct
      key staged a restore without changing the active database. A manager
      restart restored the repository configuration from the snapshot. The
      pre-restore database remained available and the restored backup kept
      its successful run and pinned Git revision. Project and managed bundle
      files, a test Docker volume, and the workload start time were unchanged.
      Local and S3 schedules still use the existing Docker-dependent workflow.
      The Git destination supports manual runs. The desktop and mobile
      acceptance checks cover destination filtering and the manager restore
      route.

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

## Merged epic QA for 3.0.1-cf.122

- [x] The preview at http://localhost:3011 started from merged revision
      `1dbcf11aa`. It uses a dedicated Docker engine, database, and Git fixtures.
      Ports 3004–3010 and their supporting QA processes were stopped.
- [x] Desktop and mobile UI conformance passed 422 checks with four skips on the
      merged build. The preview runs below used the browser for application
      actions. Docker CLI created the discovery fixtures.
- [x] Created, discovered and onboarded, and imported a stack, a standalone
      service, and a Compose workload. Deployed each source, edited and saved
      its command, redeployed, and verified the edited command on the running
      container through Raw Inspect for all nine combinations.
- [x] Opened the repository details and verified repository roles and that
      stack import browsing is offered only for import sources. Browsed a
      managed-storage bundle and opened the selected backup revision.
- [x] Created a local volume backup and a local System backup. Changed a file
      after each backup and restored the previous contents through the UI.
      The System check covered selective project-file restore.
- [x] **Resource backup restore missing.** Added Restore as copy to the selected
      Git backup revision. Verified copies of all three workload types with
      backed configs and secrets, then separately deployed each copy and
      verified a running container. Desktop and mobile acceptance checks cover
      the selected revision, required name, and save-only behavior.
- [x] Created and deployed a raw template and a template captured from a
      managed workload for each of the three workload types.
- [x] **Expanded file rows skewed the page range.** The shared file browser
      counts top-level entries for pagination and renders unknown sizes as
      a dash. The updated storage and backup suite passed all 32 desktop and
      mobile checks on the QA build.
- [x] Saved a command change in a Git-backed stack, enabled a one-minute
      timed redeploy through the UI, and observed the running task get
      replaced without clicking Deploy. Disabled the QA timer afterward.
- [ ] A full System instance restore and object-storage backup destinations
      remain outside the verified localhost matrix.

## Direct repository import

- [x] **QA-IMPORT-02 — Filter SwarmCD stacks out of Project imports.**
      A mixed Gitea fixture separated Stack and Project candidates. A
      SwarmCD-only branch showed an empty Project list. Browser QA saved a
      Project with its root environment file on both a local manager and a
      control plane. A direct Project request for the SwarmCD stack returned
      400 without saving a bundle.
- [x] **QA-IMPORT-03 — Retire standalone service repository import.**
      Services opens creation from scratch. A legacy import URL returns to
      Services and the old discovery and import requests are rejected.
      Browser QA reviewed and saved the Stack bundle with its backing config
      without creating a running service. Desktop and mobile conformance
      covered the repository configuration page and both import entry points.

- [x] Open the shared import browser from Stacks, Services, and Projects.
      The import popup is retired. The existing repository Browse Stacks link
      uses the same browser and still supports bulk stack onboarding.
- [x] Verified all three import entry points at http://localhost:3011 with
      two Compose candidates on the same Git branch. Saved
      `qa-browser-stack`, `qa-browser-service`, and `qa-browser-compose`,
      reloaded each saved source, and verified return navigation kept the
      repository and branch selected. Backup and storage repositories were
      absent from the import picker.
- [x] The 18 focused desktop and mobile conformance checks passed, including
      repository roles, bulk stack onboarding, and lifecycle entry points.

## Compose Workloads navigation and detail pages

- [x] Moved Compose Workloads next to Containers and gave Templates, Variables,
      and Git Repositories separate links. Verified desktop navigation and the
      mobile menu in the QA preview on port 3011.
- [x] Reused the shared Containers table and preserved navigation back from
      container details. Verified `qa-git-compose` showed its running container
      but no containers from a different workload. Verified a saved,
      undeployed `qa-browser-compose` showed the empty state.
- [x] Verified the Compose workspace, separate Logs tab, and removal of the
      Git Backup tab. An old Services URL opens Containers and an old Git
      Backup URL opens Overview. The Compose backup schedule is still present
      under System → Backups → Resources.
- [x] All 102 focused desktop and mobile conformance checks passed, along with
      the container, project, and project-listing Go suites.

## Projects follow-up

- [x] Restore **Projects** as a first-class navigation entry. Keep Stacks and
      Services under Swarm. Group Git Repositories, Templates, and Variables
      under **Configuration**. Remove the legacy Configuration source field
      from the project list and details. The later navigation decision below
      supersedes the top-level placement.
- [x] Keep observed project information on Overview and runtime Inspect on
      each individual resource. Reuse shared resource tables for Containers,
      Networks, and Volumes. Use one shared table for project Configs and
      Secrets, showing consuming services, mount targets, and backing-file
      status. Open backing files in the Compose editor and hide secret values
      until explicitly revealed.
- [x] Keep editable file-backed configs and secrets alongside the saved Compose
      file and encrypt them with SOPS in storage for literal bundle-relative
      paths. Preserve those paths in the saved bundle. At deployment, materialize
      decrypted copies on the selected host and retain them at stable paths for
      the lifetime of their mounts.
      Verify the saved bundle supports manual recovery on the selected host.

QA verified navigation, repo import, scoped resource tabs, backing-file links
after reload, secret reveal, file edits and redeploy. The edited files stayed
encrypted in the saved bundle and remained available after a container restart.
A separate recovery run decrypted the files and started the project with
`docker compose up`. The focused browser suite passed 34 checks across desktop
and mobile.

- [ ] Extend initial import protection to resolve interpolated `file:` paths
      before saving the bundle.

- [x] Group Projects, Templates, and Variables under **Deploy** on desktop
      and mobile. Keep Git Repositories under **Configuration** and Stacks,
      Services, and Cluster under **Swarm**. This supersedes the earlier
      placement under Configuration. Verified both menus and followed their
      Projects and Git Repositories links in authenticated QA. All eight
      focused browser conformance checks passed.

## Swarm-first sanity check

### Operating contract

1. **The swarm must outlive HiveMind.** Operators can install HiveMind on day
   zero or on an existing cluster. The workloads continue running if HiveMind
   is removed. Recovery uses Docker tooling, saved Compose and backing files,
   and decryption keys available independently of HiveMind. Keep Projects for
   workloads that need standalone Compose on a selected host, such as device
   mappings that Swarm services cannot express.
2. **Adoption preserves recoverability.** Discover existing workloads and
   link their resources regardless of which tool deployed them. Discovery is
   read-only and creates no bundle. Explicit onboarding saves the whole
   workload under its owning stack, standalone service, or project.
3. **Managed deployment is optional.** Once the source is saved, HiveMind can
   edit, deploy, and optionally redeploy it on a timer. Saving and deploying
   are separate actions. The operator decides when to hand off deployment for
   each workload. The managed store remains the source even when the files
   live in Git.

The distinguishing workflow is a full handoff from an already-running Swarm to
portable, editable saved source. During the comparison, Portainer documented
limited control over external deployments. Komodo documented live Swarm
management and importing existing projects by supplying the original Compose.
SwarmCD starts from source in Git. HiveMind starts with the live swarm, can use
existing source when available, and leaves a bundle usable outside the app.

### One-time import and reconciliation

Build and verify this before the Cluster and settings refactor. Reuse the
repository browser and stack editor for review and input completion. Record
any overlapping legacy drawers or popups for the UI audit.

The test swarm originally deployed with Ansible. Ansible was later adapted to
render file-backed Compose, configs, and SOPS-encrypted secrets for SwarmCD.
The generated repository can supply the initial bundle, validate reconstructed
source, or fill gaps in a bundle already saved from discovery. The base stacks
have an Ansible Compose source and no import repo. Ansible provisions their
external configs and secrets through Docker.

- [ ] **Onboard from observation alone.** Use the owning stack or service and
      build the Compose from live resource definitions. Save readable configs as
      backing files, preserve mount references, and show secret references whose
      values Docker cannot supply. Projects keep their discovered deploy host and
      use any readable backing files. Allow a saved bundle with outstanding inputs
      and require those inputs or explicitly retained external dependencies before
      its first managed deploy. Keep the running workload intact during onboarding.
- [ ] **Match imported Compose to observation or an existing saved bundle.**
      In the shared repo browser, match stacks by stack name in the selected
      swarm and projects by project name and deploy host. Ask when a match is
      ambiguous. Offer **Onboard existing stack** for observed matches and
      **Import as new stack** for unmatched source. An existing saved bundle gets
      a review of proposed changes. Users can select multiple candidates and
      review exceptions before saving. Import can onboard a match directly from
      observations before a saved bundle exists.
- [ ] **Fill missing inputs and show deployment differences.** Resolve backing
      paths relative to the imported Compose. Compare deployable configuration
      against the live workload and show changes such as image, placement, and
      mount targets. Fill missing inputs from readable Docker resources or the
      imported source. Accept the SOPS key or a replacement value. Preserve any
      imported ciphertext the key cannot open and mark it outstanding. Use a
      missing-input marker when discovery has no bytes to recover. Keep values
      hidden by default and save recovered secrets encrypted in managed storage.
      The original import repo has no ongoing role after onboarding.
- [ ] **Verify both routes on representative stacks.** Onboard an Ansible
      base stack with its readable configs and user-supplied secrets. Reconcile a
      SwarmCD stack against the generated repo with both a usable and an unusable
      key. Cover observed-only, already saved, and unmatched imports, plus
      projects with a known deploy host. Check that onboarding leaves workloads
      running as observed and that resolved bundles support explicit deploy and
      manual recovery.

The isolated Swarm QA test onboarded an observed stack with an API-created
external config and secret. It copied the readable config into the bundle
and offered a replacement secret in the saved editor. It also matched a
repo bundle to a second observed stack, saved ciphertext using an unusable
key, and reconciled the existing bundle with the usable key. Service IDs and
versions remained the same during onboarding and reconciliation. Explicit
deploy and redeploy worked for both stacks. Docker task mounts contained
the expected inputs and both saved secret files had SOPS metadata.

The project and shared-value follow-ups below remain open. The repo review
reports affected service fields and resource definitions. More elaborate
semantic diffing and project host matching still need their own coverage.

### Repository import with a request-only SOPS identity

- [x] Reproduced the live `pkgnest` error with a valid repository identity
      and no managed-storage recipients. In isolated browser QA, review and
      save succeeded, the original ciphertext was identical on disk, and the
      secret stayed flagged. Saving left Swarm services unchanged.

### Cluster SOPS keys and import review

- [x] Fixed the Stack import review reported by live QA. In isolated QA,
      two separately encrypted secrets went from two warnings to one to zero.
      With a temporary import key and an empty keyring, HiveMind generated one
      deployment key. With Keep this key selected, HiveMind used the supplied
      key as the cluster's only key. In both cases the saved bundle contained
      encrypted secrets, saving left Docker alone, and deployment started a
      replica that could read both secrets. Verified in QA only.

- [x] Acceptance checks caught the old observed-match label and the false
      differences caused by comparing reconstructed Swarm fields to Compose.
      The review now reports observed service membership and normalized image
      changes. Saved bundles still compare their declared Compose settings.
- [x] Desktop and mobile browser checks cover the Cluster key form, the
      recipient-only list, and inline secret replacements in repository review.
- [x] In isolated QA with a socketless control plane and a Swarm manager
      agent, used Cluster → Secrets & Keys to add one key and the review
      checkbox to save a second. Two source files encrypted to distinct
      recipients stayed byte-for-byte intact. A third file was replaced in
      review and saved encrypted to the cluster recipients. Saving did not
      change the running service. Deploying verified all three mounted values.
- [x] Restarted the QA agent and redeployed from saved storage with no SOPS
      environment keys. Docker restored the service after it was scaled to
      zero and mounted all three expected values.

### Safari detail page module loading

- [ ] Native Safari reproduced a regular 500 opening resource details.
      BookStack's links worked in the sidebar browser. The affected Safari tab
      reported “Importing a module script failed” before requesting secret
      metadata. The same BookStack secret link opened from a fresh Safari tab.
      The cause of the failing tab's specific module load remains open.
- [x] Before the change, a blocked detail module produced the same generic
      500 screen. Desktop and mobile browser checks now verify that the
      recovery link targets the original resource URL, including its
      navigation context. Verified the link in WebKit against an actual QA
      Swarm secret by interrupting the module load and then reopening the
      original detail in a fresh tab.

### Host-aware Project import

- [x] Verified in QA with a socketless control plane and two isolated Docker
      engines. Both agents reported a discovered Project named `qa-project`.
      Importing from the browser to Host B saved its bundle and opened its
      Compose page. Both original containers survived the save. Host A stayed
      discovered, with no matching bundle written to its storage.
- [x] Confirmed the selected Project's **Deploy saved source** action used the
      saved repository environment on Host B. Host A kept its original
      container and environment.
- [x] Reject competing Compose source directories for the same name on a single
      host. A second import into an existing managed bundle returns a conflict
      and preserves its files.
- [ ] Add review and missing-input reconciliation for saved Project bundles.
      Validate this separately from save-only onboarding of discovered Projects.

### Shared inputs and local overrides

- [x] Persist the binding between a shared value and its backing file in a
      managed stack or standalone Swarm service. Write the resolved bytes into
      each bundle. Protect secret values in the database and use SOPS for the
      saved secret files.
- [x] Use the Shared inputs tab on a saved workload to edit a shared value,
      choose a bundle path or external Compose key, save a local override,
      resume inheritance, or detach a binding and keep its saved file.
- [x] Verified that a shared save updated two inheriting stacks and preserved a
      third stack’s override. Resuming inheritance restored the shared value.
      Tested against the filesystem QA preview on port 3016 and a Git-backed
      preview on port 3017. Verified the Git remote received the backing files,
      saving alone did not create Docker services, and explicit deployment read
      the updated bundle.
- [x] Track the exact external config or secret name and keep a per-bundle
      recovery copy for both stacks and standalone Swarm services. QA inspected
      live Docker specs after explicit deployment and verified they still
      referenced the pre-existing names. Editing a recovery copy changes the
      saved bundle. To change the external object itself, provision a new object
      name and update the workload's Compose reference.
- [x] Recreated an external config, a SOPS-backed external secret, and an
      external overlay in an isolated Swarm using Docker and SOPS. Native
      stack deployment mounted the expected data and attached the overlay.
      The saved ciphertext remained intact. The recovery order is documented
      in [SWARM-FORK.md](SWARM-FORK.md#recover-external-swarm-objects-before-deploying-their-consumers).
- [ ] Extend shared-input discovery during adoption, including accepting a
      missing shared secret once and selecting its consuming bindings. Verify
      cross-agent operation and document recovery order for external objects.

- [x] Git-managed storage requires an enabled repository registration with
      the Managed storage use. An unregistered remote, a disabled record, or
      an import-only registration cannot open the managed storage inventory or
      save a bundle. The QA checkout on port 3017 is registered and both
      Git Repositories and Managed Storage show its repository association.

## Next live deployment review

The next live release is the manual Swarm stack workflow. Operators can
onboard an observed stack or reconcile it from a one-time repository import,
save or edit the bundle, deploy it explicitly, and redeploy later.
Continuous deployment can stay in QA. Set `ARCANE_MANUAL_STACK_RELEASE=true`
on the deployment's manager and agents to disable the stack timer at the
scheduler and API and hide its controls. Legacy deployment sync is already
rejected server-side. One-time repo import and Git-backed bundle storage
remain available.

The release profile trims the System and Settings menus and search indexes.
It keeps authentication, users, roles, API keys, storage, backups, and
diagnostics reachable. Deferred pages retain their existing permissions and
direct links. Navigation visibility is independent of authorization.

### Resolve before promoting the onboarding build

- [x] After onboarding an observed stack, the secret detail page opens the
      missing file in the saved bundle. Browser checks verify replacement
      without deploy for both that case and a saved external secret.
- [ ] Verify the release candidate and manual profile through a remote
      manager agent if the live install uses that topology. Local QA verifies
      the workflow on an isolated Swarm; the remote route needs its own check.
- [ ] Re-run the required release checks against the published candidate and
      use the protected Gitea release workflow before promotion.
- [ ] Check the live-equivalent backup mounts before relying on System
      snapshots for a rollout. QA-BACKUP-05 was reported on port 3006; a
      mount-capable QA preview completed encrypted snapshots on port 3008.
      Full instance restore and S3 coverage are tracked separately.

### Include in the next live candidate

- [ ] Ship observation onboarding and one-time repo reconciliation for Swarm
      stacks, including outstanding inputs and explicit deploy/redeploy. Use
      the existing stack workspace and repo browser for review. Keep the
      already QA-verified Deploy and Configuration navigation grouping.
- [ ] Verify in the exact release profile that the timer is absent in the UI
      and cannot run or be enabled through the API. Manually deploy and
      redeploy both onboarding fixtures. Verify backing-file contents in their
      tasks, SOPS encryption in managed storage, and no Docker changes on Save.

### QA and rollout cleanup

- [x] Retire old local QA artifacts before the cf.123 rollout. Removed three
      stopped QA engines and moved three inactive preview directories to Trash.
      The port 3011 preview and Docker volumes were preserved.
- Before each rollout, inventory preview processes, stopped engines, fixture
  stacks, and temporary test files. Remove only artifacts owned by a retired
  test run.
- Keep browser reports for failed CI runs for 14 days. Exclude Playwright's
  temporary worker artifacts so canceled runs do not upload incomplete traces.
- [ ] Tear down the disposable live verification workload and its saved
      source after recording the onboarding and redeploy evidence.

### Other open work

- [ ] Finish repository reconciliation for Compose projects by name and
      deploy host, including an already saved or ambiguous match. Keep the
      shared values and local overrides work separate from the manual stack
      cut. Confirm portability for retained external Docker objects.
- [x] Validate scoped Compose includes during Project repository discovery
      and import. Acceptance tests cover explicit and default include
      environment files, variable precedence, a shared project directory for
      included overrides, and a backing-file path that escapes the bundle.
      Browser QA saved the included source on a socketless control plane.
      Native Docker Compose loaded that bundle and passed the expected value
      from the interpolated environment file to a disposable container.
- [x] Treat `project.env` as an ordinary file. Repository import preserves a
      root-level file explicitly referenced by Compose through `env_file`.
      Saving `.env` leaves the backing file intact. The Git integration
      loads the saved bundle and verifies the service environment, Compose
      interpolation from `.env`, and a secret protected with SOPS.
- [ ] Complete full System restore and object-storage backup destination
      coverage. Finish selective restore and the remaining shared file browser
      entry points tracked by QA-BROWSER-01.
- [ ] Follow the release with Cluster display and administration, the
      Storage & Limits split, and the System and Settings scope review.
      Keep one Backups page. Revisit the Settings heading after that work.
- [ ] Inventory remaining drawers and popups during the follow-up. The
      overlapping Git import confirmation has moved into the repo browser.

## Swarm Cluster administration discussion

QA-CLUSTER-01 covers Overview, Hosts, and the membership and Easy Join entry points.

Treat the cluster as the unit of configuration and deployment, including
installations that manage a single cluster. The same scope applies whether
or not HiveMind adds a global cluster selector.

- [x] Put Cluster administration and Git Repositories under **Configuration**
      as cluster-scoped objects. Keep Projects, Templates, and Variables
      under **Deploy**, scoped to the cluster.
- [x] Inventory the current System and Settings pages and their controls.
      See the proposed scope and placement below.
- [ ] Review the proposed split and confirm which controls belong to the
      cluster, HiveMind installation, individual host, or account before
      changing navigation or persistence.

- [x] Use the shared table components for discovered hosts running a HiveMind
      agent. Show host discovery and Swarm membership independently. A host is
      a Swarm node once membership is confirmed, even before it runs a workload.
- [x] Give eligible hosts join-specific actions and link confirmed Swarm
      members to Node details through the manager that returned their identity.
- [x] Verify a real host join and the transition to Node details in isolated
      Swarm QA. A disposable host joined as a worker through Easy Join. The Hosts
      link opened its Node details via the QA manager, and the API ID matched the
      worker ID reported by both Docker engines.
- [ ] Exercise host initialization, unlock, and leave through the UI on disposable hosts.
- [ ] Decide how to identify and display multiple Swarm clusters. Discuss a
      global cluster selector and how it would carry the selected cluster
      through navigation, resource lists, actions, and deep links.
- [x] Replace the inherited **Inspect Cluster** slide-out on host rows with a
      cluster-level Overview and any cluster-specific tabs agreed in the design.
- [ ] Confirm the product boundary for hosts outside Swarm. The preferred scope
      is a Swarm-first HiveMind that treats standalone Docker hosts as candidates
      to join. Projects still run on selected Swarm nodes via standalone Compose
      when a workload needs features unavailable to Swarm services.

Cluster route coverage lives in `tests/conformance/cluster-pages.spec.ts`.
The new Overview and Hosts checks failed on the previous implementation,
and the Agents list check reproduced the Easy Join dialog. The fixtures
separate connected workers, unjoined candidates, mismatched IDs, and offline
hosts. They cover direct Hosts links, the scoped join request, permissions,
and the return paths for membership and Easy Join.

- Automated QA passed 48 Cluster and Storage & Limits checks across desktop
  and mobile, 51 desktop Swarm regression checks, and both shared table checks.
- A signed-in preview against the isolated QA backend rendered Overview and
  the Hosts table. Easy Join and the resulting Node details link also passed
  against the isolated QA Swarm.

### QA-STORAGE-01 · Split Storage & Limits

- [x] Verify the new owner pages and links with the signed-in QA app. Keep the
      old path as a redirect, preserving the selected environment. Remove the
      combined form, Settings navigation item, search category, and Backups link
      to the old page. Exercise a scoped save on each new page.

| Settings                                             | Runtime use                                                                                                                                                                      | New location                        |
| ---------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------- |
| Projects and templates directories                   | Compose project creation, discovery, and recovery use the project root. The template catalog reads and writes the template root.                                                 | Configuration → Managed Storage     |
| Swarm bundle directory and SOPS age recipients       | Stack and service bundle storage resolves its filesystem or Git root. Secret writes use the configured public recipients.                                                        | Configuration → Managed Storage     |
| Additional project directories and symlink following | Project discovery and the filesystem watcher read these on the selected host.                                                                                                    | Cluster → Host storage settings     |
| Disk usage path                                      | The monitoring process reads this path for disk usage statistics.                                                                                                                | Cluster → Host storage settings     |
| Image upload size                                    | The target enforces it when creating an upload session and loading an image.                                                                                                     | System → Limits                     |
| Git file count, total bytes, and binary size         | The GitOps service still uses all three for one-time Stack, Service, and Compose Project imports. Existing Git backup code also retains its limit plumbing. Keep the saved keys. | System → Limits                     |
| Unmanaged backup retention                           | System and volume backup cleanup jobs read it on their execution targets.                                                                                                        | System → Backups → Backup retention |

The split retains the existing settings APIs and scope. The image upload
and repository import caps remain configurable per execution target.

The seven scoped acceptance checks failed on cf.123 before implementation.
The updated build passed 92 Chromium checks across desktop and mobile in
light and dark modes, including the surrounding backup and repository
workflows. In the isolated QA Swarm on port 3012, the owner links, settings
search, bookmark redirect, environment lock, and selected-target saves
worked with the real API. The saved upload cap rejected an oversized image
session. A repository review that succeeded at the default file cap was
rejected at a cap of one. QA values were restored and the test repository
was removed.

### System and Settings scope review

Proposed for review. Cluster ownership follows the workload, its source, and
the policies that act on it. Global ownership follows the HiveMind
installation. Host settings follow the machine or agent that uses them.
Account preferences follow the signed-in user across clusters. Decide scope
per control. The current Environment selector and the current menu heading
can each group controls with different owners.

| Current System page    | Proposed ownership and placement                                                                                                                                                                                                                                                                           |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Authentication         | Global under **System → Access** for sign-in methods, OIDC, LDAP, and federated credentials. Provider mappings may grant access to a specific cluster.                                                                                                                                                     |
| Users, Roles, API Keys | Manage identities, role definitions, and issued keys under **System → Access**. Each grant or key's authorized operations can be limited to a cluster. Personal keys stay under **Account**.                                                                                                               |
| Webhooks               | Cluster-owned under **Deploy → Webhooks**, with the target visible. Current webhooks already target an environment. Review inherited updater and Git sync actions against the managed deployment workflows.                                                                                                |
| Notifications          | Global **System → Notifications** for providers, credentials, mobile push, and presentation defaults. Put cluster-specific event routing and destination selection under **Configuration → Cluster** if supported. Device enrollment is personal.                                                          |
| Managed Storage        | Cluster-owned under **Configuration → Managed Storage**. Show the active store, where each bundle lives, and recovery context. Place cluster bundle storage settings here alongside the existing browser.                                                                                                  |
| Backups                | One **System → Backups** entry. **System** protects the HiveMind installation, **Resources** protects a selected cluster's bundles, and **Volumes** carries a cluster and the exact volume/host identity where needed. Schedules, targets, history, and restore use the same scope as their backup source. |
| S3 Destinations        | Keep provider accounts and credentials under **System → Backups → Destinations**. Cluster backup jobs select an allowed destination and prefix. Give HiveMind's own recovery backup an independently accessible destination.                                                                               |
| Branding               | Global under **System → Appearance**.                                                                                                                                                                                                                                                                      |
| Connectivity           | Global under **System → Connectivity** for application URL, frontend cache lifetime, environment fan-out limit, and agent-upgrade concurrency. Cluster membership and connections belong under **Configuration → Cluster**.                                                                                |
| Diagnostics            | Global under **System → Diagnostics** for the HiveMind process, runtime metrics, and profiling. Cluster health and host diagnostics belong with the cluster and host.                                                                                                                                      |

| Current Settings page | Proposed ownership and placement                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Storage & Limits      | **Configuration → Managed Storage** for managed stack/service/project bundle roots, template storage, and cluster SOPS recipients or key references. **Configuration → Cluster → Hosts** for extra Compose discovery paths, disk usage path, and host filesystem traversal settings. **System → Limits** for installation-wide request/upload ceilings; check enforcement first. Put backup retention with its backup policy. The current Git sync file limits are read by legacy sync. Confirm remaining callers before exposing any limits for one-time import. |
| Docker                | **Deploy → Defaults** for deployment pull policy. **Configuration → Cluster** for update-check registry or mirror selection. **System → Connectivity** for the application's base URL and **System → Runtime** for the default tools-image registry. Put console shell in **Account → Preferences** if made personal, and project environment injection with the Project before deciding whether to keep it. Apply prune policy at cluster scope and show the host targets under **Configuration → Cluster → Maintenance**.                                       |
| Security              | **Configuration → Cluster → Security** for scan, update-gate, and image-patching policy. Keep Trivy connections and credentials with the scanner configuration and worker network, privileges, and resource limits with its execution host. Put HiveMind-wide permission and runner limits for lifecycle hooks under **System → Security**; any retained hook definition belongs with its workload.                                                                                                                                                               |
| Timeouts              | **System → Runtime** for baseline Docker, Git, HTTP, registry, and scan timeouts, with overrides only where an owning connection or execution host requires them. Put deploy wait or readiness timeouts under **Deploy → Defaults** and allow a workload override where supported.                                                                                                                                                                                                                                                                                |
| Agent Tunnel          | Split manager HTTP/2 receive window into **System → Connectivity** and the per-agent stream tuning into **Configuration → Cluster → Hosts**.                                                                                                                                                                                                                                                                                                                                                                                                                      |
| Activity              | **System → Activity** for retention and execution limits. Keep the subject cluster visible when filtering history. Verify whether any retained history lives on individual agents before consolidating settings.                                                                                                                                                                                                                                                                                                                                                  |
| Builds                | **Deploy → Builds** for cluster build defaults and selected provider/project. Keep provider credentials in installation integrations or references to them; put workspace paths with the build host and history retention with the service storing it.                                                                                                                                                                                                                                                                                                            |
| Automations           | **Deploy** for per-workload timed redeploy and cluster image-update defaults. Keep native Compose auto-heal policy with **Deploy → Projects** if retained. Put scan schedules with **Cluster → Security**, prune schedules with **Cluster → Maintenance**, and GitHub credentials with **System → Integrations**. HiveMind's own housekeeping belongs under **System**.                                                                                                                                                                                           |
| Account Preferences   | Personal under **Account**. Keep UI behavior, including editor mode, independent of the selected cluster.                                                                                                                                                                                                                                                                                                                                                                                                                                                         |

Confirmed for the subsequent cluster and navigation work.

- Keep one Backups page with **System**, **Volumes**, and **Resources**. Use
  installation scope for System, cluster scope for Resources, and cluster plus
  host or volume identity where needed for Volumes. Link here from the owner.
- Start by splitting **Storage & Limits** across the owning pages. Decide
  whether to keep the Settings heading after that work.

Still open for review.

- Agree how instances may share S3 destinations without sharing unrelated
  backup data.
- Agree which integrations have installation-owned credentials and
  cluster-owned bindings. Switching clusters changes repository assignments,
  workload webhooks, and optional event routing. The same identity and
  provider can still be reused.
- Once the controls have homes, decide whether **Settings** still needs a
  separate landing page. Proposed direction is to retire it as a top-level
  destination after moving its controls and preserving existing links.
  Verify which inherited controls still have callers before removing them.

## Remaining drawer and popup workflows

Deferred for a separate inventory and workflow review.

- [ ] Inventory workflows that still open in drawers or popups across desktop
      and mobile. Start with dashboard events, notifications, and issues, then
      check shared entry points such as the activity center and related row
      actions. Record each entry point, what users do there, and any existing
      page that could host the workflow. Review the inventory and agree on which
      workflows should move to full pages before making changes.

- [x] Move Git repository Add and Edit out of the drawer. Use a shared
      configuration page from the list and repository details. Verify Save,
      Back, repository uses, and direct-route permissions on desktop and mobile.

## Discovered Projects

- [x] Show Docker-observed standalone Compose Projects on their deploy host
      before onboarding. Live QA reproduced the gap with Frigate on swarm05.
      The fix excludes Swarm tasks and one-off containers and avoids duplicating
      saved Projects. Observed rows allow inspection and offer Onboard Project.
- [x] Verified on disposable Docker Compose containers with two services and
      three replicas in total. Opening and saving the onboarding draft replaced
      the observed row with a saved Project and preserved all container IDs.
      Browser coverage checks the entry points and owner-scoped navigation.

## Projects terminology

- [ ] Use Projects across managed storage, repository imports, templates,
      backups, and container source actions. Verify the affected browser workflows.

## Repository import entry points

- [x] Stack and Project import use the shared page header and candidate table.
      Keep Repository and Branch side by side. Use the table search to match
      candidate names and paths, and apply selection to visible rows. The Project
      import acceptance check covers this on desktop and mobile in both themes.

- [x] Use the same Create menu, automatic repository discovery, and type-specific
      naming for stacks, services, and projects. Verify mixed repository candidates
      and import from the browser through to the saved editor for all three types.
      A mixed repository can declare a type with `stacks/<name>/`, `services/<name>/`,
      or `projects/<name>/`, followed by the Compose file or `compose/compose.yaml`.
      Legacy named directories are selected by the import entry point. A root Compose
      file can be a project or an independent service. Independent service review
      validates that the source defines exactly one service. Browser checks cover
      switching branches, empty results, retrying failed scans, and writing the
      selected revision to the intended resource without deploying. All 28 focused
      checks passed in desktop and mobile Chromium, along with the Git import and
      Swarm source Go tests.

- [x] Prefilter import candidates by resource type, Docker Compose v3 compatibility
      for stacks, and repository-local backing files. Backend fixtures verify
      flat and SwarmCD bundles, older versions, unsupported options, missing
      resources, and escaped paths. All 16 desktop and mobile browser checks
      passed for typed repository discovery and import.

- [x] Show New Stack, New Service, and New Project with concise Create from scratch
      and Import from repository entries. Use Import for row and batch actions and
      Select all for eligible rows across all three repository workflows. Desktop
      and mobile browser checks passed. QA on port 3017 verified the menu and
      selection controls against a real Git repository, including the stack and
      service reviews.

## Import lifecycle matrix

- [x] Verified one selected row, two individually selected rows, and Select all
      for stacks, standalone services, and Projects through the browser against
      a real Git fixture. All nine cases passed, producing 18 bundles. Unselected
      candidates were omitted and imports and saves left Docker unchanged.
      Verified edited Compose on disk or in the managed Git repository, then
      deployed through the UI and checked each workload's changed marker and
      file-backed config at runtime. Projects retained SOPS ciphertext in their
      bundles. The original QA daemon had no Project workspace mount, so Project
      deployment was rerun with a separate QA Docker host sharing that workspace.
      Removed the temporary workloads and bundles. Stack deletion needed a retry
      after the first request timed out waiting for tasks to stop.

## Shared file browser and code window audit

Source audit against Gitea main at `1ead0165e`. The checklist tracks the
shared workflows covered by this change. Additional coverage and provider
work are listed below.

- [x] **QA-FILE-01** Use the Managed Storage file browser for browsing,
      workspace navigation, backup restore selection, and build folder
      selection. Keep workspace-specific file operations available.
- [x] **QA-FILE-02** Add read-only repository browsing from the repository
      list and details. Preserve the one-time import workflow and its role
      checks.
- [x] **QA-FILE-03** Use the shared code window for Compose, raw Inspect,
      and supported file previews, with the browser pane present only when there is
      a collection of files to navigate.
- [x] **QA-FILE-04** Offer smart YAML and schema forms for Compose files
      and typed templates. Use the schema for the chosen target and carry
      the same draft across both views.
- [x] **QA-FILE-05** Bring password, secret, and config file contents into
      the same window. Preserve masking, SOPS, replacement, and permissions.

### File browsing and selection

| Surface and entry point                                                                                                           | Current implementation                                                                                                                                                                                                                                                     | Change required                                                                                                                                                                                                                                                                                                                                                                                         |
| --------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Managed Storage, store or bundle rows and folders                                                                                 | `FileBrowser` and `FileList`; opens allowed files using the saved source.                                                                                                                                                                                                  | Keep as the baseline. Preserve bundle identity, location, navigation, and exclusions for secrets, protected files, and symlinks.                                                                                                                                                                                                                                                                        |
| System, Volume, and Resource backup history → Browse files                                                                        | All three already use `backup-browser.svelte` and `FileBrowser`.                                                                                                                                                                                                           | Keep the shared page and component. Preserve recovery key handling, volume/host scope, and the selected resource backup revision. Directory browsing currently has no file-content opener.                                                                                                                                                                                                              |
| System Backups and volume details → Restore selected files                                                                        | Both use `BackupFilePicker` in dialogs.                                                                                                                                                                                                                                    | Move selection onto the backup browser page in an explicit restore mode. Preserve paged search, nested and partial selections, select-all behavior across pages, and the existing confirmation and restore destination. Keep Resources → Restore as copy tied to its revision.                                                                                                                          |
| Image Builds → choose context directory                                                                                           | `BuildFolderPicker` is a separate dialog using `FileTreeRow`.                                                                                                                                                                                                              | Use directory-only selection in the shared browser. Keep the selected workspace, build root, and the ability to choose the root itself. Return the path to the build draft.                                                                                                                                                                                                                             |
| Stack New/Edit/Onboard, standalone Service source, Project New/Edit, live Volume Files, Build workspace, Podman Quadlet workspace | `WorkspaceFileTreePanel` renders a separate tree next to an editor. Service source delegates to the Stack editor. Project Configs and Secrets tabs link into the Project workspace.                                                                                        | Move these onto the shared browser with workspace actions supported where permitted. Preserve pinned Compose and environment files, lazy folders, dirty buffers, create/upload/rename/move/delete/download, and restore where supported. Preserve the volume host and project deploy target separately from source paths.                                                                               |
| Git Repositories list and details, and Import from Repository from Stacks, Services, and Projects                                 | Repository entries link to details or the Compose candidate browser. Import uses a Compose-only scan and a candidate table. The repository files API already lists directory entries by branch, but there is no general browse page or file-content read API in this flow. | Add a read-only FileBrowser route from list and details with repository, branch/revision, and path in navigation. Add bounded, permission-checked content reads for previews. Keep import candidate selection, naming, SOPS review, and stack bulk onboarding as import actions. Show onboarding only for eligible import sources. Backup and managed-store roles keep links to their owning workflows. |
| Resource Backups → schedule destination and revision history                                                                      | Git backup setup uses `GitOpsSyncForm` with `FileBrowserDialog` for repo paths and a workspace tree for directory fields. History opens `BackupHistoryDialog` alongside the revision browse action.                                                                        | Move destination selection to the shared browser. Use the revision-aware backup page for file browsing and a shared read-only code view for diffs. Preserve write capability checks, branch, backup root, and conflict handling. Remove the superseded picker/history file surfaces after verifying callers.                                                                                            |
| Legacy generic file preview                                                                                                       | `file-preview.svelte` is a drawer using `CodeBlock`, exported by the browser barrel. No direct consumer found.                                                                                                                                                             | Remove the unused drawer export after checking callers. Open files through the shared page and code window.                                                                                                                                                                                                                                                                                             |

### Code window, viewers, and editors

Use `CodePanel` as the shared window. Pages such as Inspect can render that
window on its own. It supports a read-only editor today. Its Form toggle
currently requires YAML with Compose validation, and the available validation
modes are Compose, env, and none. Form support for other structured formats
requires a schema and validation for that format. Arbitrary text, passwords,
and opaque secret values use the same editor window with language detection
where applicable. A form for a structured secret must operate on the revealed
payload only.

| Surface and entry point                                                                                                                                    | Current implementation                                                                                                                                                                                                        | Change required                                                                                                                                                                                                                                                                                                                                     |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Raw Inspect for Containers, Images, Networks, Volumes, Swarm Services, Nodes, Configs, and Secrets                                                         | `RawInspect` renders JSON via `CodeBlock`, with masking, explicit reveal, and copy.                                                                                                                                           | Keep `RawInspect` responsible for the JSON and masking. Render it in `CodePanel` read-only, without a browser pane, save, or editing controls. Copy should reflect the visible masked/revealed state.                                                                                                                                               |
| Podman Pod → Inspect                                                                                                                                       | Separate `PodInspect` viewer.                                                                                                                                                                                                 | Use the same `RawInspect` and code window. Verify masking where inspect data contains sensitive environment entries.                                                                                                                                                                                                                                |
| Stack → Compose and Container → Compose                                                                                                                    | Already use `CodePanel` read-only, with Compose validation disabled. Stack may show saved, observed, and override sources.                                                                                                    | Use the matching Compose schema when the source is known, keep saved/observed/override distinctions, and hide the browser pane for single-document views. Keep all views read-only.                                                                                                                                                                 |
| Stack/Service bundle editing and Project Compose create/edit                                                                                               | The main source already uses `CodePanel` with Compose Form/YAML. Stack/service overrides and Project overrides and recognized include files also enable Compose validation. Other workspace files use file-specific behavior. | Preserve Form/YAML when moving these editors to the shared browser. Verify that recognized Compose entry files consistently receive Compose mode. Keep stack and service schema/context distinct from standalone Compose. Preserve schema-backed Add Field, editor preference, save/discard, service scoping, and deploy as a separate action.      |
| Templates → create/edit/default and published preview                                                                                                      | Authoring uses `TemplateEditorWorkspace` or `ComposeTemplateEditor`; remote preview renders `CodeBlock`.                                                                                                                      | Give Compose templates the same Form/YAML contract using the template type, and move document previews onto read-only `CodePanel`. Keep environment content separate from Compose.                                                                                                                                                                  |
| Stack/Service bundle Secrets and Configs; Project Secrets and Configs; Swarm Config/Secret list and details                                                | Bundle and Project paths use `StackSecretEditor` and `CodePanel`. Swarm details have a separate content layout, and standalone creation uses `SwarmKvFormDialog` (config code panel, secret textarea).                        | Use the shared code window for file contents and a single protected-content treatment. Route row and detail edits to the same editor. Preserve SOPS masking, reveal and replacement, observed config readability, and the unavailable state for an observed secret Docker cannot read. Keep ordinary sign-in and credential input fields as inputs. |
| Volume Files, build workspace, Quadlets, Podman Kube YAML, and Trivy config editors                                                                        | Mostly `CodePanel`; Trivy uses `CodeEditor` directly. Several accept arbitrary file contents or use validation mode none.                                                                                                     | Use the shared window, and supply format-specific schemas where supported. Use language-aware code for arbitrary files and formats with no confirmed schema. Preserve read-only and writable states, exact bytes, and format-specific actions.                                                                                                      |
| Event detail metadata, structured log JSON and attributes, diagnostic profiles, upgrade job output, Podman overview, health-check and agent command blocks | Mix of `CodeBlock` and inline preformatted text.                                                                                                                                                                              | Bring full document or expanded structured payloads into the shared read-only window. Keep compact inline command snippets and streaming logs as contextual components. Keep the dashboard and cluster drawer workflow review tracked separately. Cluster spec editing in that review should use its Docker API schema and the same window.         |

### Acceptance checks to write before implementation

- Run populated Chromium routes at desktop and mobile widths. Enter through
  the actual row menu, details action, or link. Check file navigation,
  back/forward, empty and permission-denied states, and the matching target.
- Exercise all three backup browsers with realistic archives or trees. Check
  restore selection across multiple pages, cancel and return, individual
  paths and directories, exact submitted restore scope, and Resource restore
  from an older revision. Verify the build folder selection keeps its draft.
- Browse a repository with nested files, a branch change, a pinned revision,
  non-text files, and a protected path. Check the repo roles and permissions,
  then run each existing import path and verify the intended source bundle.
- Edit matching Stack, Service, and Project fixtures in YAML and Form. Switch
  both ways, make an override or scoped change, discard and save, and verify
  the stored result. Include templates and recognized schema-backed configs.
- Visit raw Inspect and Compose views directly and via tabs. Confirm
  highlighting, no file browser on single-document views, no mutation
  controls, and masked copy. Exercise config contents and SOPS reveal, hide,
  replacement, and save both with and without the appropriate key.

### Implementation and QA evidence

The shared browser now drives System and Volume restore selection, the
build context picker, repository file browsing and selection, and
directory navigation in editable workspaces. Workspaces keep their
virtualized tree and authoring actions. Resource backup revisions use the
shared browser for text previews and the shared code window for diffs.

Repositories and Resource backups read bounded text from Git objects at
the selected revision. The repository service tests cover a branch moving
past the pinned revision, invalid revisions, symlinks, oversized and
binary files, and protected environment paths. Resource backup tests
cover old and current contents and reject traversal outside the backup
directory. The browser preview does not decrypt repository contents.

Swarm and Podman raw Inspect use the read-only code window with masking.
Compose viewers and typed templates use the target's Compose mode. Swarm
config and secret creation uses a page with the same code window. The
secret editor keeps values hidden until the user reveals or enters one.

The baseline checks reproduced missing repository browsing, separate
restore and build pickers, missing Form mode in template authoring, and
the previous Inspect and backup revision viewers. The focused verification
passed 22 Chromium cases across desktop and mobile, including protected
secret reveal, hide, replacement and saving, backup previews, exact
restore selections, and creation of Swarm configs and secrets.

The final desktop and mobile Chromium regression run passed 258 cases.
Two tests were skipped by their existing conditions. This includes
repository import, Managed Storage, backup browse and restore, Compose
and template editing, raw Inspect, and config and secret workflows.
The Git repository, GitOps and Git utility Go test packages passed.

Open follow-up:

- [ ] System and Volume archive providers list paths and can restore
      selected entries. Add single-file content reads to enable previews
      for these two providers. Resource backups already preview Git files.
- [ ] Form mode currently covers Compose documents and templates. Add
      format-specific schemas for non-Compose editors that should offer
      forms, including structured Trivy and Podman inputs. Opaque secret
      values and arbitrary files use the shared code window.
- [ ] Exercise real archive providers, live Git hosting, and the
      rarely used Git backup path and workspace mutation entry points in
      an isolated deployment. Browser conformance uses isolated API
      fixtures. Git service tests exercise real Git objects and revisions.

### Populated preview follow-up

- [x] **QA-FILE-06** Stack Compose shows YAML in the read-only code viewer without a Form switcher.
- [x] **QA-FILE-07** Managed Storage, repository browsing, and backup browsing use the editor's file tree and code pane in read-only mode. Selecting a Managed Storage file keeps the user in Managed Storage, including standalone service bundles.
- [x] **QA-FILE-08** Templates open a workspace at the root with `compose.yaml` and `.env` available for editing.
- [x] **QA-FILE-09** Config and secret Edit opens the resource content editor without the workspace tree.

The baseline checks reproduced each of the four follow-up findings on
desktop and mobile. The browser routes now render the workspace tree
used by editors. Managed Storage keeps the selected location, bundle,
folder, and file in its URL. Stack Compose and Inspect use the same
read-only document presentation. Focused config and secret editors
preserve the resource's content and save permissions.

The follow-up frontend runs on port 3015 against the existing isolated
port 3014 backend and its fixtures. The two previews share QA data.

On the populated follow-up preview, 26 desktop and mobile smoke checks
passed. Four additional browser checks verified that Swarm config and
secret Edit opened a focused editor. Real System and Volume restore
requests each selected one path from two edited fixtures. Direct
filesystem and volume checks confirmed the selected files reverted and
the unselected files kept their edits.

### System and Volume archived file previews

- [x] Preview individual System and Volume backup files in the shared read-only editor used for Resource backups. Verify snapshot bytes, nested file navigation, permissions, and the separate restore picker.
- [x] Return to the Managed Storage inventory from the header Back button at every browse depth. Verify that file and folder navigation stay within Managed Storage.

The new desktop and mobile acceptance checks reproduced all three failures in the existing QA build.

The updated build passed 64 backup and repository acceptance checks. The populated QA preview verified desktop and mobile reads from System and Volume snapshots and a Resource backup revision, selection in both restore pickers, and return to the Managed Storage inventory from Services and Stacks. Provider checks confirmed preserved file bytes and rejected traversal. Legacy tar member selection and text limits were covered by Go tests.

### Stack Tasks linked text

- [x] Use the shared resource link color on Stack Tasks. Desktop and mobile
      accessibility checks reproduced low contrast in light mode and pass
      with the shared link style in both light and dark mode.

## Swarm node labels

- [x] Move node labels from Engine to a dedicated Labels tab. Edit labels in the
      node row links to that tab in the same manager scope. Desktop and mobile
      checks covered read-only access and label editing. The QA preview added,
      edited, and removed a temporary label on the isolated Swarm node.

### Multi-stack import review design

- [x] Approved the import preview with the compact resource-detail title, resource icon, shared counters, and labeled back links. Stack and Project previews use the same Select and Review page, with fixture data and simulated actions.

- [x] The real shared import review opens from the Stack and Project candidate tables. Before implementation, both acceptance checks failed because the Review step was missing. In isolated QA, imported one Stack and one Project with two secrets encrypted to different age keys. Both showed two amber items, then one amber item after the first key, then green after the second. Both saved encrypted bundles without changing running workloads.

### Stack and Project deployment management

- [x] Align Stack and Project list and Overview source labels, replica/container
      counts, identity status, and last-updated display. Remove the Stack deployment
      owner column, which always returned Unknown.
- [x] Show saved Compose on the shared Deploy layout. Configure a Stack rule
      through the Deploy tab or Configuration → Continuous Deployment. Replace the
      old Stack Overview dialog. Exercise add, edit, pause/resume, remove, manual
      deploy, timer execution, and last-run results.
- [x] Show and change a stopped Project's deploy host through the Deploy tab.
      Exercise the running-state guard, destination conflicts, and manual deployment
      on the saved host.

Baseline Chromium run failed all four deployment-management checks for the
expected missing tabs, page, and source labels. Real runtime QA is separate
from the browser contract fixtures.

QA used a Docker Swarm manager and a second Docker host connected through the
agent tunnel. The Stack Deploy tab started one replica from the saved bundle.
The one-minute rule ran and reported success. Editing the interval to two
hours, pausing, resuming, and removing used the shared row actions. The
running service stayed in place after removal. QA caught and fixed the agent
command allowlist and the optional policy response field on writes.

Project Deploy started on the original host. A running Project could not
change hosts. With the Project stopped, the host change saved encrypted backing
files on the new host and left both hosts stopped until the explicit deploy.
The new deploy started only on the selected host. A destination name collision
preserved both saved sources and restored the original record to the active list.
The original stopped source remains archived after a successful transfer.

### Live QA follow-up for Projects and Stack deployment

- [x] Removed selection, bulk actions, and Update Projects from the Projects
      inventory. Desktop and mobile browser checks verified that the saved
      Project menu retains its lifecycle actions and Deploy saved source
      targets that Project. Discovered Projects still offer Onboard Project.
- [x] Added the standard gap between the Continuous Deployment rule and
      Compose. Browser checks covered saved Stacks with and without a rule.
- [x] Reproduced Loading saved source getting stuck on client navigation
      between Stacks. Saved source now follows the selected Stack and host
      and a stalled request has a timeout. Returning from rule configuration
      preserves the Deploy tab. Browser checks covered direct navigation,
      returning from rule configuration, and recovering after a storage error.
- [x] Renamed Shared inputs to Reusable values. The shared component explains
      updating saved bundles, local overrides, and the recovery copies kept
      for external Swarm configs and secrets. Verified in the compiled QA
      browser suite. The same component and label are used for saved
      standalone Swarm Services.

- [x] Added Force update to the Service list, the Stack Services tab, and
      Service details. Desktop and mobile tests confirmed cancellation, scoped
      requests, and read-only behavior. An isolated Swarm test confirmed task
      replacement with the same current Service spec apart from the force
      counter, and an identical saved bundle.

- [x] Removed selection, bulk controls, and Update Containers from the
      Containers page. The shared Project Containers table uses the same
      selection-free behavior. Desktop and mobile checks retained resource
      and action menus.
- [x] Added Update image for a managed running Service and Update images for
      a managed running Stack. In isolated Swarm QA, a registry tag was moved
      twice. The Service action updated only its own image digest. The Stack
      action updated two Services and preserved an explicit digest pin. Other
      deployment fields and pending saved edits were unchanged. Updating the
      same digest again did not change any Service version.
- [x] Retired Arcane's tag advancement from Container and Project checks and
      updates. Existing tags stay in place. Go regression checks cover manual
      updates, scheduled work, and stale tag-update records. In isolated QA,
      an existing tag-strategy label and an available higher tag left the
      Project on its current tag. The Container update and Project redeploy
      each pulled a new digest under the current tag and left Compose intact.

The UI fixes were also verified against an isolated Swarm on the QA preview.
These items are outside the cf.135 SOPS import release.

### Resource action menus

- [x] **Replace the Details submenu with More Views.** View Details opens
      Overview. More Views groups destinations for the current resource.
      Related Resources groups linked resources and owners. Browser checks
      verify direct navigation, hidden links, empty submenus, and the image
      Release Notes action. The compiled QA preview verified Overview and a
      submenu destination on Stacks, Services, Projects, Containers, Nodes,
      and Images.
- [x] **Use title case consistently in English action menus.** Acceptance
      checks cover the shared groups and actions on Stacks, Services, Nodes,
      repositories, and backups. The compiled QA preview also verified Edit
      Labels on the Node row.

### Live QA on cf.136

These reports are tracked separately from the shared menu release. Screens and
failure causes are unverified unless noted. The live Swarm and agent request
logs were inspected without changing deployments.

- [ ] **Stack import or reconciliation of `hirewire` reported a conflict.**
      The error detail was “disable continuous deployment before replacing the
      saved bundle.” The operator recalls a Stack list and was later able to
      deploy the Stack. Live agent logs show two reconcile requests returned
      409 and three separate deploy requests returned 200. The source checks
      for an enabled rule just before replacing the saved bundle. Identify
      the UI entry point and offer a way to resolve the conflict there.
- [x] **Stack Deploy rule summary and removal.** Show Status, Interval, and
      Resolve image as separate fields. Use the same status colors as
      Continuous Deployment and its existing removal confirmation. In QA,
      removing a disposable rule preserved the saved source and did not
      create any Docker services.
- [ ] **Continuous Deployment rule inventory scopes to the selected host.**
      Show all Stack rules for the cluster, regardless of the selected host.
      Treat a host as a visible attribute only for a genuinely host-specific
      rule. The current page requests one manager, and the backend queries
      that environment’s policy entries. Verify the inventory when switching
      between managers in one Swarm.
- [ ] **New Stack editor reports a supported-value error for an environment
      interpolation.** Resolve values against the supplied `.env` as it
      changes, then validate the resolved type in both editors. Verify valid
      typed values, invalid resolved values, and unresolved references.
- [x] **Managed Storage missed saved Stacks held by an agent.** Read-only
      inspection found the reported bundles on swarm01. The manager answered
      the inventory from its own filesystem and the UI read only one manager
      per Swarm. In QA, the inventory now reaches the agents, combines matching
      storage locations, and opens a bundle through the agent that listed it.
      Verified on desktop and mobile with one empty inventory and a second
      populated inventory, and against two agents on the isolated QA Swarm.
- [x] **Stack deployment failures now return actionable validation errors.**
      Replayed the structure of both live bundles in QA. The
      `hello-world-web` service resolves its network key to
      `traefik-public`, while Compose declares `traefik_public`.
      `homepage` has a legacy root Compose with file-backed config
      references that leave the bundle and files that are absent. Both QA
      cases returned a clear 400 response with shared secret inputs redacted
      and created no services. The Stack Deploy page displayed both causes.
      Corrected synthetic bundles both deployed at 1/1 and the config-backed
      service had its config attached.
- [ ] **Repair the two saved production bundles before redeploying.** Keep
      `hello-world-web`'s service network key consistent with the
      Compose declaration and put the physical overlay name in the network's
      `name`. For `homepage`, restore the config files to its bundle and
      set the references relative to the saved Compose. The live inspection
      was read-only.
- [x] **Events refresh and Pause/Resume.** Choose a refresh interval, pause
      manually or by opening an event, and resume to fetch pending events.
      Browser acceptance checks verified this on desktop and mobile in both
      themes, using a populated event list and events that arrive while paused.
      A connected, populated QA preview also confirmed requests stop while an
      event is open and resume when requested.

### Manager-owned managed sources

Release candidate cf.141 includes manager-owned Swarm source storage and Resource backup routing.

- [ ] Save and edit each bundle through the HiveMind control plane and read it through either agent in the same Swarm. Keep independent clusters isolated. Managed storage and resource lists show the same saved revision.
- [ ] Protect and reveal bundle secrets using the control-plane keyring. The agent receives only the data needed to apply a given deployment. Verify config edits and secret replacements persist without changing the running resource until deployment.
- [ ] Keep deployment rules, execution results and saved-source scheduling on the control plane. Confirm agent selection can change, both Git and filesystem timers read the saved revision, and deleting a rule cancels the schedule.
- [ ] Keep Project execution and host-local files on the deploy target while saving the authoritative bundle centrally. Confirm volume browsing, logs, shell and inspect still use the selected node.
- [ ] Reset live test bundles and optional deployment rules and keys only after mapping storage roots and distinguishing them from running Project files. Verify running Docker resources and the SwarmCD import repository are unchanged.

**QA evidence for manager-owned Swarm storage**

- The first two-agent check failed on the original build with a 404 reading a
  stack through the second agent. The manager-owned implementation created,
  saved, revealed and deployed the same bundle through either agent. QA verified
  that the manager alone held the test age key. The one-minute rule reapplied
  the updated saved source with both filesystem and Git storage.
- The storage checks compare the Compose and config bytes on disk and, in Git
  mode, in the managed repository's branch. They compare the actual SOPS
  ciphertext and verify that the bundle directory is absent from both agents.
- [x] Resource backups of manager-owned Swarm bundles use the manager's
      registered Git destination, saved bundle, run, and history. The previous
      route returned 404 before writing to the destination. The current
      acceptance check passed against a socket-free manager with two enrolled
      agents, once using filesystem storage and once using Git-backed storage.
      Both backup runs compared Compose, config bytes, and SOPS ciphertext in
      the destination with the saved bundle. The one-minute deploy rule also
      applied an edit from both stores.
- [x] System Git backup and restore shipped in cf.140. The manager writes an
      encrypted SQLite archive to the registered Git destination.
- [ ] Move canonical Project bundles off deployment agents while retaining
      host-local staging. Verify restored bundles, backups, and host-local actions
      before merge.
- [x] Keep saved Swarm source available when deployment agents are offline.
      The manager persisted the cluster identity it verified through both
      agents. With both agents stopped, QA restarted the manager and read the
      same saved Compose through both entries. An attempted deployment
      returned an agent-unavailable error and created no service.
- [x] Gate deployment on a named prerequisite with a Docker health check.
      The isolated QA manager left the prior service revision running while
      its prerequisite was missing or unhealthy. The timer applied the saved
      revision once the prerequisite became healthy.
- The live reset moved nine confirmed test stack bundles out of the active
  source directories and removed four timed deployment rules. The paths on
  `swarm01` and `swarm05` were agent-local. The manager's configured storage
  Git checkout contained only a tracked README. Its SwarmCD import repository
  HEAD was unchanged. SOPS key records were retained. The `bookstack_komga`
  service version advanced during the first observation window while the
  separate `bookstack` rule was still configured on `swarm05`. The second
  reset check confirmed all 141 service versions and all config and secret IDs
  were unchanged.

Run `tests/spec/swarm-ownership.spec.ts` against the isolated two-agent
control plane. Set `HIVEMIND_QA_SWARM_FIRST` and `HIVEMIND_QA_SWARM_SECOND` to
the enrolled agent IDs, and set `HIVEMIND_QA_STORAGE_DIRECTORY` to the mounted
manager checkout or filesystem directory. Set `HIVEMIND_QA_STORAGE_REPOSITORY`
to the disposable Git remote's bare directory for Git assertions. Provide both
agent roots in `HIVEMIND_QA_AGENT_SOURCE_DIRECTORIES`, a disposable
`HIVEMIND_QA_AGE_IDENTITY`, and `HIVEMIND_QA_TEST_TIMER=1` to cover placement,
ciphertext, and the timer. To exercise backup writes, provide an independent
registered backup repository ID and bare directory in
`HIVEMIND_QA_BACKUP_REPOSITORY_ID` and `HIVEMIND_QA_BACKUP_REPOSITORY`.
For System backup checks, supply the disposable
`HIVEMIND_QA_SYSTEM_RECOVERY_KEY` and, for local snapshots, the actual
`HIVEMIND_QA_SYSTEM_FILESYSTEM_REPOSITORY`. The Resource backup and timer
checks can run together.

### Discovered stack review

- [x] Use the shared import review for discovered secrets. Verify select-all,
      a mixed selection, a supplied replacement, and the saved Compose and files.
- [x] Use unambiguous Docker network names in observed Compose and preserve
      aliases. Report referenced networks that cannot be resolved safely.
- [x] Save in the isolated QA Swarm and compare the running service and task
      before and after the save.

The acceptance checks failed on the old review and Docker network IDs before
implementation. In the isolated QA Swarm, onboarding resolved the overlay
name and preserved its alias, kept two Docker secrets as external references,
and saved a third as SOPS ciphertext. The browser sent a source-save request.
The running service version, network and secret attachments, and task ID
matched before and after the save.

### Template authoring and read-only views

- [x] Scope the shared template list and New Template button to Stacks and
      Projects. Retire Manage Registries and remove Service templates from the
      authoring flows and the template API. Preserve existing stored records.
- [x] Show metadata and read-only files together. Use a separate editor and
      verify that Save refreshes the details and Cancel discards changes.
- [x] Open the matching creation flow from Deploy from Template and deploy
      a disposable Stack and Project in QA. Verify Docker uses the edited
      template value in both workloads.
- [x] Keep Form available in writable Compose editors. Hide it in read-only
      Compose, Inspect, and discovered-stack review.

The acceptance checks exposed the old registry and read-only Form controls
before implementation. The isolated QA preview confirmed both deployments.
Project deployment used the connected QA host selected in the editor.

### Service and Container creation shortcuts

- [x] Remove New Service and Create Container from the resource lists.
      Keep Stack and Project creation and retain operational actions,
      including Service scale and force update and Container start, stop,
      and restart.

The acceptance checks reached Service scale and Container restart on the
previous build, then failed because both creation shortcuts were visible.
The shared Service source editor also serves saved bundles, onboarding,
and backup restore.

All 24 targeted desktop and mobile browser checks passed after the change.
The QA Swarm verified Service scale and force update and Container start,
stop, and restart using disposable resources. Both resources were cleaned up.

- [x] Verify row actions on a node-scoped Containers list with multiple
      nodes visible. The table now checks that rows belong to the linked
      node. The desktop and mobile acceptance checks verify the restart
      request targets that node. The isolated QA Swarm confirmed Restart
      on the list and Stop and Start from Container details.

### Inventory refresh and navigation

- [x] Remove header Refresh from Containers, Services, Stacks, Networks,
      and Volumes. QA opened all five lists before creating disposable
      resources with Docker and confirmed they appeared without reloading.
      List Retry controls and the separate Check Updates action remain
      available. Pages without verified automatic coverage retain Refresh.
- [x] Assign shortcuts to main desktop destinations, including Swarm links.
      Existing bindings remain available. Desktop acceptance verifies the
      Stacks and Services tooltips and follows their shortcuts to the
      matching pages.
- [x] Pin Dashboard, Stacks, Services, Projects, and Containers in the mobile
      dock. Keep one Menu button and use the same visibility rules as the
      sidebar. Acceptance verifies the dock at 320 pixels for fresh browsers
      and browsers with the previous default stored locally.

### Shared node-loading warnings

- [x] Use one warning component for node-loading failures in resource tables
      and other existing surfaces. Emphasize node names, group disconnected
      agents under a single sentence, and retain specific causes for other
      failures. Keep Retry where the page already supports it.

The Task list acceptance check reproduced the old unformatted warning with
two disconnected nodes and a separate timeout before implementation.

The desktop and mobile checks passed in both themes. They confirmed the
separate timeout reason, visible task data, and dismissal after Retry.
The populated QA preview verified a disconnected agent on Tasks, Services,
and Stacks.

### Error feedback audit

- [x] Give failed operations a named subject and place actionable diagnostic
      text below it. Share rendering between API error toasts, page errors,
      and repeated request-failure banners. Keep existing recovery actions.
- [x] Use the request-failure banner for repeated load failures in resource
      tables, repository browsing and import, backup browsing, Security,
      Stack deployment rules, and Cluster keys. Keep inline field feedback
      and informational notices in their original contexts.

The baseline browser checks showed an unnamed Container action failure,
a generic resource error, and raw repository diagnostics without inline
retry. The new checks passed in both themes on desktop and mobile and
verified that a successful retry clears the banner.

## Project and Stack action follow-up

- [x] **Pruning now explains removed and retained versions.** The report
      lists generated configs and secrets and distinguishes current service
      references, rollback specs, Swarm task history, and an in-use refusal
      from Docker. In the isolated QA Swarm, pruning removed an unreferenced
      config and preserved both the active config and the previous spec's
      config. A Docker rollback then used the retained version.
- [x] **Use Template should open a new editable draft.** The Stack and Project
      editors open the same scoped template picker and preserve the destination.
      Selecting a template opens it in the corresponding new-resource editor.
      Desktop and mobile acceptance checked both types. A real QA Stack
      template opened in the YAML workspace and accepted a draft edit without
      a write or deploy.
- [x] **Stack and Project lifecycle menus disagree across list and details.**
      Project list and details share lifecycle action definitions. Discoveries
      offer onboarding and omit deployment actions. Saved stopped workloads
      offer Deploy Saved Source. Running saved workloads also offer Down and
      Pull & Redeploy. The Stack list now exposes the same managed-file prune
      action as details. Verified with desktop and mobile browser fixtures.
- [x] **Service Rollback is consistent across list, Stack Services,
      and details.** All three use the same managed-source, permission, and
      Docker previous-spec checks and the same confirmation action. The API
      checks the previous spec again when applying rollback.
- [x] **Paused Container actions match across list and details.** Both
      expose Unpause and Kill according to permissions and hide Start, Stop,
      and Restart while paused. QA also used Unpause on a disposable
      container and confirmed it resumed.

The targeted desktop and mobile suite passed all 20 checks. Swarm Go tests
and the frontend check passed. Disposable QA resources were removed.

## Project editor routing

- [x] **Edit Project only added a Compose tab until reload.** Project edit
      links now open a dedicated route using the shared Stack editor header,
      workspace split, and code editor. Back returns to the starting view.
      Old Compose-tab URLs redirect to the editor and Deploy still shows the
      read-only saved source. The desktop and mobile QA suites passed 73 checks
      with 3 skips. In the isolated Swarm a disposable running Project opened
      directly, saved a source edit without replacing its container, and returned
      to Deploy. The disposable Project was removed.

### System backup release retest

- [x] Run the System backup workflow against a socket-free QA control plane
      using a private Git destination. Verify the pinned Git revision adds
      one compressed, encrypted database archive under `system/` and
      leaves the existing repository contents intact.
- [x] Reject an incorrect recovery key. Accept the correct key and stage
      the restore while the current settings remain in use. Restart the
      disposable manager, confirm the previous settings and pinned backup
      history are recovered, and verify the previous database is retained.
