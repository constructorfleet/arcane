<script lang="ts" module>
	import { z } from 'zod/v4';

	import { m } from '#lib/paraglide/messages.js';
	import type { GitOpsSyncMode } from '#lib/types/gitops.js';
	import { createForm, preventDefault } from '#lib/utils/settings.svelte.js';

	export function gitOpsSyncFormSchema(syncMode: () => GitOpsSyncMode) {
		return z
			.object({
				name: z.string().default(''),
				projectId: z.string().default(''),
				repositoryId: z.string().min(1, m.common_required()),
				branch: z.string().min(1, m.common_required()),
				composePath: z.string().default(''),
				composeOverridePath: z.string().default(''),
				envContent: z.string().default(''),
				backupDirectory: z.string().default(''),
				backupPaths: z.array(z.string()).default([]),
				includeEnvFile: z.boolean().default(false),
				backupOnSave: z.boolean().default(true),
				syncDirectory: z.boolean().default(false),
				pullImageAfterSync: z.boolean().default(false),
				redeployAfterSync: z.boolean().default(false),
				maxSyncFiles: z.coerce.number().int().nonnegative(),
				maxSyncTotalSizeMb: z.coerce.number().int().nonnegative(),
				maxSyncBinarySizeMb: z.coerce.number().int().nonnegative(),
				autoSync: z.boolean().default(true),
				syncInterval: z.number().min(1).default(5),
				preDeployScriptPath: z.string().default(''),
				preDeployRunnerImage: z.string().default(''),
				preDeployTimeoutSec: z.coerce.number().int().positive().default(60),
				preDeployNetworkMode: z.string().default('none'),
				preDeployEnv: z.string().default(''),
				preDeployExtraMounts: z.string().default('')
			})
			.check((ctx) => {
				const value = ctx.value;
				if (syncMode() !== 'deploy') {
					if (!value.projectId.trim()) {
						ctx.issues.push({ code: 'custom', message: m.common_required(), path: ['projectId'], input: value });
					}
					if (!value.backupDirectory.trim()) {
						ctx.issues.push({
							code: 'custom',
							message: m.destination_folder_required(),
							path: ['backupDirectory'],
							input: value
						});
					}
					return;
				}

				if (!value.name.trim()) {
					ctx.issues.push({ code: 'custom', message: m.common_name_required(), path: ['name'], input: value });
				}
				if (!value.composePath.trim()) {
					ctx.issues.push({ code: 'custom', message: m.common_required(), path: ['composePath'], input: value });
				}
			});
	}

	export type GitOpsSyncFormSchema = ReturnType<typeof gitOpsSyncFormSchema>;
	export type GitOpsSyncFormState = ReturnType<typeof createForm<GitOpsSyncFormSchema>>;
	export type GitOpsSyncTargetType = 'project' | 'swarm_stack' | 'swarm_service';
	export type GitOpsSyncBrowseTarget = 'compose' | 'override' | 'preDeployScript';
</script>

<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';

	import RepositoryFilePicker from '#lib/components/file-browser/repository-file-picker.svelte';
	import EnvironmentDestinationSelect from '#lib/components/form/environment-destination-select.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { useWorkspaceFolders } from '#lib/hooks/use-workspace-folders.svelte.js';
	import { FolderOpenIcon } from '#lib/icons/index.js';
	import { gitRepositoryBranchesQuery, gitRepositoryListQuery } from '#lib/query/git-repositories.js';
	import { projectWorkspaceFolderQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitOpsSyncService } from '#lib/services/gitops-sync-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { FileTreeNode, GitBranchInfo, GitOpsSync, GitRepository } from '#lib/types/gitops.js';
	import type { Project } from '#lib/types/project.js';
	import type { Settings } from '#lib/types/settings.js';
	import type { GitOpsSyncCreate, GitOpsSyncUpdate, GitOpsSyncWritable } from '#lib/types/ui/gitops.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { readableEnvironments } from '#lib/utils/environments.js';
	import { changedFields } from '#lib/utils/payload.js';
	import type { WorkspaceDisplayEntry } from '#lib/utils/workspace-files.js';

	import GitOpsSyncBackupFields from './gitops-sync-backup-fields.svelte';
	import GitOpsSyncFormFields from './gitops-sync-form-fields.svelte';
	import GitOpsSyncSourceFields from './gitops-sync-source-fields.svelte';

	type GitOpsSyncFormProps = {
		open: boolean;
		syncToEdit: GitOpsSync | null;
		intent: 'backup' | 'schedule';
		environmentId: string;
		mode: GitOpsSyncMode;
		targetType?: string;
		projectId?: string;
		settings: Settings;
		onSubmit: (detail: { sync: GitOpsSyncCreate | GitOpsSyncUpdate; isEditMode: boolean }) => void;
	};

	let {
		open,
		syncToEdit,
		intent,
		environmentId = $bindable(),
		mode = $bindable(),
		targetType,
		projectId,
		settings,
		onSubmit
	}: GitOpsSyncFormProps = $props();

	const isEditMode = $derived(!!syncToEdit);
	let showFileBrowser = $state(false);
	let fileBrowserTarget = $state<GitOpsSyncBrowseTarget>('compose');
	const fileBrowserDescription = $derived.by(() => {
		switch (fileBrowserTarget) {
			case 'preDeployScript':
				return m.git_sync_browse_files_description_script();
			case 'override':
				return m.select_compose_override_file();
			default:
				return m.git_sync_browse_files_description();
		}
	});

	const canManageLifecycle = $derived(hasPermission('gitops:lifecycle', environmentId));
	const modeAllowed = $derived<Record<GitOpsSyncMode, boolean>>({
		deploy: true,
		backup: hasPermission('gitops:backup', environmentId),
		bidirectional: false
	});
	const hookConfigured = $derived(!!syncToEdit?.preDeployScriptPath?.trim());

	const composeFileFilter = (file: FileTreeNode) =>
		file.type === 'file' && (file.name.endsWith('.yml') || file.name.endsWith('.yaml'));

	function normalizeTargetType(value?: string | null): GitOpsSyncTargetType {
		return value === 'swarm_stack' || value === 'swarm_service' ? value : 'project';
	}

	function composePathFor(type: GitOpsSyncTargetType): string {
		return type === 'swarm_stack' ? 'compose.yml' : 'docker-compose.yml';
	}

	let selectedTargetType = $state<GitOpsSyncTargetType>(untrack(() => normalizeTargetType(syncToEdit?.targetType ?? targetType)));
	const isSwarmBundle = $derived(selectedTargetType !== 'project');

	const envFileName = '.env';
	const bytesPerMegabyte = 1024 * 1024;

	function bytesToMegabytesInternal(value: number | undefined, fallback: number): number {
		if (value === undefined) return fallback;
		return Math.round(value / bytesPerMegabyte);
	}

	function megabytesToBytesInternal(value: number): number {
		return value * bytesPerMegabyte;
	}

	const lifecycleEnabled = $derived(settings.lifecycleEnabled ?? false);

	function formValues(): z.infer<GitOpsSyncFormSchema> {
		return {
			name: syncToEdit?.name ?? '',
			projectId: syncToEdit?.projectId ?? (isSwarmBundle ? syncToEdit?.projectName : projectId) ?? '',
			repositoryId: syncToEdit?.repositoryId ?? '',
			branch: syncToEdit?.branch ?? 'main',
			composePath: syncToEdit?.composePath ?? composePathFor(selectedTargetType),
			composeOverridePath: syncToEdit?.composeOverridePath ?? '',
			envContent: syncToEdit?.envContent ?? '',
			backupDirectory: syncToEdit?.backupDirectory ?? '',
			backupPaths: syncToEdit?.backupPaths ?? [],
			includeEnvFile: syncToEdit?.backupPaths?.includes(envFileName) ?? false,
			backupOnSave: syncToEdit?.backupOnSave ?? false,
			syncDirectory: syncToEdit?.syncDirectory ?? false,
			pullImageAfterSync: syncToEdit?.pullImageAfterSync ?? false,
			redeployAfterSync: syncToEdit?.redeployAfterSync ?? false,
			maxSyncFiles: syncToEdit ? (syncToEdit.maxSyncFiles ?? 0) : (settings.gitSyncMaxFiles ?? 0),
			maxSyncTotalSizeMb: syncToEdit
				? bytesToMegabytesInternal(syncToEdit.maxSyncTotalSize, 0)
				: (settings.gitSyncMaxTotalSizeMb ?? 0),
			maxSyncBinarySizeMb: syncToEdit
				? bytesToMegabytesInternal(syncToEdit.maxSyncBinarySize, 0)
				: (settings.gitSyncMaxBinarySizeMb ?? 0),
			autoSync: syncToEdit?.autoSync ?? intent === 'schedule',
			syncInterval: syncToEdit?.syncInterval ?? 5,
			preDeployScriptPath: syncToEdit?.preDeployScriptPath ?? '',
			preDeployRunnerImage: syncToEdit
				? (syncToEdit.preDeployRunnerImage ?? '')
				: settings.lifecycleDefaultRunnerImage?.trim() || 'alpine:latest',
			preDeployTimeoutSec: syncToEdit?.preDeployTimeoutSec ?? 60,
			preDeployNetworkMode: syncToEdit?.preDeployNetworkMode ?? 'none',
			preDeployEnv: syncToEdit?.preDeployEnv ?? '',
			preDeployExtraMounts: syncToEdit?.preDeployExtraMounts ?? ''
		};
	}

	const form = createForm<GitOpsSyncFormSchema>(
		gitOpsSyncFormSchema(() => mode),
		untrack(formValues)
	);
	const inputs = form.inputs;

	const repositoriesQuery = createQuery(() => ({
		...gitRepositoryListQuery({ pagination: { page: 1, limit: 100 } }),
		enabled: open
	}));
	const repositories = $derived<GitRepository[]>(
		(repositoriesQuery.data?.data ?? []).filter(
			(repo) => repo.id === syncToEdit?.repositoryId || (repo.enabled && (repo.uses?.includes('backup') ?? true))
		)
	);
	const loadingRepositories = $derived(repositoriesQuery.isPending || repositoriesQuery.isFetching);

	const selectedRepository = $derived.by(() => {
		let repository = repositories.find((item) => item.id === inputs.repositoryId.value);
		if (!repository && !isEditMode && repositories.length === 1) repository = repositories[0];
		if (!repository) return undefined;
		return { value: repository.id, label: repository.name };
	});

	const branchesQuery = createQuery(() => {
		const repositoryId = selectedRepository?.value || '';
		return {
			...gitRepositoryBranchesQuery(repositoryId),
			enabled: open && !!repositoryId
		};
	});
	const branches = $derived<GitBranchInfo[]>(branchesQuery.data?.branches ?? []);
	const loadingBranches = $derived(!!selectedRepository?.value && (branchesQuery.isPending || branchesQuery.isFetching));

	function normalizeLifecycleNetworkModeInternal(value: string | undefined | null): string {
		return value?.trim() || 'none';
	}

	function existingLifecycleSnapshotInternal(sync: GitOpsSync | null) {
		return {
			scriptPath: sync?.preDeployScriptPath?.trim() ?? '',
			runnerImage: sync?.preDeployRunnerImage?.trim() ?? '',
			timeoutSec: sync?.preDeployTimeoutSec ?? 60,
			networkMode: normalizeLifecycleNetworkModeInternal(sync?.preDeployNetworkMode),
			env: sync?.preDeployEnv?.trim() ?? '',
			extraMounts: sync?.preDeployExtraMounts?.trim() ?? ''
		};
	}

	function shouldSubmitLifecycleFieldsInternal(data: z.infer<GitOpsSyncFormSchema>): boolean {
		if (!lifecycleEnabled || !canManageLifecycle || selectedTargetType !== 'project') {
			return false;
		}

		const scriptPath = data.preDeployScriptPath.trim();
		if (!isEditMode) {
			return scriptPath !== '';
		}

		const existing = existingLifecycleSnapshotInternal(syncToEdit);
		if (scriptPath === '' && existing.scriptPath === '') {
			return false;
		}

		return (
			scriptPath !== existing.scriptPath ||
			data.preDeployRunnerImage.trim() !== existing.runnerImage ||
			data.preDeployTimeoutSec !== existing.timeoutSec ||
			normalizeLifecycleNetworkModeInternal(data.preDeployNetworkMode) !== existing.networkMode ||
			data.preDeployEnv.trim() !== existing.env ||
			data.preDeployExtraMounts.trim() !== existing.extraMounts
		);
	}

	const selectedBranch = $derived.by(() => {
		const value = inputs.branch.value;
		if (isEditMode || branches.length === 0 || branches.some((branch) => branch.name === value)) return value;
		const fallback = branches.find((branch) => branch.isDefault) ?? (branches.length === 1 ? branches[0] : undefined);
		return fallback?.name ?? value;
	});

	const isBackupMode = $derived(mode === 'backup');
	const isBidirectionalMode = $derived(mode === 'bidirectional');
	const pushesToGit = $derived(mode !== 'deploy');

	const projectListOptions: SearchPaginationSortRequest = {
		pagination: { page: 1, limit: 200 },
		sort: { column: 'name', direction: 'asc' }
	};

	const projectsQuery = createQuery(() => ({
		queryKey: queryKeys.projects.list(environmentId, projectListOptions),
		queryFn: () => projectService.getProjectsForEnvironment(environmentId, projectListOptions),
		enabled: open
	}));

	const pushSyncListOptions: SearchPaginationSortRequest = {
		pagination: { page: 1, limit: -1 },
		filters: { mode: 'backup' }
	};

	const pushSyncsQuery = createQuery(() => ({
		queryKey: queryKeys.gitOpsSyncs.list(environmentId, pushSyncListOptions),
		queryFn: () => gitOpsSyncService.getSyncs(environmentId, pushSyncListOptions),
		enabled: open && pushesToGit && !isEditMode
	}));
	const pushedProjectIds = $derived(
		new Set((pushSyncsQuery.data?.data ?? []).map((sync) => sync.projectId).filter((id): id is string => !!id))
	);

	const canReadStacks = $derived(hasPermission('swarm-stacks:read', environmentId));
	const canReadServices = $derived(canReadStacks && hasPermission('swarm-services:read', environmentId));
	const workloadTypeOptions = $derived([
		{ value: 'project', label: m.project() },
		...(canReadStacks ? [{ value: 'swarm_stack', label: m.swarm_stack() }] : []),
		...(canReadServices ? [{ value: 'swarm_service', label: m.standalone_service() }] : [])
	]);
	const bundles = createQuery(() => ({
		queryKey: ['managed-storage', environmentId],
		queryFn: () => swarmService.getManagedStorage(environmentId),
		enabled: open && isBackupMode && isSwarmBundle && canReadStacks
	}));
	const bundleSourceOptions = $derived.by(() => {
		if (isEditMode) return [{ value: syncToEdit?.projectName ?? '', label: syncToEdit?.projectName ?? '' }];
		const usedSources = new Set(
			(pushSyncsQuery.data?.data ?? []).filter((sync) => sync.targetType === selectedTargetType).map((sync) => sync.projectName)
		);
		const names = selectedTargetType === 'swarm_stack' ? bundles.data?.stacks : bundles.data?.services;
		return (names ?? []).filter((name) => !usedSources.has(name)).map((name) => ({ value: name, label: name }));
	});
	const projects = $derived<Project[]>(projectsQuery.data?.data ?? []);
	const projectOptions = $derived(projects.map((project) => ({ value: project.id, label: project.name })));
	const backupProjectOptions = $derived(
		isEditMode
			? projectOptions
			: projects
					.filter((project) => !pushedProjectIds.has(project.id) && !(isBidirectionalMode && project.gitOpsManagedBy))
					.map((project) => ({ value: project.id, label: project.name }))
	);
	const backupSourceOptions = $derived(isSwarmBundle ? bundleSourceOptions : backupProjectOptions);
	const selectedProjectId = $derived.by(() => {
		const value = inputs.projectId.value;
		if (!pushesToGit || isEditMode || backupSourceOptions.some((option) => option.value === value)) return value;
		if (value) return '';
		return backupSourceOptions.length === 1 ? (backupSourceOptions[0]?.value ?? '') : '';
	});
	const selectedProject = $derived(projects.find((project) => project.id === selectedProjectId));
	const suggestedBackupDirectory = $derived.by(() => {
		if (!isSwarmBundle) return selectedProject?.name ?? '';
		if (!selectedProjectId) return '';
		const directory = selectedTargetType === 'swarm_stack' ? 'stacks' : 'services';
		return directory + '/' + selectedProjectId;
	});
	const effectiveBackupDirectory = $derived(inputs.backupDirectory.value.trim() || suggestedBackupDirectory);
	const hookBrowseRoot = $derived.by(() => {
		if (isBidirectionalMode) return effectiveBackupDirectory;
		const composePath = inputs.composePath.value;
		return composePath.includes('/') ? composePath.slice(0, composePath.lastIndexOf('/')) : '';
	});

	const workspaceFolders = useWorkspaceFolders({
		folderQuery: (path) => projectWorkspaceFolderQuery(environmentId, selectedProjectId, path),
		enabled: () => open && pushesToGit && !isSwarmBundle && !!selectedProjectId
	});
	const loadingWorkspace = $derived(
		!!selectedProjectId && (!!workspaceFolders.root?.isPending || !!workspaceFolders.root?.isFetching)
	);

	function isEnvFileInternal(name: string): boolean {
		const lowered = name.toLowerCase();
		return lowered === envFileName || lowered.startsWith('.env.') || lowered.endsWith('.env');
	}

	function isEnvPathInternal(path: string): boolean {
		return isEnvFileInternal(path.split('/').pop() ?? '');
	}

	const initialBackupPaths = $derived.by<ReadonlySet<string>>(() => {
		const stored = syncToEdit?.projectId === selectedProjectId ? (syncToEdit?.backupPaths ?? []) : [];
		return new Set(stored.filter((path) => path !== envFileName));
	});
	const selectionOverrides = new SvelteMap<string, SvelteSet<string>>();
	const selectedPaths = $derived<ReadonlySet<string>>(selectionOverrides.get(selectedProjectId) ?? initialBackupPaths);

	function editableSelectionInternal(): SvelteSet<string> {
		const existing = selectionOverrides.get(selectedProjectId);
		if (existing) return existing;
		const created = new SvelteSet(initialBackupPaths);
		selectionOverrides.set(selectedProjectId, created);
		return created;
	}

	function ancestorSelectedInternal(path: string): boolean {
		const segments = path.split('/');
		for (let index = 1; index < segments.length; index++) {
			if (selectedPaths.has(segments.slice(0, index).join('/'))) return true;
		}
		return false;
	}

	function isNodeCheckedInternal(node: WorkspaceDisplayEntry): boolean {
		if (selectedPaths.has(node.relativePath)) return true;
		if (!node.isDirectory && isEnvFileInternal(node.name)) return false;
		return ancestorSelectedInternal(node.relativePath);
	}

	function isNodeLockedInternal(node: WorkspaceDisplayEntry): boolean {
		if (!node.isDirectory && isEnvFileInternal(node.name)) return false;
		return ancestorSelectedInternal(node.relativePath);
	}

	function toggleNodeInternal(node: WorkspaceDisplayEntry, checked: boolean) {
		if (isNodeLockedInternal(node)) return;
		const selection = editableSelectionInternal();
		if (!checked) {
			selection.delete(node.relativePath);
			return;
		}
		selection.add(node.relativePath);
		if (!node.isDirectory) return;
		for (const path of selection) {
			if (path !== node.relativePath && path.startsWith(`${node.relativePath}/`) && !isEnvPathInternal(path)) {
				selection.delete(path);
			}
		}
	}

	const backupPaths = $derived(
		isBidirectionalMode
			? [...selectedPaths]
					.filter((path) => !isEnvPathInternal(path) || initialBackupPaths.has(path))
					.sort((a, b) => a.localeCompare(b))
			: [...selectedPaths, ...(inputs.includeEnvFile.value ? [envFileName] : [])].sort((a, b) => a.localeCompare(b))
	);
	const hasSelectedEnvFile = $derived(!isBidirectionalMode && [...selectedPaths].some((path) => isEnvPathInternal(path)));
	const workspaceFiles = $derived(
		isBidirectionalMode
			? workspaceFolders.files.filter(
					(entry) => entry.isDirectory || !isEnvFileInternal(entry.name) || initialBackupPaths.has(entry.relativePath)
				)
			: workspaceFolders.files
	);
	const backupNamePlaceholder = $derived(
		isBidirectionalMode
			? m.project_git_sync_name({ name: selectedProject?.name ?? '' })
			: m.project_backup_name({ name: isSwarmBundle ? selectedProjectId : (selectedProject?.name ?? '') })
	);
	const backupSummaryDestination = $derived(
		`${selectedRepository?.label ?? ''} · ${selectedBranch} / ${effectiveBackupDirectory}`
	);
	const showBackupSummary = $derived(!!selectedProject && !!selectedRepository && backupPaths.length > 0);

	function handleTargetTypeChange(value: GitOpsSyncTargetType) {
		const previousDefault = composePathFor(selectedTargetType);
		selectedTargetType = value;
		if (value === 'swarm_stack') inputs.projectId.value = '';
		if (inputs.composePath.value === previousDefault) {
			inputs.composePath.value = composePathFor(value);
		}
	}

	function buildBackupPayloadInternal(data: z.infer<GitOpsSyncFormSchema>): GitOpsSyncCreate | GitOpsSyncUpdate {
		const name = data.name.trim() || backupNamePlaceholder;
		const repositoryId = selectedRepository?.value || data.repositoryId;

		if (!isEditMode || !syncToEdit) {
			return {
				name,
				mode: 'backup',
				...(isSwarmBundle
					? { targetType: selectedTargetType, projectName: data.projectId }
					: { projectId: data.projectId, backupPaths, backupOnSave: data.backupOnSave }),
				repositoryId,
				branch: data.branch,
				backupDirectory: data.backupDirectory.trim(),
				runOnCreate: intent === 'backup',
				autoSync: data.autoSync,
				syncInterval: data.syncInterval
			};
		}

		const settings = changedFields(syncToEdit, {
			name,
			repositoryId,
			branch: data.branch,
			autoSync: data.autoSync,
			syncInterval: data.syncInterval
		});
		if (isSwarmBundle) return settings;
		return {
			...settings,
			...changedFields(
				{ ...syncToEdit, backupPaths: [...(syncToEdit.backupPaths ?? [])].sort((a, b) => a.localeCompare(b)) },
				{ backupOnSave: data.backupOnSave, backupPaths }
			)
		};
	}

	function applyLifecycleFieldsInternal(data: z.infer<GitOpsSyncFormSchema>, payload: GitOpsSyncCreate | GitOpsSyncUpdate) {
		if (!shouldSubmitLifecycleFieldsInternal(data)) return payload;
		return {
			...payload,
			preDeployScriptPath: data.preDeployScriptPath.trim(),
			preDeployRunnerImage: data.preDeployRunnerImage.trim(),
			preDeployTimeoutSec: data.preDeployTimeoutSec,
			preDeployNetworkMode: normalizeLifecycleNetworkModeInternal(data.preDeployNetworkMode),
			preDeployEnv: data.preDeployEnv.trim(),
			preDeployExtraMounts: data.preDeployExtraMounts.trim()
		};
	}

	function handleSubmit() {
		if (!isEditMode && !modeAllowed[mode]) return;
		if (isBidirectionalMode) return;
		if (selectedRepository) inputs.repositoryId.value = selectedRepository.value;
		inputs.branch.value = selectedBranch;
		if (pushesToGit) inputs.projectId.value = selectedProjectId;
		inputs.backupPaths.value = backupPaths;
		if (!isEditMode && pushesToGit && !inputs.backupDirectory.value.trim()) {
			inputs.backupDirectory.value = suggestedBackupDirectory;
		}
		const data = form.validate();
		if (!data) return;

		if (isBackupMode) {
			onSubmit({ sync: buildBackupPayloadInternal(data), isEditMode });
			return;
		}

		const fields: GitOpsSyncCreate = {
			name: data.name,
			repositoryId: selectedRepository?.value || data.repositoryId,
			branch: data.branch,
			composePath: data.composePath,
			composeOverridePath: data.composeOverridePath.trim(),
			envContent: data.envContent.trim(),
			targetType: selectedTargetType,
			projectName: selectedProject?.name ?? data.name,
			syncDirectory: data.syncDirectory,
			pullImageAfterSync: data.pullImageAfterSync,
			redeployAfterSync: data.redeployAfterSync,
			maxSyncFiles: data.maxSyncFiles,
			maxSyncTotalSize: megabytesToBytesInternal(data.maxSyncTotalSizeMb),
			maxSyncBinarySize: megabytesToBytesInternal(data.maxSyncBinarySizeMb),
			autoSync: data.autoSync,
			syncInterval: data.syncInterval
		};

		const payload: GitOpsSyncCreate | GitOpsSyncUpdate =
			isEditMode && syncToEdit
				? changedFields<GitOpsSyncUpdate, GitOpsSyncWritable>(
						{
							...syncToEdit,
							composeOverridePath: syncToEdit.composeOverridePath ?? '',
							envContent: syncToEdit.envContent ?? ''
						},
						fields
					)
				: { ...fields, ...(data.projectId ? { projectId: data.projectId } : {}) };

		onSubmit({ sync: applyLifecycleFieldsInternal(data, payload), isEditMode });
	}
</script>

{#snippet browseButton(target: GitOpsSyncBrowseTarget)}
	<Button
		type="button"
		variant="outline"
		size="icon"
		onclick={() => {
			fileBrowserTarget = target;
			showFileBrowser = true;
		}}
		disabled={!selectedRepository?.value || !selectedBranch}
		title={m.git_sync_browse_files_title()}
	>
		<FolderOpenIcon class="size-4" />
	</Button>
{/snippet}

{#snippet sourceFields(showComposePath: boolean)}
	<GitOpsSyncSourceFields
		{form}
		{repositories}
		{branches}
		{loadingBranches}
		{selectedRepository}
		{selectedBranch}
		{showComposePath}
		composePlaceholder={composePathFor(selectedTargetType)}
		{browseButton}
	/>
{/snippet}

{#snippet composeBadge(file: FileTreeNode)}
	{#if composeFileFilter(file)}
		<span class="ml-auto rounded-xl bg-primary/10 px-2 py-0.5 text-xs text-primary">
			{m.compose()}
		</span>
	{/if}
{/snippet}

{#snippet composeFooterHint()}
	<p class="text-xs text-muted-foreground">{m.git_sync_browse_hint()}</p>
{/snippet}

{#if loadingRepositories}
	<div class="flex items-center justify-center py-8">
		<Spinner class="size-6" />
	</div>
{:else}
	<form id="sync-form" onsubmit={preventDefault(handleSubmit)} class="grid gap-5 py-2">
		{#if !isEditMode}
			<EnvironmentDestinationSelect
				bind:value={environmentId}
				environments={readableEnvironments('gitops:backup')}
				permission="gitops:create"
				variant="field"
			/>
		{/if}
		{#if pushesToGit}
			<GitOpsSyncBackupFields
				{isSwarmBundle}
				{selectedTargetType}
				{workloadTypeOptions}
				onWorkloadTypeChange={(value) => {
					selectedTargetType = value;
					inputs.projectId.value = '';
					inputs.includeEnvFile.value = false;
				}}
				bundleLoadError={isSwarmBundle ? bundles.error : null}
				{form}
				bidirectional={isBidirectionalMode}
				{isEditMode}
				showTriggers={isEditMode || intent === 'schedule'}
				{selectedProjectId}
				{backupSourceOptions}
				{backupNamePlaceholder}
				{suggestedBackupDirectory}
				{workspaceFiles}
				loadedFolders={workspaceFolders.loaded}
				onOpenFolder={workspaceFolders.load}
				{loadingWorkspace}
				isNodeChecked={isNodeCheckedInternal}
				isNodeLocked={isNodeLockedInternal}
				onToggleNode={toggleNodeInternal}
				isEnvFile={isEnvFileInternal}
				{hasSelectedEnvFile}
				{backupPaths}
				{showBackupSummary}
				{backupSummaryDestination}
				source={sourceFields}
			/>
		{/if}
		{#if !isBackupMode}
			<GitOpsSyncFormFields
				{form}
				bidirectional={isBidirectionalMode}
				{isEditMode}
				{selectedTargetType}
				onTargetTypeChange={handleTargetTypeChange}
				{projectOptions}
				lockSyncDirectory={!canManageLifecycle && hookConfigured}
				{lifecycleEnabled}
				{canManageLifecycle}
				{hookConfigured}
				source={sourceFields}
				{browseButton}
			/>
		{/if}
	</form>
{/if}

{#if showFileBrowser}
	<RepositoryFilePicker
		onCancel={() => (showFileBrowser = false)}
		repositoryId={selectedRepository?.value || ''}
		branch={selectedBranch}
		description={fileBrowserDescription}
		rootPath={fileBrowserTarget === 'preDeployScript' ? hookBrowseRoot : ''}
		fileFilter={fileBrowserTarget === 'preDeployScript' ? undefined : composeFileFilter}
		fileBadge={fileBrowserTarget === 'preDeployScript' ? undefined : composeBadge}
		footerHint={fileBrowserTarget === 'preDeployScript' ? undefined : composeFooterHint}
		onSelect={(path) => {
			showFileBrowser = false;
			switch (fileBrowserTarget) {
				case 'preDeployScript':
					inputs.preDeployScriptPath.value = path;
					break;
				case 'override':
					inputs.composeOverridePath.value = path;
					break;
				default:
					inputs.composePath.value = path;
			}
		}}
	/>
{/if}
