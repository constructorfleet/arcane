<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import ComposeFileEditorPanel from '#lib/components/compose-file-editor-panel.svelte';
	import ComposeSourceHeader from '#lib/components/compose-source-header.svelte';
	import { ComposeEditorSplit } from '#lib/components/compose/index.js';
	import SaveAsTemplate from '#lib/components/dialogs/save-as-template.svelte';
	import EditorTabStrip from '#lib/components/editor-tab-strip.svelte';
	import EnvironmentDestinationSelect from '#lib/components/form/environment-destination-select.svelte';
	import ProjectDirectorySelect from '#lib/components/form/project-directory-select.svelte';
	import IconImage from '#lib/components/icon-image.svelte';
	import ProjectTagEditor from '#lib/components/project-tag-editor.svelte';
	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { WorkspaceDraftState } from '#lib/components/workspace-editor/workspace-draft-state.svelte.js';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { useEnvironmentSettings } from '#lib/hooks/use-environment-settings.svelte.js';
	import { CreateFileIcon, ProjectsIcon, TrashIcon } from '#lib/icons/index.js';
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectDirectoriesQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import type { ProjectTag } from '#lib/types/project.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import {
		composeTreeSplitProps,
		createComposeEditorSchema,
		extractComposeYamlName,
		resolveProjectEditorLayout,
		submitComposeResourceForm,
		templateNameSlug,
		type ProjectEditorLayoutMode
	} from '#lib/utils/compose-flow.js';
	import { destinationEnvironmentId, environmentName } from '#lib/utils/environments.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { contextualResourceHref, previousResourcePath } from '#lib/utils/resource-parent.js';
	import { preventDefault, createForm } from '#lib/utils/settings.svelte.js';
	import {
		getTemplateEditorValidationState,
		hasTemplateEditorErrors,
		validateTemplateEditorForm
	} from '#lib/utils/template-editor.js';
	import { globalVariablesToMap, templateLoadNotices } from '#lib/utils/template-load.js';
	import { decodeTemplateWorkspace, encodeTemplateFile, reusableComposeSource } from '#lib/utils/typed-template.js';
	import {
		planWorkspaceFileMove,
		workspaceFileBasename,
		workspaceFileLanguage,
		workspaceReadOnlyMessage
	} from '#lib/utils/workspace-files.js';

	import EditableName from '../components/editable-name.svelte';
	import {
		planProjectWorkspaceFileCreate,
		planProjectWorkspaceFileRename,
		validateProjectWorkspaceFileName
	} from '../components/project-workspace-utils';
	import { fetchProjectTags } from '../projects-table.helpers';

	let { data } = $props();
	const queryClient = useQueryClient();

	let pickedEnvironmentId = $state('');
	let pickedDirectory = $state('');
	// Converted containers default the destination to their environment.
	const environmentId = $derived(
		data.sourceEnvironmentId ||
			destinationEnvironmentId(pickedEnvironmentId || page.url.searchParams.get('env') || '', 'projects:create')
	);
	const currentEnvId = $derived(environmentId);
	const backHref = $derived(previousResourcePath((page.shallow?.url ?? page.url).href, '/projects'));
	const canCreateProject = $derived(hasPermission('projects:create', currentEnvId));
	const sourceContainerIds = $derived(data.sourceContainerIds ?? []);
	// Files are uploaded to the destination, so its limit applies.
	const destinationSettings = useEnvironmentSettings(() => currentEnvId);
	const projectWorkspaceMaxFileSizeMb = $derived(destinationSettings.current?.values.projectWorkspaceMaxFileSizeMb ?? 10);

	const ui = $state({
		saving: false
	});

	const formSchema = createComposeEditorSchema(m.compose_project_name_required());

	function initialProjectName(): string {
		if (data.selectedTemplate) return templateNameSlug(data.selectedTemplate.name);
		if (data.sourceContainerName) return templateNameSlug(data.sourceContainerName);
		return '';
	}

	// Initial form values intentionally come from the page load data once.
	// svelte-ignore state_referenced_locally
	const formData = {
		name: initialProjectName(),
		composeContent: data.defaultTemplate || '',
		envContent: data.envTemplate || ''
	};

	const form = createForm<typeof formSchema>(formSchema, formData, { preserveWhitespace: ['composeContent', 'envContent'] });
	let inputs = $derived(form.inputs);

	let composeOpen = $state(true);
	let envOpen = $state(false);
	let envRequested = $state(formData.envContent.length > 0);
	let overrideContent = $state(untrack(() => data.selectedTemplate?.bundle?.overrideContent ?? ''));
	let overrideOpen = $state(true);
	const hasOverride = $derived(!!data.selectedTemplate?.bundle?.overrideContent);
	let layoutMode = $state<ProjectEditorLayoutMode>(resolveProjectEditorLayout('tree'));
	let treePaneWidth = $state<number | null>(null);
	const workspaceDraft = new WorkspaceDraftState({
		...untrack(() => decodeTemplateWorkspace(data.selectedTemplate?.bundle)),
		fallbackTab: 'compose',
		initialOpenTabs: ['compose'],
		initialSelection: 'compose',
		isFixedTab: (key) => key === 'compose' || key === 'env' || key === 'override',
		isTabAvailable: (key) => key !== 'env' || envRequested,
		planCreate: planProjectWorkspaceFileCreate,
		planRename: planProjectWorkspaceFileRename,
		planMove: planWorkspaceFileMove
	});
	let newProjectTags = $state<ProjectTag[]>([]);
	const projectDirectories = createQuery(() => projectDirectoriesQuery(currentEnvId, 'projects'));
	const projectTagsQuery = createQuery(() => ({
		queryKey: queryKeys.projects.tags(currentEnvId),
		queryFn: () => fetchProjectTags([{ id: currentEnvId, name: environmentName(currentEnvId) }])
	}));
	const availableProjectTags = $derived(projectTagsQuery.data?.tags ?? []);
	const validation = $state({
		composeHasErrors: false,
		envHasErrors: false,
		composeValidationReady: false,
		envValidationReady: false
	});

	const globalVariableMap = $derived(globalVariablesToMap(data.globalVariables));
	const canUseTemplates = $derived(data.templatePermissions.canListTemplates && data.templatePermissions.canReadTemplates);
	const loadNotices = $derived(templateLoadNotices(data));
	const newProjectWorkspaceEntries = $derived(workspaceDraft.entries);
	const newProjectWorkspaceLeadingRows = $derived([
		{ key: 'compose', label: 'compose.yaml', iconClass: 'text-info', locked: true },
		...(hasOverride ? [{ key: 'override', label: 'compose.override.yaml', iconClass: 'text-info', locked: true }] : []),
		...(envRequested
			? [
					{
						key: 'env',
						label: '.env',
						iconClass: 'text-success',
						menuItems: [{ id: 'remove', label: m.common_delete(), icon: TrashIcon, destructive: true, onSelect: handleRemoveEnv }]
					}
				]
			: [])
	]);
	const newProjectWorkspaceRootMenuItems = $derived(
		envRequested ? [] : [{ id: 'add-env', label: m.add_env_file(), icon: CreateFileIcon, onSelect: handleAddEnv }]
	);
	let treeOutlineOpen = $state(false);
	let treeDiffOpen = $state(false);
	let treeCommandPaletteOpen = $state(false);
	const openTabs = $derived(workspaceDraft.validOpenTabs);
	const activeProjectTab = $derived(workspaceDraft.activeTab);
	const fixedTabNames: Record<string, string> = {
		compose: 'compose.yaml',
		override: 'compose.override.yaml',
		env: '.env'
	};
	const fixedTabIconClass: Record<string, string> = {
		compose: 'text-info',
		override: 'text-info',
		env: 'text-success'
	};
	const projectTabs = $derived(
		openTabs.map((key) => ({
			key,
			label: fixedTabNames[key] ?? workspaceFileBasename(key.slice(5)),
			title: fixedTabNames[key] ?? key.slice(5),
			iconClass: fixedTabIconClass[key] ?? 'text-muted-foreground',
			pending: false
		}))
	);

	const validationState = $derived(
		getTemplateEditorValidationState(
			validation.composeValidationReady,
			!envRequested || validation.envValidationReady || inputs.envContent.value === formData.envContent,
			validation.composeHasErrors,
			envRequested && validation.envHasErrors
		)
	);
	let hasEditorErrors = $derived(hasTemplateEditorErrors(validationState));
	const codeEditorContext = $derived({
		envContent: inputs.envContent.value,
		composeContents: [inputs.composeContent.value, overrideContent].filter((value) => value.length > 0),
		globalVariables: globalVariableMap
	});

	let nameInputRef = $state<HTMLInputElement | null>(null);

	const composeYamlName = $derived(extractComposeYamlName(inputs.composeContent.value));
	// The compose file's top-level `name:` is authoritative; surface it as the
	// effective name without writing to form state reactively.
	const effectiveName = $derived(composeYamlName ?? inputs.name.value);

	async function getTemplateSource() {
		const files = await Promise.all(
			workspaceDraft
				.toDrafts()
				.filter((file) => !file.isDirectory)
				.map(async (file) => ({
					relativePath: file.relativePath,
					content: encodeTemplateFile(
						file.file ? new Uint8Array(await file.file.arrayBuffer()) : new TextEncoder().encode(file.content ?? '')
					)
				}))
		);
		return {
			content: reusableComposeSource(inputs.composeContent.value),
			envContent: inputs.envContent.value,
			bundle: files.length || overrideContent ? { files, overrideContent: reusableComposeSource(overrideContent) } : undefined
		};
	}

	async function handleSubmit() {
		// Sync the authoritative compose name into form state at submit time so
		// validation and the create payload use it (event-time write, not an effect).
		if (composeYamlName) form.setValue('name', composeYamlName);
		const destination = environmentId;
		const directory = (projectDirectories.data ?? []).some(
			(candidate) => candidate.enabled && candidate.containerPath === pickedDirectory
		)
			? pickedDirectory
			: '';
		await submitComposeResourceForm({
			validate: () => (sourceContainerIds.length ? form.validate() : validateTemplateEditorForm(validationState, form.validate)),
			setLoading: (value) => (ui.saving = value),
			submit: ({ name, composeContent, envContent }) =>
				projectService.createProject(
					name,
					composeContent,
					envContent,
					workspaceDraft.toDrafts(),
					newProjectTags,
					destination,
					directory,
					overrideContent
				),
			failureMessage: (name) => m.common_create_failed({ resource: `${m.resource_project()} "${name}"` }),
			onSuccess: async (project, { name }) => {
				toast.success(
					m.common_create_success({ resource: `${m.resource_project()} "${name}"` }),
					activityToastOptions(extractActivityId(project))
				);
				const href = resolve(
					sourceContainerIds.length
						? `/(app)/projects/[projectId]/edit?env=${encodeURIComponent(destination)}`
						: `/(app)/projects/[projectId]?env=${encodeURIComponent(destination)}`,
					{ projectId: project.id }
				);
				if (!sourceContainerIds.length) {
					await goto(href, { refreshAll: true });
					return;
				}
				await Promise.all([
					queryClient.invalidateQueries({ queryKey: queryKeys.containers.all }),
					queryClient.invalidateQueries({ queryKey: queryKeys.projects.all, refetchType: 'none' }),
					...sourceContainerIds.map((id) =>
						queryClient.invalidateQueries({ queryKey: queryKeys.containers.detail(destination, id) })
					)
				]);
				const previous = new URL(backHref, page.url.href);
				const observed = resolve('/(app)/projects/[projectId]', { projectId: `compose:${data.sourceContainerName}` });
				const target =
					previous.pathname === observed
						? contextualResourceHref(href, new URL(previousResourcePath(previous.href, '/projects'), page.url.href).href)
						: backHref;
				await goto(target, { refreshAll: true });
			}
		});
	}

	function pickEnvironment(value: string) {
		pickedEnvironmentId = value;
		pickedDirectory = '';
	}

	function handleAddEnv() {
		envRequested = true;
		envOpen = true;
		workspaceDraft.openTab('env');
	}

	function handleRemoveEnv() {
		envRequested = false;
		form.setValue('envContent', '');
		workspaceDraft.closeTab('env');
	}

	function composePanelProps() {
		return {
			title: m.compose_compose_file_title(),
			language: 'yaml',
			validationMode: 'compose',
			error: inputs.composeContent.error ?? undefined,
			fileId: 'projects:new:compose',
			editorContext: codeEditorContext
		} as const;
	}

	function envPanelProps() {
		return {
			title: m.compose_env_title(),
			language: 'env',
			validationMode: 'env',
			error: inputs.envContent.error ?? undefined,
			fileId: 'projects:new:env',
			editorContext: codeEditorContext
		} as const;
	}
</script>

{#snippet newProjectWorkspaceEditor()}
	{#key activeProjectTab}
		{#if activeProjectTab === 'compose'}
			<CodePanel
				variant="plain"
				{...composePanelProps()}
				bind:open={composeOpen}
				bind:value={inputs.composeContent.value}
				bind:hasErrors={validation.composeHasErrors}
				bind:validationReady={validation.composeValidationReady}
				bind:outlineOpen={treeOutlineOpen}
				bind:diffOpen={treeDiffOpen}
				bind:commandPaletteOpen={treeCommandPaletteOpen}
			/>
		{:else if activeProjectTab === 'override'}
			{@render templateOverrideEditor(true)}
		{:else if activeProjectTab === 'env'}
			<CodePanel
				variant="plain"
				{...envPanelProps()}
				bind:open={envOpen}
				bind:value={inputs.envContent.value}
				bind:hasErrors={validation.envHasErrors}
				bind:validationReady={validation.envValidationReady}
				bind:outlineOpen={treeOutlineOpen}
				bind:diffOpen={treeDiffOpen}
				bind:commandPaletteOpen={treeCommandPaletteOpen}
			/>
		{:else if activeProjectTab.startsWith('file:')}
			{@const relativePath = activeProjectTab.slice(5)}
			{#if workspaceDraft.binaryFiles[relativePath]}
				<div class="flex h-full min-h-0 items-center justify-center px-4 text-center text-sm text-muted-foreground">
					{workspaceReadOnlyMessage('binary', projectWorkspaceMaxFileSizeMb)}
				</div>
			{:else}
				<CodePanel
					variant="plain"
					open={true}
					title={relativePath}
					language={workspaceFileLanguage(relativePath)}
					validationMode="none"
					bind:value={workspaceDraft.contents[relativePath]}
					bind:hasErrors={workspaceDraft.hasErrors[relativePath]}
					bind:validationReady={workspaceDraft.validationReady[relativePath]}
					fileId={`projects:new:file:${relativePath}`}
					originalValue=""
					enableDiff={true}
					editorContext={codeEditorContext}
					bind:outlineOpen={treeOutlineOpen}
					bind:diffOpen={treeDiffOpen}
					bind:commandPaletteOpen={treeCommandPaletteOpen}
				/>
			{/if}
		{/if}
	{/key}
{/snippet}

{#snippet templateOverrideEditor(tree: boolean)}
	<CodePanel
		variant={tree ? 'plain' : undefined}
		title="compose.override.yaml"
		language="yaml"
		validationMode="compose"
		fileId="projects:new:override"
		editorContext={codeEditorContext}
		bind:open={overrideOpen}
		bind:value={overrideContent}
	/>
{/snippet}

{#snippet projectNameField()}
	<div class="flex min-w-0 items-center gap-2.5">
		<IconImage alt="" fallback={ProjectsIcon} class="size-6" containerClass="size-9 shrink-0 bg-transparent ring-0" />
		<EditableName
			bind:value={inputs.name.value}
			displayValue={effectiveName}
			bind:ref={nameInputRef}
			variant="inline"
			error={inputs.name.error ?? undefined}
			originalValue=""
			placeholder={m.compose_project_name_placeholder()}
			canEdit={!ui.saving && !composeYamlName}
			disabledMessage={composeYamlName ? m.compose_project_name_defined_in_yaml() : undefined}
		/>
	</div>
{/snippet}

<div class="flex h-full min-h-0 flex-col">
	<ComposeSourceHeader {backHref} status={m.common_unsaved_changes()}>
		{#snippet identity()}
			{@render projectNameField()}
			{#if !sourceContainerIds.length}<ProjectTagEditor
					bind:tags={newProjectTags}
					availableTags={availableProjectTags}
					canEdit={!ui.saving}
				/>{/if}
		{/snippet}
		{#snippet actions(size)}
			<ArcaneButton
				action="cancel"
				{size}
				title={m.common_cancel()}
				tone="ghost"
				onclick={() => goto(backHref)}
				disabled={ui.saving}
			/>
			{#if !sourceContainerIds.length && !data.selectedTemplate && canUseTemplates}
				<ArcaneButton
					action="template"
					{size}
					title={m.common_use_template()}
					tone="ghost"
					customLabel={m.common_use_template()}
					href={resourceDetailHref(
						resolve(`/(app)/projects/templates?${new URLSearchParams({ tab: 'compose', pick: '1', env: currentEnvId })}`)
					)}
				/>
			{/if}
			{#if !sourceContainerIds.length && (layoutMode !== 'tree' || !activeProjectTab.startsWith('file:'))}<SaveAsTemplate
					{size}
					sourceName={effectiveName}
					kind="compose"
					disabled={!inputs.composeContent.value || hasEditorErrors || ui.saving}
					getSource={getTemplateSource}
				/>{/if}
			{#if canCreateProject}
				<ArcaneButton
					action="save"
					{size}
					title={m.compose_save_source()}
					customLabel={m.compose_save_source()}
					disabled={!effectiveName.trim() ||
						!inputs.composeContent.value.trim() ||
						(!sourceContainerIds.length && hasEditorErrors)}
					loading={ui.saving}
					loadingLabel={m.common_saving()}
					shortcut={['mod', 's']}
					onclick={handleSubmit}
				/>
			{/if}
		{/snippet}
		{#snippet controls()}
			{#if environmentId}
				<div class="flex max-w-full min-w-0 items-center gap-2" data-compose-deploy-target>
					<span class="shrink-0">{m.deploy_to()}</span>
					{#if sourceContainerIds.length}
						<span class="max-w-40 truncate" title={environmentName(environmentId)}>{environmentName(environmentId)}</span>
					{:else}
						<EnvironmentDestinationSelect
							bind:value={() => environmentId, pickEnvironment}
							permission="projects:create"
							variant="field"
							label={m.deploy_to()}
							compact
							showSingle
						/>
					{/if}
				</div>
			{/if}
			{#if !sourceContainerIds.length}<ProjectDirectorySelect
					bind:value={pickedDirectory}
					environmentId={currentEnvId}
					showSeparator={false}
				/>
				<div class="flex items-center gap-2">
					<label
						for="new-project-layout-mode-toggle"
						class="cursor-pointer text-xs text-muted-foreground"
						title={m.project_view_description()}
					>
						{m.workspace()}
					</label>
					<Switch
						id="new-project-layout-mode-toggle"
						checked={layoutMode === 'tree'}
						aria-label={m.project_view_description()}
						onCheckedChange={(checked) => {
							layoutMode = checked ? 'tree' : 'classic';
							workspaceDraft.openTab('compose');
						}}
					/>
				</div>{/if}
		{/snippet}
	</ComposeSourceHeader>

	<div class="flex min-h-0 flex-1 overflow-hidden">
		<div class="mx-auto h-full w-full max-w-full min-w-0">
			<div class="flex h-full min-h-0 flex-col gap-4">
				{#if loadNotices.length > 0 || sourceContainerIds.length > 0}
					<Alert.Root variant="warning" size="sm">
						<AlertIcon class="size-4" />
						<Alert.Description>
							{#if sourceContainerIds.length}<p>{m.container_adopt_compose_hint()}</p>{/if}
							{#each loadNotices as notice (notice)}
								<p>{notice}</p>
							{/each}
						</Alert.Description>
					</Alert.Root>
				{/if}

				{#if sourceContainerIds.length}
					<div class="flex min-h-0 flex-1 flex-col">
						<CodePanel
							variant="plain"
							open={true}
							title="compose.yaml"
							language="yaml"
							value={inputs.composeContent.value}
							readOnly
							fileId="projects:adopt:review"
						/>
					</div>
				{:else if layoutMode === 'tree'}
					<div class="flex min-h-0 flex-1 flex-col">
						<ResizableSplit
							class="min-h-0 flex-1"
							{...composeTreeSplitProps}
							bind:size={treePaneWidth}
							ariaLabel={m.compose_editor_resize_files_panel()}
							persistKey="arcane.compose.split:tree"
							persistStorage="local"
						>
							{#snippet first()}
								<WorkspaceFileTreePanel
									leadingRows={newProjectWorkspaceLeadingRows}
									rootMenuItems={newProjectWorkspaceRootMenuItems}
									entries={newProjectWorkspaceEntries}
									selectedFile={workspaceDraft.selectedKey}
									disabled={ui.saving}
									onSelect={workspaceDraft.openTab}
									onCreateFile={workspaceDraft.createFile}
									onCreateFolder={workspaceDraft.createFolder}
									onUpload={(parentPath, files) => workspaceDraft.uploadFile(parentPath, files, projectWorkspaceMaxFileSizeMb)}
									validateName={(name, parentPath) => validateProjectWorkspaceFileName(name, parentPath)}
									onRename={workspaceDraft.rename}
									onMove={workspaceDraft.move}
									onDelete={workspaceDraft.remove}
								/>
							{/snippet}

							{#snippet second()}
								<EditorTabStrip
									tabs={projectTabs}
									activeKey={activeProjectTab}
									onSelect={workspaceDraft.openTab}
									onClose={workspaceDraft.closeTab}
								>
									{#snippet actions()}
										<ComposeFileEditorPanel
											outlineOpen={treeOutlineOpen}
											outlineLabel={m.compose_editor_toggle_outline()}
											onToggleOutline={() => (treeOutlineOpen = !treeOutlineOpen)}
											diffOpen={treeDiffOpen}
											diffLabel={m.compose_editor_toggle_diff()}
											onToggleDiff={() => (treeDiffOpen = !treeDiffOpen)}
											commandPaletteLabel={m.compose_editor_command_palette()}
											onOpenCommandPalette={() => (treeCommandPaletteOpen = true)}
										/>
									{/snippet}
									{@render newProjectWorkspaceEditor()}
								</EditorTabStrip>
							{/snippet}
						</ResizableSplit>
					</div>
				{:else}
					<ComposeEditorSplit onsubmit={preventDefault(handleSubmit)}>
						{#snippet compose()}
							<CodePanel
								{...composePanelProps()}
								bind:open={composeOpen}
								bind:value={inputs.composeContent.value}
								bind:hasErrors={validation.composeHasErrors}
								bind:validationReady={validation.composeValidationReady}
							/>
							{#if hasOverride}{@render templateOverrideEditor(false)}{/if}
						{/snippet}

						{#snippet env()}
							{#if envRequested}
								<CodePanel
									{...envPanelProps()}
									bind:open={envOpen}
									bind:value={inputs.envContent.value}
									bind:hasErrors={validation.envHasErrors}
									bind:validationReady={validation.envValidationReady}
								/>
							{:else}
								<button
									type="button"
									class="flex shrink-0 items-center gap-2 rounded-lg border border-dashed border-border px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
									onclick={handleAddEnv}
								>
									<CreateFileIcon class="size-4 shrink-0" />
									<span>{m.add_env_file()}</span>
								</button>
							{/if}
						{/snippet}
					</ComposeEditorSplit>
				{/if}
				<!-- fallow-ignore-next-line code-duplication -- compose editor panel closing structure; ResizableSplit bindings/persistKey diverge per page -->
			</div>
		</div>
	</div>
</div>
