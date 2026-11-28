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
