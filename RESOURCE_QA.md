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
