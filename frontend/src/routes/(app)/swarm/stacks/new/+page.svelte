<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import ComposeFileEditorPanel from '#lib/components/compose-file-editor-panel.svelte';
	import ComposeSourceHeader from '#lib/components/compose-source-header.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import SaveAsTemplate from '#lib/components/dialogs/save-as-template.svelte';
	import EditorTabStrip from '#lib/components/editor-tab-strip.svelte';
	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import ResourceHeaderIdentity from '#lib/components/resource-detail/resource-header-identity.svelte';
	import StackSecretEditor from '#lib/components/swarm/stack-secret-editor.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { WorkspaceDraftState } from '#lib/components/workspace-editor/workspace-draft-state.svelte.js';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { useEnvironmentSettings } from '#lib/hooks/use-environment-settings.svelte.js';
	import {
		AlertIcon,
		ConfigsIcon,
		CreateFileIcon,
		NetworksIcon,
		SecretsIcon,
		ServicesIcon,
		StacksIcon,
		TrashIcon,
		VolumesIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SwarmSyncFile } from '#lib/types/swarm.js';
	import type { SwarmStackSourceUpdate, SwarmStackSourceWritable } from '#lib/types/ui/swarm.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { createComposeEditorSchema, submitComposeResourceForm, templateNameSlug } from '#lib/utils/compose-flow.js';
	import { environmentHref } from '#lib/utils/environments.js';
	import { changedFields } from '#lib/utils/payload.js';
	import { resourceDetailHref, repositoryImportHref } from '#lib/utils/resource-navigation.js';
	import { previousResourcePath } from '#lib/utils/resource-parent.js';
	import { preventDefault, createForm } from '#lib/utils/settings.svelte.js';
	import { stageObservedStackSecrets } from '#lib/utils/stack-resource-source.js';
	import { globalVariablesToMap, templateLoadNotices } from '#lib/utils/template-load.js';
	import { reusableComposeSource, reusableServiceSource, singleServiceTemplateKey } from '#lib/utils/typed-template.js';
	import {
		planWorkspaceFileCreate,
		planWorkspaceFileMove,
		planWorkspaceFileRename,
		validateWorkspaceFileName,
		workspaceFileBasename,
		detectWorkspaceFileLanguage,
		isSopsWorkspaceFile,
		workspaceFileParentPath
	} from '#lib/utils/workspace-files.js';

	import EditableName from '../../../projects/components/editable-name.svelte';
	import { bringUpStack, confirmOwningStackDeploy } from '../stack-actions.js';

	let { data } = $props();
	const queryClient = useQueryClient();
	const destinationId = $derived(data.envId);
	const destinationSettings = useEnvironmentSettings(() => destinationId);
	const workspaceMaxFileSizeMb = $derived(destinationSettings.current?.values.projectWorkspaceMaxFileSizeMb ?? 10);

	const ui = $state({
		saving: false,
		deploying: false
	});
	const isEditMode = $derived(data.isEditMode === true);

	const formSchema = createComposeEditorSchema(m.common_name_required());

	function getInitialName() {
		if (data.sourceStackName) {
			return data.sourceStackName;
		}
		if (data.adoptedStackName) return data.adoptedStackName;
		if (data.selectedTemplate) {
			return templateNameSlug(data.selectedTemplate.name);
		}
		return '';
	}

	type ComposeDraft = { baseline: string; name: string; composeContent: string; overrideContent: string };
	const draftKey = untrack(() => data.draftKey);
	const draftBaseline = untrack(() => data.draftBaseline);

	function loadDraft(): ComposeDraft | undefined {
		if (!draftKey || !draftBaseline || typeof sessionStorage === 'undefined') return;
		try {
			const raw = sessionStorage.getItem(draftKey);
			if (!raw) return;
			const draft = JSON.parse(raw) as Partial<ComposeDraft> | null;
			if (
				draft?.baseline === draftBaseline &&
				typeof draft.name === 'string' &&
				typeof draft.composeContent === 'string' &&
				typeof draft.overrideContent === 'string'
			) {
				return {
					baseline: draftBaseline,
					name: draft.name,
					composeContent: draft.composeContent,
					overrideContent: draft.overrideContent
				};
			}
		} catch {
			// Editing still works in a tab where storage is unavailable.
		}
	}

	function clearDraft() {
		if (!draftKey || typeof sessionStorage === 'undefined') return;
		try {
			sessionStorage.removeItem(draftKey);
		} catch {
			// Storage is optional for the editor.
		}
	}

	const restoredDraft = loadDraft();
	let draftSaved = $state(!!restoredDraft);

	function getInitialFormData() {
		return {
			name: restoredDraft?.name ?? getInitialName(),
			composeContent: restoredDraft?.composeContent ?? data.defaultTemplate ?? '',
			envContent: data.envTemplate || ''
		};
	}

	const initialName = $derived(getInitialName());
	const viewOnly = $derived(data.viewOnly);
	const reviewingAdoption = $derived(data.usesObservedCompose && !data.replacementSecretFile);
	const backHref = $derived(
		previousResourcePath(
			(page.shallow?.url ?? page.url).href,
			data.serviceSource
				? '/swarm/services'
				: isEditMode || data.adoptedStackName
					? environmentHref(`/swarm/stacks/${encodeURIComponent(initialName)}?tab=compose`, destinationId)
					: '/swarm/stacks'
		)
	);
	const scopedIdentity = $derived.by(() => {
		if (data.composeService) {
			const inferredName =
				data.adoptedServiceId || initialName === data.composeService
					? data.composeService
					: `${initialName}_${data.composeService}`;
			return { icon: ServicesIcon, title: data.editorTitle || inferredName, appearance: 'badge' as const };
		}
		const kind = data.editorTitleKind || data.composeResource?.kind;
		const title = data.editorTitle || data.composeResource?.key;
		if (!title) return undefined;
		switch (kind) {
			case 'configs':
				return { icon: ConfigsIcon, title, appearance: 'plain' as const };
			case 'secrets':
				return { icon: SecretsIcon, title, appearance: 'plain' as const };
			case 'networks':
				return { icon: NetworksIcon, title };
			case 'volumes':
				return { icon: VolumesIcon, title };
		}
	});

	const submitLabel = $derived(
		data.serviceSource
			? m.compose_save_source()
			: isEditMode || data.adoptedStackName
				? m.swarm_stack_save_source()
				: m.swarm_stack_save_new()
	);

	const form = createForm<typeof formSchema>(formSchema, getInitialFormData(), {
		preserveWhitespace: ['composeContent', 'envContent']
	});
	let inputs = $derived(form.inputs);

	let composeOpen = $state(true);
	let envOpen = $state(true);
	let envActive = $state(untrack(() => (data.envTemplate || '').length > 0));
	let nameInputRef = $state<HTMLInputElement | null>(null);
	let overrideContent = $state(untrack(() => restoredDraft?.overrideContent ?? data.overrideTemplate ?? ''));
	let overrideActive = $state(untrack(() => overrideContent.length > 0));

	const draftChanged = $derived(
		inputs.name.value !== initialName ||
			inputs.composeContent.value !== data.defaultTemplate ||
			overrideContent !== data.overrideTemplate
	);

	function saveDraft() {
		if (!draftKey || !draftBaseline) {
			draftSaved = false;
			return false;
		}
		try {
			const draft: ComposeDraft = {
				baseline: draftBaseline,
				name: inputs.name.value,
				composeContent: inputs.composeContent.value,
				overrideContent
			};
			sessionStorage.setItem(draftKey, JSON.stringify(draft));
			draftSaved = true;
			return true;
		} catch {
			draftSaved = false;
			return false;
		}
	}

	$effect(() => {
		if (draftChanged) saveDraft();
		else clearDraft();
	});

	function decodeStackFileContent(content: string): string | null {
		try {
			const bytes = Uint8Array.from(atob(content), (character) => character.charCodeAt(0));
			return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
		} catch {
			return null;
		}
	}

	function encodeStackFileContent(content: string): string {
		const bytes = new TextEncoder().encode(content);
		let encoded = '';
		for (const byte of bytes) {
			encoded += String.fromCharCode(byte);
		}
		return btoa(encoded);
	}

	const initialWorkspace = untrack(() => {
		const files = data.sourceFiles ?? [];
		const folders = new Set<string>();
		const contents: Record<string, string> = {};
		const binaryFiles: Record<string, boolean> = {};
		for (const file of files) {
			const decoded = decodeStackFileContent(file.content);
			contents[file.relativePath] = decoded ?? file.content;
			if (decoded === null) binaryFiles[file.relativePath] = true;
			for (let parent = workspaceFileParentPath(file.relativePath); parent; parent = workspaceFileParentPath(parent)) {
				folders.add(parent);
			}
		}
		return {
			initialFiles: [
				...Array.from(folders, (relativePath) => ({ relativePath, isDirectory: true })),
				...files.map(({ relativePath }) => ({ relativePath, isDirectory: false }))
			],
			initialContents: contents,
			initialBinaryFiles: binaryFiles
		};
	});
	const stackWorkspace = new WorkspaceDraftState({
		...initialWorkspace,
		initialOpenTabs: untrack(() => {
			const tabs = data.composeFile === 'override' ? ['compose', 'override'] : ['compose'];
			if (data.workspaceFile) tabs.push(`file:${data.workspaceFile}`);
			return tabs;
		}),
		initialSelection: untrack(() => (data.workspaceFile ? `file:${data.workspaceFile}` : data.composeFile)),
		fallbackTab: 'compose',
		pendingEntries: false,
		allowBinary: false,
		isFixedTab: (key) => key === 'compose' || key === 'env' || key === 'override',
		isTabAvailable: (key) => (key !== 'override' || overrideActive) && (key !== 'env' || envActive),
		planCreate: planWorkspaceFileCreate,
		planRename: planWorkspaceFileRename,
		planMove: planWorkspaceFileMove
	});
	const stackFileEntries = $derived(stackWorkspace.entries);
	const stackWorkspaceLeadingRows = $derived.by(() => [
		{ key: 'compose', label: data.composePath, iconClass: 'text-info', locked: true },
		...(overrideActive
			? [
					{
						key: 'override',
						label: 'compose.override.yaml',
						iconClass: 'text-purple',
						locked: true,
						menuItems: [
							{
								id: 'remove',
								label: m.compose_override_remove(),
								icon: TrashIcon,
								destructive: true,
								onSelect: removeOverride
							}
						]
					}
				]
			: []),
		...(envActive
			? [
					{
						key: 'env',
						label: '.env',
						iconClass: 'text-success',
						menuItems: [{ id: 'remove', label: m.common_delete(), icon: TrashIcon, destructive: true, onSelect: removeEnv }]
					}
				]
			: [])
	]);
	const stackWorkspaceRootMenuItems = $derived(
		[
			{
				visible: !overrideActive,
				id: 'add-override',
				label: m.compose_override_add(),
				icon: CreateFileIcon,
				onSelect: addOverride
			},
			{ visible: !envActive, id: 'add-env', label: m.add_env_file(), icon: CreateFileIcon, onSelect: addEnv }
		].filter((item) => item.visible)
	);

	let stackTreeWidth = $state<number | null>(null);
	let treeOutlineOpen = $state(false);
	let treeCommandPaletteOpen = $state(false);
	const stackOpenTabs = $derived(stackWorkspace.validOpenTabs);
	const activeStackTab = $derived(stackWorkspace.activeTab);
	const fixedTabNames: Record<string, string> = $derived({
		compose: workspaceFileBasename(data.composePath),
		override: 'compose.override.yaml',
		env: '.env'
	});
	const fixedTabIconClass: Record<string, string> = {
		compose: 'text-info',
		override: 'text-purple',
		env: 'text-success'
	};
	const stackTabs = $derived(
		stackOpenTabs.map((key) => ({
			key,
			label: fixedTabNames[key] ?? workspaceFileBasename(key.slice(5)),
			title: fixedTabNames[key] ?? key.slice(5),
			iconClass: fixedTabIconClass[key] ?? 'text-muted-foreground',
			pending: false
		}))
	);

	function addOverride() {
		overrideActive = true;
		stackWorkspace.openTab('override');
	}

	function addEnv() {
		envActive = true;
		stackWorkspace.openTab('env');
	}

	function removeEnv() {
		form.setValue('envContent', '');
		envActive = false;
		stackWorkspace.closeTab('env');
	}

	function removeOverride() {
		overrideContent = '';
		overrideActive = false;
		stackWorkspace.closeTab('override');
	}

	function isProtectedStackFile(relativePath: string) {
		if (relativePath.startsWith('secrets/')) return true;
		if (!relativePath.startsWith('files/')) return false;
		const saved = data.sourceFiles.find((file) => file.relativePath === relativePath);
		const contents = saved ? decodeStackFileContent(saved.content) : '';
		return isSopsWorkspaceFile(contents ?? '');
	}

	async function loadStackSecret(relativePath: string): Promise<string> {
		const current = stackWorkspace.contents[relativePath] ?? '';
		const saved = data.sourceFiles.find((file) => file.relativePath === relativePath);
		if (
			data.missingSecretPaths.includes(relativePath) ||
			relativePath === data.replacementSecretFile ||
			!isEditMode ||
			!saved ||
			decodeStackFileContent(saved.content) !== current
		)
			return current;

		const file = await swarmService.revealStackSourceSecret(
			initialName,
			destinationId,
			relativePath,
			data.serviceSource || undefined
		);
		const plaintext = decodeStackFileContent(file.content);
		if (plaintext === null) throw new Error(m.workspace_binary_readonly());
		return plaintext;
	}

	function buildStackFilePayload(): SwarmSyncFile[] {
		return stackWorkspace.files
			.filter(
				(file) =>
					!file.isDirectory &&
					(!data.missingSecretPaths.includes(file.relativePath) || !!stackWorkspace.contents[file.relativePath])
			)
			.map((file) => ({
				relativePath: file.relativePath,
				content: stackWorkspace.binaryFiles[file.relativePath]
					? (stackWorkspace.contents[file.relativePath] ?? '')
					: encodeStackFileContent(stackWorkspace.contents[file.relativePath] ?? '')
			}));
	}

	function getTemplateSource() {
		const files = buildStackFilePayload();
		for (const file of files) {
			if (!isProtectedStackFile(file.relativePath)) continue;
			if (!isSopsWorkspaceFile(decodeStackFileContent(file.content) ?? '')) {
				throw new Error(m.templates_protected_file_changed());
			}
		}
		const compose = inputs.composeContent.value;
		const service = data.composeService || (data.selectedTemplate?.kind === 'service' ? singleServiceTemplateKey(compose) : '');
		const source = service
			? reusableServiceSource(compose, overrideContent, service)
			: { content: reusableComposeSource(compose), overrideContent: reusableComposeSource(overrideContent) };
		return {
			content: source.content,
			envContent: inputs.envContent.value,
			bundle: {
				composePath: data.composePath,
				overrideContent: source.overrideContent,
				files
			}
		};
	}

	const originalSource = $derived({
		composePath: data.composePath,
		composeContent: data.savedSource?.composeContent ?? data.defaultTemplate,
		overrideContent: data.savedSource ? (data.savedSource.overrideContent ?? '') : data.overrideTemplate,
		envContent: data.envTemplate,
		files: (data.savedSource ? (data.savedSource.files ?? []) : data.sourceFiles)
			.filter(({ relativePath }) => !data.missingSecretPaths.includes(relativePath))
			.map(({ relativePath, content }) => ({
				relativePath,
				content
			}))
	});
	const editedFiles = $derived(buildStackFilePayload());
	const filesChanged = $derived(JSON.stringify(originalSource.files) !== JSON.stringify(editedFiles));
	const editedSource = $derived({
		composePath: data.composePath,
		composeContent: inputs.composeContent.value,
		overrideContent,
		envContent: inputs.envContent.value,
		files: editedFiles
	});
	const sourceChanged = $derived(
		draftChanged || data.onboardedConfigCount > 0 || inputs.envContent.value !== data.envTemplate || filesChanged
	);

	const globalVariableMap = $derived(globalVariablesToMap(data.globalVariables, destinationId));
	const loadNotices = $derived(templateLoadNotices(data));
	const stackEditorContext = $derived({
		composeTarget: 'stack' as const,
		envContent: inputs.envContent.value,
		composeContents: [inputs.composeContent.value, overrideContent].filter((content) => content.length > 0),
		globalVariables: globalVariableMap
	});

	function cancelEdit() {
		clearDraft();
		void goto(backHref);
	}

	function deployStackSource(name: string) {
		return bringUpStack({
			name,
			environmentId: destinationId,
			serviceSource: data.serviceSource || undefined,
			setLoading: (loading) => (ui.deploying = loading),
			onSuccess: async () => {}
		});
	}

	function removeServiceSource() {
		openConfirmDialog({
			title: m.common_remove_title({ resource: initialName }),
			message: m.swarm_remove_saved_service_source(),
			confirm: {
				label: m.common_remove(),
				destructive: true,
				action: async () => {
					await swarmService.removeStack(initialName, destinationId, true);
					clearDraft();
					await goto(resolve('/(app)/swarm/services'), { refreshAll: true });
				}
			}
		});
	}

	function handleDeployFromEditor() {
		if (!canDeploySource) return;
		const save = sourceChanged;
		const deploy = () => (save ? handleSaveStackSource(true) : deployStackSource(initialName));
		if (data.composeService && !data.serviceSource) confirmOwningStackDeploy(initialName, deploy, save);
		else void deploy();
	}

	async function handleSaveStackSource(deploy = false) {
		if (!canSaveSource) return;
		await submitComposeResourceForm({
			validate: form.validate,
			setLoading: (value) => (ui.saving = value),
			submit: ({ name }) =>
				isEditMode
					? swarmService.updateStackSource(
							name,
							changedFields<SwarmStackSourceUpdate, SwarmStackSourceWritable>(originalSource, editedSource),
							destinationId,
							data.serviceSource || undefined
						)
					: swarmService.createStackSource(name, editedSource, destinationId, data.serviceSource || undefined),
			failureMessage: (name) => m.common_update_failed({ resource: `${m.swarm_stack()} "${name}"` }),
			onSuccess: async (_result, { name }) => {
				clearDraft();
				if (deploy) {
					await deployStackSource(name);
				} else {
					toast.success(m.saved_not_deployed());
				}
				await Promise.all([
					queryClient.invalidateQueries({ queryKey: queryKeys.swarm.stackSource(destinationId, name) }),
					queryClient.invalidateQueries({ queryKey: queryKeys.swarm.kvSourceActions(destinationId) }),
					queryClient.invalidateQueries({ queryKey: queryKeys.swarm.stack(destinationId, name) })
				]);
				if (data.adoptedStackName || backHref.startsWith('/system/managed-storage')) {
					await goto(backHref, { refreshAll: true });
					return;
				}
				if (data.serviceSource) {
					const query = new URLSearchParams({ env: destinationId, fromStack: name, serviceSource: '1', prev: backHref });
					await goto(`${resolve('/(app)/swarm/services/source')}?${query}`, { refreshAll: true });
					return;
				}
				await goto(
					resolve(`/(app)/swarm/stacks/[name]?env=${encodeURIComponent(destinationId)}&tab=compose`, {
						name: encodeURIComponent(name)
					}),
					{
						refreshAll: true
					}
				);
			}
		});
	}

	const sourceStatus = $derived.by(() => {
		if (draftChanged) return draftSaved ? m.swarm_compose_draft_saved() : m.swarm_compose_draft_failed();
		if (!isEditMode || sourceChanged) return m.swarm_stack_source_unsaved();
		return m.swarm_stack_source_unchanged();
	});

	const canSubmit = $derived(!!inputs.name.value.trim() && !!inputs.composeContent.value.trim() && !ui.saving);
	const replacementReady = $derived(
		!data.replacementSecretFile ||
			(stackWorkspace.files.some((file) => file.relativePath === data.replacementSecretFile) &&
				!!stackWorkspace.contents[data.replacementSecretFile])
	);
	const canSaveSource = $derived(!viewOnly && replacementReady && canSubmit && !ui.deploying && (!isEditMode || sourceChanged));
	const showDeploySource = $derived(
		!viewOnly &&
			isEditMode &&
			hasPermission('swarm-stacks:update', destinationId) &&
			(!data.serviceSource ||
				(hasPermission('swarm-services:create', destinationId) && hasPermission('swarm-services:update', destinationId)))
	);
	let retainedExternal = $state<string[]>([]);
	const outstandingSecrets = $derived(
		data.missingSecretPaths.filter((file) => !retainedExternal.includes(file) && !stackWorkspace.contents[file])
	);
	const lockedSecrets = $derived(
		data.sourceFiles.filter(
			(file) => file.needsSopsKey && stackWorkspace.contents[file.relativePath] === decodeStackFileContent(file.content)
		)
	);
	function retainExternalFile(file: string, retained: boolean) {
		if (!data.observedComposeContent) return;
		retainedExternal = retained ? [...retainedExternal, file] : retainedExternal.filter((entry) => entry !== file);
		inputs.composeContent.value = stageObservedStackSecrets(
			{
				name: initialName,
				composePath: data.composePath,
				composeContent: data.observedComposeContent
			},
			new Set(retainedExternal.map(workspaceFileBasename))
		).composeContent;
	}
	const canDeploySource = $derived(
		showDeploySource && !outstandingSecrets.length && !lockedSecrets.length && replacementReady && canSubmit && !ui.deploying
	);
</script>

<div class="flex h-full min-h-0 flex-col">
	<ComposeSourceHeader {backHref} status={sourceStatus}>
		{#snippet identity()}
			{#if scopedIdentity}
				<ResourceHeaderIdentity {...scopedIdentity} />
			{:else if isEditMode || data.adoptedStackName}
				<ResourceHeaderIdentity icon={data.serviceSource ? ServicesIcon : StacksIcon} title={initialName} />
			{:else}
				<ResourceHeaderIdentity icon={data.serviceSource ? ServicesIcon : StacksIcon}>
					<EditableName
						bind:value={inputs.name.value}
						bind:ref={nameInputRef}
						variant="inline"
						error={inputs.name.error ?? undefined}
						originalValue={initialName}
						placeholder={m.compose_project_name_placeholder()}
						canEdit={!ui.saving}
					/>
				</ResourceHeaderIdentity>
			{/if}
		{/snippet}
		{#snippet actions(size)}
			{#if viewOnly}
				{#if hasPermission('swarm-stacks:update', destinationId)}
					<ArcaneButton
						action="edit"
						{size}
						customLabel={m.storage_edit_workspace()}
						onclick={() => {
							const url = new URL(page.url.href);
							url.searchParams.delete('viewOnly');
							void goto(url);
						}}
					/>
				{/if}
			{:else}
				{#if data.serviceSource && isEditMode && hasPermission('swarm-services:delete', destinationId) && hasPermission('swarm-stacks:delete', destinationId)}
					<ArcaneButton
						action="remove"
						{size}
						title={m.common_remove()}
						disabled={ui.saving || ui.deploying}
						onclick={removeServiceSource}
					/>
				{/if}
				{#if !isEditMode && !data.adoptedStackName && hasPermission('swarm-stacks:create', destinationId) && hasPermission('git-repositories:read', '') && (!data.serviceSource || hasPermission('swarm-services:create', destinationId))}
					<ArcaneButton
						action="pull"
						{size}
						customLabel={m.swarm_stack_import_git()}
						href={repositoryImportHref(data.serviceSource ? 'service' : 'stack', destinationId)}
					/>
				{/if}
				<ArcaneButton
					action="cancel"
					{size}
					title={m.common_cancel()}
					tone="ghost"
					disabled={ui.saving || ui.deploying}
					onclick={cancelEdit}
				/>
				{#if !isEditMode && !data.adoptedStackName && !data.selectedTemplate && data.canUseTemplates}
					<ArcaneButton
						action="template"
						{size}
						title={m.common_use_template()}
						tone="ghost"
						customLabel={m.common_use_template()}
						href={resourceDetailHref(resolve('/(app)/projects/templates'))}
					/>
				{/if}
				{#if !data.usesObservedCompose && !data.editorTitleKind && !data.composeResource && !data.onboardConfigs && (activeStackTab === 'compose' || activeStackTab === 'override')}<SaveAsTemplate
						{size}
						sourceName={data.composeService || inputs.name.value}
						kind={data.serviceSource || data.composeService || data.selectedTemplate?.kind === 'service' ? 'service' : 'stack'}
						disabled={!inputs.composeContent.value.trim() || ui.saving || ui.deploying}
						getSource={getTemplateSource}
					/>{/if}
				<ArcaneButton
					action="save"
					{size}
					title={submitLabel}
					customLabel={submitLabel}
					disabled={!canSaveSource}
					loading={ui.saving}
					loadingLabel={m.common_saving()}
					onclick={() => handleSaveStackSource()}
				/>
				{#if showDeploySource && !data.replacementSecretFile}
					<ArcaneButton
						action="deploy"
						{size}
						title={sourceChanged ? m.projects_save_and_deploy() : m.deploy_saved_source()}
						customLabel={sourceChanged ? m.projects_save_and_deploy() : m.deploy_saved_source()}
						disabled={!canDeploySource}
						loading={ui.deploying}
						onclick={handleDeployFromEditor}
					/>
				{/if}
			{/if}
		{/snippet}
	</ComposeSourceHeader>

	<div class="flex min-h-0 flex-1 overflow-hidden">
		<div class="mx-auto h-full w-full max-w-full min-w-0">
			<div class="flex h-full min-h-0 flex-col">
				<form
					class="flex h-full min-h-0 flex-1 flex-col gap-3 px-2 pb-4 sm:px-6"
					onsubmit={preventDefault(() => handleSaveStackSource())}
				>
					{#if data.usesObservedCompose || data.onboardConfigs || loadNotices.length > 0}
						<Alert.Root variant="warning" size="sm">
							<AlertIcon class="size-4" />
							<Alert.Description>
								{#if data.usesObservedCompose}
									<p>{data.adoptedServiceId ? m.swarm_stack_adopt_service_hint() : m.swarm_stack_adopt_observed_hint()}</p>
								{/if}
								{#if data.onboardConfigs}
									<p>{data.onboardedConfigCount ? m.swarm_configs_onboard_review() : m.swarm_configs_onboard_none()}</p>
								{/if}
								{#each loadNotices as notice (notice)}
									<p>{notice}</p>
								{/each}
							</Alert.Description>
						</Alert.Root>
					{/if}
					{#if !viewOnly && (outstandingSecrets.length || (reviewingAdoption && data.missingSecretPaths.length))}
						<Alert.Root variant="warning" size="sm">
							<AlertIcon class="size-4" />
							<Alert.Description>
								<p>{m.swarm_onboard_missing_secrets()}</p>
								{#each reviewingAdoption ? data.missingSecretPaths : outstandingSecrets as file (file)}
									{#if reviewingAdoption}
										<div class="flex flex-wrap items-center gap-2">
											<p class="break-all">{file}</p>
											<label class="inline-flex items-center gap-2">
												<input
													type="checkbox"
													checked={retainedExternal.includes(file)}
													onchange={(event) => retainExternalFile(file, event.currentTarget.checked)}
												/>
												{m.swarm_onboard_keep_external()}
											</label>
										</div>
									{:else}
										<button type="button" class="block break-all underline" onclick={() => stackWorkspace.openTab(`file:${file}`)}
											>{file}</button
										>
									{/if}
								{/each}
							</Alert.Description>
						</Alert.Root>
					{/if}
					{#if viewOnly}
						{@const path = data.workspaceFile}
						{#if path && (isProtectedStackFile(path) || path.endsWith('.env'))}
							<p role="status">{m.storage_read_only()}</p>
						{:else if path && stackWorkspace.binaryFiles[path]}
							<p role="status">{m.workspace_binary_readonly()}</p>
						{:else}
							<CodePanel
								variant="plain"
								open={true}
								title={path ?? (data.composeFile === 'override' ? m.compose_override_file() : data.composePath)}
								language={path ? detectWorkspaceFileLanguage(path, stackWorkspace.contents[path] ?? '') : 'yaml'}
								value={path
									? (stackWorkspace.contents[path] ?? '')
									: data.composeFile === 'override'
										? data.overrideTemplate
										: data.defaultTemplate}
								readOnly
								fileId="managed-storage:bundle"
							/>
						{/if}
					{:else if reviewingAdoption}
						<div class="flex min-h-0 flex-1 flex-col">
							<CodePanel
								variant="plain"
								open={true}
								title={data.composePath}
								language="yaml"
								value={inputs.composeContent.value}
								readOnly
								fileId="swarm:adopt:review"
							/>
						</div>
					{:else}
						<p class="text-xs text-muted-foreground" data-workspace-variable-hint>
							{m.shared_stack_variables_hint({ reference: '${KEY}' })}
						</p>
						<div class="flex min-h-0 flex-1 flex-col">
							<ResizableSplit
								class="min-h-0 flex-1"
								variant="gap"
								handleSize={12}
								firstClass="flex min-h-0 flex-col"
								secondClass="flex min-h-0 flex-col"
								bind:size={stackTreeWidth}
								minSize={200}
								maxSize={480}
								minSecondSize={360}
								defaultRatio={0.2}
								fitFirst
								stackBelow={1024}
								ariaLabel={m.compose_editor_resize_files_panel()}
								persistKey="arcane.swarm.split:new"
							>
								{#snippet first()}
									<WorkspaceFileTreePanel
										leadingRows={stackWorkspaceLeadingRows}
										rootMenuItems={stackWorkspaceRootMenuItems}
										entries={stackFileEntries}
										selectedFile={stackWorkspace.selectedKey}
										disabled={ui.saving}
										onSelect={stackWorkspace.openTab}
										onCreateFile={stackWorkspace.createFile}
										onCreateFolder={stackWorkspace.createFolder}
										onUpload={(parentPath, files) => stackWorkspace.uploadFile(parentPath, files, workspaceMaxFileSizeMb)}
										validateName={(name) => validateWorkspaceFileName(name)}
										onRename={stackWorkspace.rename}
										onMove={stackWorkspace.move}
										onDelete={stackWorkspace.remove}
									/>
								{/snippet}

								{#snippet second()}
									<EditorTabStrip
										tabs={stackTabs}
										activeKey={activeStackTab}
										onSelect={stackWorkspace.openTab}
										onClose={stackWorkspace.closeTab}
									>
										{#snippet actions()}
											<ComposeFileEditorPanel
												outlineOpen={treeOutlineOpen}
												outlineLabel={m.compose_editor_toggle_outline()}
												onToggleOutline={() => (treeOutlineOpen = !treeOutlineOpen)}
												showDiff={false}
												commandPaletteLabel={m.compose_editor_command_palette()}
												onOpenCommandPalette={() => (treeCommandPaletteOpen = true)}
											/>
										{/snippet}
										{#key activeStackTab}
											{#if activeStackTab === 'compose'}
												<CodePanel
													variant="plain"
													bind:open={composeOpen}
													title={data.composePath}
													composeService={data.composeService}
													composeResource={data.composeResource}
													language="yaml"
													validationMode="compose"
													bind:value={inputs.composeContent.value}
													error={inputs.composeContent.error ?? undefined}
													fileId={isEditMode ? `swarm:stacks:${initialName}:compose` : 'swarm:stacks:new:compose'}
													editorContext={stackEditorContext}
													bind:outlineOpen={treeOutlineOpen}
													bind:commandPaletteOpen={treeCommandPaletteOpen}
												/>
											{:else if activeStackTab === 'override'}
												<div class="flex min-h-0 flex-1 flex-col">
													<div class="flex shrink-0 items-center justify-between gap-2 border-b border-border px-3 py-2">
														<p class="text-xs text-muted-foreground">{m.compose_override_hint()}</p>
														<button
															type="button"
															class="flex shrink-0 items-center gap-1 text-xs font-medium text-muted-foreground hover:text-destructive"
															onclick={removeOverride}
														>
															<TrashIcon class="size-3.5 shrink-0" />
															<span>{m.compose_override_remove()}</span>
														</button>
													</div>
													<CodePanel
														variant="plain"
														open={true}
														title="compose.override.yaml"
														composeService={data.composeService}
														composeResource={data.composeResource}
														language="yaml"
														validationMode="compose"
														bind:value={overrideContent}
														fileId={isEditMode ? `swarm:stacks:${initialName}:override` : 'swarm:stacks:new:override'}
														editorContext={stackEditorContext}
														bind:outlineOpen={treeOutlineOpen}
														bind:commandPaletteOpen={treeCommandPaletteOpen}
													/>
												</div>
											{:else if activeStackTab === 'env'}
												<CodePanel
													variant="plain"
													bind:open={envOpen}
													title=".env"
													language="env"
													bind:value={inputs.envContent.value}
													error={inputs.envContent.error ?? undefined}
													fileId={isEditMode ? `swarm:stacks:${initialName}:env` : 'swarm:stacks:new:env'}
													editorContext={stackEditorContext}
													bind:outlineOpen={treeOutlineOpen}
													bind:commandPaletteOpen={treeCommandPaletteOpen}
												/>
											{:else if activeStackTab.startsWith('file:')}
												{@const relativePath = activeStackTab.slice(5)}
												{#if stackWorkspace.binaryFiles[relativePath]}
													<p class="p-4 text-sm text-muted-foreground">{m.workspace_binary_readonly()}</p>
												{:else if isProtectedStackFile(relativePath)}
													<StackSecretEditor
														replacement={relativePath === data.replacementSecretFile ||
															data.missingSecretPaths.includes(relativePath)}
														needsSopsKey={data.sourceFiles.find((file) => file.relativePath === relativePath)?.needsSopsKey}
														loadValue={() => loadStackSecret(relativePath)}
														filePath={relativePath.startsWith('files/') ? relativePath : undefined}
														label={relativePath.startsWith('secrets/') ? m.stack_secret_value() : m.swarm_configs_content_label()}
														onChange={(value) => (stackWorkspace.contents[relativePath] = value)}
													/>
												{:else}
													<CodePanel
														variant="plain"
														open={true}
														title={relativePath}
														language={detectWorkspaceFileLanguage(relativePath, stackWorkspace.contents[relativePath] ?? '')}
														validationMode="none"
														bind:value={stackWorkspace.contents[relativePath]}
														fileId={`swarm:stacks:${isEditMode ? initialName : 'new'}:file:${relativePath}`}
														editorContext={stackEditorContext}
														bind:outlineOpen={treeOutlineOpen}
														bind:commandPaletteOpen={treeCommandPaletteOpen}
													/>
												{/if}
											{/if}
										{/key}
									</EditorTabStrip>
								{/snippet}
							</ResizableSplit>
						</div>
					{/if}
				</form>
			</div>
		</div>
	</div>
</div>
