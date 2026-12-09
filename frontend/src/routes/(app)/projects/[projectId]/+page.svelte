<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';
	import { PersistedState, watch } from 'runed';
	import { onMount, tick, untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { z } from 'zod/v4';

	import type { ActionButton } from '#lib/components/action-button-group/types.js';
	import ActionButtons from '#lib/components/action-buttons.svelte';
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as ArcaneTooltip from '#lib/components/arcane-tooltip/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import ComposeFileEditorPanel from '#lib/components/compose-file-editor-panel.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import SaveAsTemplate from '#lib/components/dialogs/save-as-template.svelte';
	import EditorTabStrip from '#lib/components/editor-tab-strip.svelte';
	import IconImage from '#lib/components/icon-image.svelte';
	import ProjectTagEditor from '#lib/components/project-tag-editor.svelte';
	import ProjectUpdateItem from '#lib/components/project-update-item.svelte';
	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import { KeyValueCard } from '#lib/components/resource-detail/index.js';
	import PageCard from '#lib/components/resource-detail/page-card.svelte';
	import SourceDocument from '#lib/components/resource-detail/source-document.svelte';
	import StackSecretEditor from '#lib/components/swarm/stack-secret-editor.svelte';
	import { type TabItem } from '#lib/components/tab-bar/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { useEnvironmentSettings } from '#lib/hooks/use-environment-settings.svelte.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import { useWorkspaceFolders } from '#lib/hooks/use-workspace-folders.svelte.js';
	import {
		ArrowLeftIcon,
		ArrowDownIcon,
		ArrowRightIcon,
		CreateFileIcon,
		TrashIcon,
		ProjectsIcon,
		ContainersIcon,
		NetworksIcon,
		VolumesIcon,
		ConfigsIcon,
		SecretsIcon,
		LogsIcon,
		FileTextIcon,
		AlertIcon,
		GlobeIcon,
		CodeIcon,
		ArrowsUpDownIcon,
		SearchIcon,
		ResetIcon,
		OverviewIcon,
		ConfigurationIcon
	} from '#lib/icons/index.js';
	import ResourceDetailLayout from '#lib/layouts/resource-detail-layout.svelte';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { projectWorkspaceFolderQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import { projectWorkspaceService } from '#lib/services/project-workspace-service.js';
	import type { Project, ProjectIncludeFile, ProjectTagColor } from '#lib/types/project.js';
	import type { ProjectUpdate, ProjectWritable } from '#lib/types/ui/project.js';
	import type { ProjectEditorLayout } from '#lib/types/user.js';
	import type { WorkspaceFileChange, WorkspaceFileContent } from '#lib/types/workspace.js';
	import { cn } from '#lib/utils.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { extractApiErrorMessage, handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import {
		composeTreeSplitProps,
		extractComposeYamlName,
		projectEditorLayoutPreference,
		resolveProjectEditorLayout,
		type ProjectEditorLayoutMode
	} from '#lib/utils/compose-flow.js';
	import { getStatusVariant, getThemedIconUrl } from '#lib/utils/docker.js';
	import { environmentName, listScopes, readableEnvironments } from '#lib/utils/environments.js';
	import { formatOptionalDateTime } from '#lib/utils/formatting.js';
	import { capitalizeFirstLetter, withOccurrenceKeys } from '#lib/utils/formatting.js';
	import { toGitRouteUrl, toSafeHref } from '#lib/utils/navigation.js';
	import { changedFields } from '#lib/utils/payload.js';
	import { projectContainerCounts } from '#lib/utils/project-container-counts.js';
	import { previousResourcePath, resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { createForm } from '#lib/utils/settings.svelte.js';
	import { globalVariablesToMap } from '#lib/utils/template-load.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { composeTemplateFilePaths, encodeTemplateFile, reusableComposeSource } from '#lib/utils/typed-template.js';
	import { summarizeUpdateCheckResult } from '#lib/utils/update-actions.js';
	import { projectOnboardHref } from '#lib/utils/workload-source.js';
	import {
		isSopsWorkspaceFile,
		buildWorkspaceMultipartUpdate,
		isWorkspaceFileSelectionUnder,
		planWorkspaceFileMove,
		workspaceFileBasename,
		workspaceFileLanguage,
		workspaceFilePathMatches,
		workspaceFileServerPath,
		remapWorkspaceFileRecord,
		remapSelectedWorkspaceFileKey,
		removeWorkspaceFileRecord,
		readWorkspaceUpload,
		workspaceReadOnlyMessage,
		type WorkspaceDisplayEntry
	} from '#lib/utils/workspace-files.js';

	import EditableName from '../components/editable-name.svelte';
	import ProjectAttachedResources from '../components/project-attached-resources.svelte';
	import ProjectContainersPanel from '../components/project-containers-panel.svelte';
	import ProjectFileResources from '../components/project-file-resources.svelte';
	import ProjectsLogsPanel from '../components/project-logs-panel.svelte';
	import {
		planProjectWorkspaceFileCreate,
		planProjectWorkspaceFileRename,
		validateProjectWorkspaceFileName
	} from '../components/project-workspace-utils';
	import { fetchProjectTags, type ProjectTagOptions } from '../projects-table.helpers';

	let { data } = $props();
	let projectId = $derived(data.projectId);
	const queryClient = useQueryClient();

	const isLoading = $state({
		deploying: false,
		stopping: false,
		restarting: false,
		removing: false,
		importing: false,
		redeploying: false,
		destroying: false,
		pulling: false,
		saving: false,
		archiving: false
	});

	const envId = $derived(data.envId);
	const viewOnly = $derived(page.url.searchParams.get('viewOnly') === '1');
	const storageFile = $derived(page.url.searchParams.get('workspaceFile'));
	const focusedFrom = $derived(page.url.searchParams.get('focusedFrom'));
	const focusedFile = $derived(focusedFrom === 'configs' || focusedFrom === 'secrets' ? storageFile : null);
	const focusedBack = $derived.by(() => {
		const url = new URL(page.url.href);
		url.searchParams.delete('workspaceFile');
		url.searchParams.delete('focusedFrom');
		url.searchParams.set('tab', focusedFrom ?? 'compose');
		return url.pathname + url.search;
	});
	const canUpdateProject = $derived(!viewOnly && !data.project.isDiscovered && hasPermission('projects:update', envId));
	const canArchiveProject = $derived(hasPermission('projects:archive', envId));
	const canListContainers = $derived(hasPermission('containers:list', envId));

	let includeFilesState = $state<Record<string, string>>({});
	let loadedIncludeFileContents = $state<Record<string, string>>({});
	let loadedDirectoryFileContents = $state<Record<string, string>>({});
	let projectWorkspaceChanges = $state<WorkspaceFileChange[]>([]);
	let projectWorkspaceContents = $state<Record<string, string>>({});
	let loadedProjectWorkspaceContents = $state<Record<string, string>>({});
	let projectWorkspaceLoadErrors = $state<Record<string, string>>({});
	let projectWorkspaceLoading = $state<Record<string, boolean>>({});
	let projectWorkspaceFileMetadata = $state<Record<string, WorkspaceFileContent>>({});
	let projectWorkspaceStagedFiles = $state<Record<string, File>>({});
	let projectWorkspaceStagedUploadedText = $state<Record<string, string>>({});
	let projectWorkspaceFilePromises: Record<string, Promise<ProjectIncludeFile | WorkspaceFileContent> | undefined> = {};
	const globalVariableMap = $derived(globalVariablesToMap(data.globalVariables));
	const projectSettings = useEnvironmentSettings(() => envId);
	const projectWorkspaceMaxFileSizeMb = $derived(projectSettings.current?.values.projectWorkspaceMaxFileSizeMb ?? 10);

	const projectDetailQuery = createQuery(() => ({
		queryKey: queryKeys.projects.detail(envId, projectId),
		queryFn: () => projectService.getProjectForEnvironment(envId, projectId),
		initialData: data.project,
		refetchOnMount: (query) => query.state.isInvalidated
	}));
	const projectTagsQuery = createQuery(() => ({
		queryKey: queryKeys.projects.tags(envId),
		queryFn: () => fetchProjectTags([{ id: envId, name: environmentName(envId) }])
	}));
	const availableProjectTags = $derived(projectTagsQuery.data?.tags ?? []);

	async function handleProjectTagToggle(name: string, attached: boolean, color: ProjectTagColor) {
		const response = await projectService.updateProjectTag(projectId, name, attached, color, envId);
		queryClient.setQueryData<Project>(queryKeys.projects.detail(envId, projectId), (current) =>
			current ? { ...current, tags: response.tags } : current
		);
		if (attached) {
			queryClient.setQueryData<ProjectTagOptions>(
				queryKeys.projects.tags(envId),
				(current = { tags: [], failedEnvironments: [] }) =>
					current.tags.some((tag) => tag.name === name)
						? current
						: {
								...current,
								tags: [...current.tags, { name, color }].sort((a, b) => a.name.localeCompare(b.name))
							}
			);
		}
		return response.tags;
	}

	const projectWorkspaceFolders = useWorkspaceFolders({
		folderQuery: (path) => projectWorkspaceFolderQuery(envId, projectId, path),
		enabled: () => !!projectId && !data.project.isDiscovered,
		changes: () => projectWorkspaceChanges
	});

	const formSchema = z.object({
		name: z.string().min(1, m.compose_project_name_required()),
		composeContent: z.string().refine((value) => value.trim().length > 0, m.compose_content_is_required()),
		envContent: z.string().optional().default(''),
		overrideContent: z.string().optional().default('')
	});

	const initialFormData = untrack(() => ({
		name: data.editorState.originalName,
		composeContent: data.editorState.originalComposeContent,
		envContent: data.editorState.originalEnvContent || '',
		overrideContent: data.editorState.originalOverrideContent || ''
	}));

	const form = createForm<typeof formSchema>(formSchema, initialFormData, {
		preserveWhitespace: ['composeContent', 'envContent', 'overrideContent']
	});
	let inputs = $derived(form.inputs);

	function withLoadedProjectIncludeContent(details: Project | null | undefined): Project | null {
		if (!details) return null;

		return {
			...details,
			includeFiles: (details.includeFiles ?? []).map((file) => ({
				...file,
				content: file.content ?? loadedIncludeFileContents[file.relativePath]
			}))
		};
	}

	const project = $derived.by(() => {
		const detail = projectDetailQuery.data ?? data.project;
		if (!detail) return null;
		return withLoadedProjectIncludeContent(detail);
	});
	watch(
		() => project?.includeFiles,
		(includeFiles) => {
			if (!includeFiles) return;
			projectWorkspaceFolders.reveal(
				includeFiles.map((file) => file.relativePath).filter((relativePath) => !relativePath.startsWith('../'))
			);
		}
	);
	const serverName = $derived(project?.name ?? '');
	const serverComposeContent = $derived(project?.composeContent ?? '');
	const serverEnvContent = $derived(project?.envContent ?? '');

	const configurationError = $derived(project?.configurationError);
	const composeActionsBlocked = $derived(!!configurationError?.blocksOperations);
	const configurationErrorMessage = $derived.by(() => {
		if (!configurationError) return undefined;
		const params = {
			path: configurationError.path,
			uid: configurationError.uid,
			gid: configurationError.gid
		};
		return configurationError.blocksOperations ? m.env_file_unreadable_blocked(params) : m.env_file_unreadable_ignored(params);
	});
	const serverOverrideContent = $derived(project?.overrideContent ?? '');
	const serverIncludeFiles = $derived.by(() =>
		Object.fromEntries(
			(project?.includeFiles ?? []).flatMap((file) =>
				file.content === undefined ? [] : [[file.relativePath, file.content] as const]
			)
		)
	);
	const projectWorkspaceEntries = $derived.by(() =>
		projectWorkspaceFolders.displayFiles.map((file) => {
			const metadata = projectWorkspaceFileMetadata[file.relativePath];
			const editable = metadata?.editable ?? file.editable;
			return {
				...file,
				editable,
				readOnlyReason: metadata?.readOnlyReason ?? file.readOnlyReason,
				locked: !file.isDirectory && editable === false
			};
		})
	);
	const projectWorkspacePaths = $derived.by(() => new Set(projectWorkspaceEntries.map((file) => file.relativePath)));
	const changedProjectWorkspacePaths = $derived.by(() =>
		Object.keys(projectWorkspaceContents).filter(
			(relativePath) => projectWorkspaceContents[relativePath] !== loadedProjectWorkspaceContents[relativePath]
		)
	);

	const composeYamlName = $derived(extractComposeYamlName(inputs.composeContent.value));
	// The compose file's top-level `name:` is authoritative; surface it as the
	// effective name without writing to form state reactively.
	const effectiveName = $derived(composeYamlName ?? inputs.name.value);
	const nameHasChanges = $derived(!composeYamlName && inputs.name.value !== serverName);

	const gitOwnsFiles = $derived(!!project?.gitOpsManagedBy);
	const nameDisabledMessage = $derived.by(() => {
		if (composeYamlName) return m.compose_project_name_defined_in_yaml();
		return undefined;
	});
	let hasBuildDirective = $derived(!!project?.hasBuildDirective);

	let canEditName = $derived(
		canUpdateProject &&
			!project?.isArchived &&
			!project?.gitOpsManagedBy &&
			!isLoading.saving &&
			!composeYamlName &&
			project?.status !== 'running' &&
			project?.status !== 'partially running'
	);
	let canEditCompose = $derived(canUpdateProject && !project?.isArchived && !gitOwnsFiles && !composeActionsBlocked);
	let canEditOverride = $derived(canUpdateProject && !project?.isArchived && !gitOwnsFiles && !composeActionsBlocked);
	let canEditEnv = $derived(canUpdateProject && !project?.isArchived && !configurationError);
	let canEditProjectWorkspace = $derived(canUpdateProject && !project?.isArchived);
	let composeFileName = $derived(project?.composeFileName || 'compose.yaml');
	let composeFiles = $derived(project?.composeFiles ?? []);
	let overrideEditorRequested = $state(false);
	let overrideExists = $derived(!!project?.overrideFileName);
	let overrideFileName = $derived(project?.overrideFileName || 'compose.override.yaml');
	let overrideActive = $derived(overrideExists || overrideEditorRequested);
	let envEditorRequested = $state(false);
	let envExists = $derived(!!project?.envFileExists);
	let envActive = $derived(envExists || envEditorRequested);
	let canRemoveEnv = $derived(canEditEnv && !gitOwnsFiles);

	const overrideWorkspaceRows = $derived.by(() => {
		if (overrideActive) {
			return [
				{
					key: 'override',
					label: overrideFileName,
					iconClass: 'text-purple',
					locked: true,
					menuItems: [
						{
							visible: canEditOverride,
							id: 'remove',
							label: m.compose_override_remove(),
							icon: TrashIcon,
							destructive: true,
							onSelect: () => confirmRemoveFile(overrideFileName, handleRemoveOverride)
						}
					].filter((item) => item.visible)
				}
			];
		}
		return [];
	});
	const envWorkspaceRows = $derived.by(() => {
		if (envActive) {
			return [
				{
					key: 'env',
					label: '.env',
					iconClass: 'text-success',
					menuItems: [
						{
							visible: canRemoveEnv,
							id: 'remove',
							label: m.common_delete(),
							icon: TrashIcon,
							destructive: true,
							onSelect: () => confirmRemoveFile('.env', handleRemoveEnv)
						}
					].filter((item) => item.visible)
				}
			];
		}
		return [];
	});
	const projectWorkspaceRootMenuItems = $derived(
		[
			{
				visible: canEditOverride && !overrideActive,
				id: 'add-override',
				label: m.compose_override_add(),
				icon: CreateFileIcon,
				onSelect: handleAddOverride
			},
			{
				visible: canEditEnv && !envActive,
				id: 'add-env',
				label: m.add_env_file(),
				icon: CreateFileIcon,
				onSelect: handleAddEnv
			}
		].filter((item) => item.visible)
	);
	const projectWorkspaceLeadingRows = $derived([
		{
			key: 'compose',
			label: composeFileName,
			iconClass: 'text-info',
			locked: true
		},
		...overrideWorkspaceRows,
		...envWorkspaceRows
	]);
	let archiveRequiresStopped = $derived(
		!!project &&
			!project.isArchived &&
			(Number(project.runningCount) > 0 ||
				project.status === 'running' ||
				project.status === 'partially running' ||
				project.status === 'deploying' ||
				project.status === 'restarting')
	);

	let autoScrollStackLogs = $state(true);

	type ProjectTab = 'overview' | 'containers' | 'compose' | 'deploy' | 'networks' | 'volumes' | 'configs' | 'secrets' | 'logs';
	let selectedTab = $state<ProjectTab>('overview');
	let userSelectedTabProjectId: string | null = null;
	let composeOpen = $state(true);
	let envOpen = $state(true);
	let overrideOpen = $state(false);
	let overrideOutlineOpen = $state(false);
	let overrideDiffOpen = $state(false);
	let overrideCommandPaletteOpen = $state(false);
	let includeFilesPanelStates = $state<Record<string, boolean>>({});
	let selectedFilePreference = $state<'compose' | 'env' | 'override' | string>('compose');
	let openTabsPreference = $state<string[]>(['compose']);
	let treeOutlineOpen = $state(false);
	let treeDiffOpen = $state(false);
	let treeCommandPaletteOpen = $state(false);
	let layoutMode = $state<ProjectEditorLayoutMode>('classic');
	let selectedIncludeTabPreference = $state<string | null>(null);
	let treePaneWidth = $state<number | null>(null);
	let composeSplitWidth = $state<number | null>(null);
	const minComposePaneWidth = 360;
	const minEnvPaneWidth = 280;

	let composeHasErrors = $state(false);
	let overrideHasErrors = $state(false);
	let envHasErrors = $state(false);
	let includeFilesHasErrors = $state<Record<string, boolean>>({});
	let projectWorkspaceHasErrors = $state<Record<string, boolean>>({});
	let composeValidationReady = $state(false);
	let overrideValidationReady = $state(false);
	let envValidationReady = $state(false);
	let includeFilesValidationReady = $state<Record<string, boolean>>({});
	let projectWorkspaceValidationReady = $state<Record<string, boolean>>({});
	const includeFilePaths = $derived.by(() => new Set((project?.includeFiles ?? []).map((file) => file.relativePath)));
	const directoryFilePaths = $derived.by(() => new Set(projectWorkspaceEntries.map((file) => file.relativePath)));
	const selectedFile = $derived.by(() => {
		const current = selectedFilePreference;
		if (current === 'override') return overrideActive ? 'override' : 'compose';
		if (current === 'env') return envActive ? 'env' : 'compose';
		if (current === 'compose') return current;
		if (current.startsWith('file:')) {
			const relativePath = current.slice(5);
			return projectWorkspacePaths.has(relativePath) ? current : 'compose';
		}
		if (current.startsWith('dir:')) {
			return directoryFilePaths.has(current.slice(4)) ? current : 'compose';
		}
		return includeFilePaths.has(current) ? current : 'compose';
	});
	const selectedProjectWorkspacePath = $derived(selectedFile.startsWith('file:') ? selectedFile.slice(5) : '');
	const selectedProjectWorkspaceEntry = $derived.by(() =>
		selectedProjectWorkspacePath
			? projectWorkspaceEntries.find((file) => file.relativePath === selectedProjectWorkspacePath)
			: undefined
	);
	const selectedProjectWorkspaceMetadata = $derived(
		selectedProjectWorkspacePath ? projectWorkspaceFileMetadata[selectedProjectWorkspacePath] : undefined
	);
	const openTabs = $derived.by(() => {
		const valid = openTabsPreference.filter((key) => {
			if (key === 'compose') return true;
			if (key === 'env') return envActive;
			// Drop a lingering override tab once the override is gone (e.g. deleted
			// via a blank save) and no add is in progress.
			if (key === 'override') return overrideActive;
			if (!key.startsWith('file:')) return false;
			// fallow-ignore-next-line code-duplication -- workspace-entry predicate; script-level, diverges per page
			const entry = projectWorkspaceEntries.find((file) => file.relativePath === key.slice(5));
			return !!entry && !entry.isDirectory;
		});
		return valid.length > 0 ? valid : ['compose'];
	});
	const activeTreeTab = $derived(openTabs.includes(selectedFile) ? selectedFile : (openTabs[0] ?? 'compose'));
	const treeTabIconClass: Record<string, string> = {
		compose: 'text-info',
		override: 'text-purple',
		env: 'text-success'
	};
	const treeTabs = $derived(
		openTabs.map((key) => ({
			key,
			label: treeTabLabel(key),
			title: treeTabTitle(key),
			iconClass: treeTabIconClass[key] ?? 'text-muted-foreground',
			pending: treeTabPending(key)
		}))
	);
	const selectedIncludeTab = $derived.by(() => {
		if (!selectedIncludeTabPreference) return null;
		if (includeFilePaths.has(selectedIncludeTabPreference)) return selectedIncludeTabPreference;
		if (directoryFilePaths.has(selectedIncludeTabPreference)) return selectedIncludeTabPreference;
		return null;
	});
	let composeHasChanges = $derived(inputs.composeContent.value !== serverComposeContent);
	let overrideHasChanges = $derived(inputs.overrideContent.value !== serverOverrideContent);
	let envHasChanges = $derived(!configurationError && inputs.envContent.value !== serverEnvContent);
	let changedIncludeFilePaths = $derived.by(() =>
		Object.keys(includeFilesState).filter((relativePath) => includeFilesState[relativePath] !== serverIncludeFiles[relativePath])
	);
	const dirtyFileKeys = $derived(
		new Set([
			...(composeHasChanges ? ['compose'] : []),
			...(overrideHasChanges ? ['override'] : []),
			...(envHasChanges ? ['env'] : []),
			...changedIncludeFilePaths.map((relativePath) => `file:${relativePath}`),
			...changedProjectWorkspacePaths.map((relativePath) => `file:${relativePath}`)
		])
	);
	let hasChanges = $derived(nameHasChanges || dirtyFileKeys.size > 0 || projectWorkspaceChanges.length > 0);

	let hasAnyErrors = $derived(
		(composeHasChanges && (!composeValidationReady || composeHasErrors)) ||
			(overrideHasChanges && (!overrideValidationReady || overrideHasErrors)) ||
			(envHasChanges && (!envValidationReady || envHasErrors)) ||
			changedIncludeFilePaths.some(
				(relativePath) => !includeFilesValidationReady[relativePath] || !!includeFilesHasErrors[relativePath]
			)
	);

	let canSave = $derived(canUpdateProject && !project?.isArchived && hasChanges && !hasAnyErrors && !composeActionsBlocked);

	const canViewProjectLogs = $derived(hasPermission('projects:logs', envId) && !project?.isDiscovered);

	const tabItems = $derived<TabItem[]>(
		[
			{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
			{ value: 'deploy', label: m.deploy(), icon: ConfigurationIcon },
			...(!project?.isDiscovered && (viewOnly || page.url.searchParams.get('tab') === 'compose')
				? [{ value: 'compose', label: m.compose(), icon: ConfigurationIcon }]
				: []),
			...(canListContainers ? [{ value: 'containers', label: m.containers(), icon: ContainersIcon }] : []),
			...(canListContainers && hasPermission('networks:list', envId)
				? [{ value: 'networks', label: m.resource_networks_cap(), icon: NetworksIcon }]
				: []),
			...(canListContainers && hasPermission('volumes:list', envId)
				? [{ value: 'volumes', label: m.resource_volumes_cap(), icon: VolumesIcon }]
				: []),
			...(!project?.isDiscovered
				? [
						{ value: 'configs', label: m.swarm_configs_title(), icon: ConfigsIcon },
						{ value: 'secrets', label: m.swarm_secrets_title(), icon: SecretsIcon }
					]
				: []),
			...(canViewProjectLogs ? [{ value: 'logs', label: m.common_logs(), icon: LogsIcon }] : [])
		].filter((tab) => !viewOnly || project?.isDiscovered || tab.value === 'compose')
	);

	let nameInputRef = $state<HTMLInputElement | null>(null);

	type ComposeUIPrefs = {
		tab: 'overview' | 'containers' | 'compose' | 'deploy' | 'networks' | 'volumes' | 'configs' | 'secrets' | 'logs';
		composeOpen: boolean;
		overrideOpen: boolean;
		envOpen: boolean;
		autoScroll: boolean;
		layoutMode: ProjectEditorLayoutMode;
		layoutPreference?: ProjectEditorLayout;
		selectedFile?: 'compose' | 'env' | 'override' | string;
		openTabs?: string[];
	};

	type RebaseEditorDraftOptions = {
		preserveEditableDrafts?: boolean;
		preserveProjectWorkspaceContents?: boolean;
		clearLoadedFileCache?: boolean;
	};

	type RefreshProjectDetailsOptions = RebaseEditorDraftOptions & {
		forceRebaseDraft?: boolean;
	};

	const defaultComposeUIPrefs: ComposeUIPrefs = {
		tab: 'overview',
		composeOpen: true,
		overrideOpen: false,
		envOpen: true,
		autoScroll: true,
		layoutMode: 'classic',
		selectedFile: 'compose',
		openTabs: ['compose']
	};

	let prefs: PersistedState<ComposeUIPrefs> | null = null;
	let lastPrefsProjectId = $state<string | null>(null);
	const urlTab = useUrlTab<ProjectTab>({
		validTabs: () => [...tabItems.map((tab) => tab.value as ProjectTab), ...(!project?.isDiscovered ? ['compose' as const] : [])],
		defaultTab: () => 'overview',
		aliases: () => ({ services: 'containers', backup: 'overview' }),
		ready: () => lastPrefsProjectId === project?.id
	});

	function ensureIncludeFileUiState(relativePath: string) {
		if (includeFilesPanelStates[relativePath] === undefined) {
			includeFilesPanelStates = {
				...includeFilesPanelStates,
				[relativePath]: true
			};
		}
		if (includeFilesHasErrors[relativePath] === undefined) {
			includeFilesHasErrors = {
				...includeFilesHasErrors,
				[relativePath]: false
			};
		}
		if (includeFilesValidationReady[relativePath] === undefined) {
			includeFilesValidationReady = {
				...includeFilesValidationReady,
				[relativePath]: false
			};
		}
	}

	function ensureProjectWorkspaceUiState(relativePath: string) {
		if (projectWorkspaceHasErrors[relativePath] === undefined) {
			projectWorkspaceHasErrors = {
				...projectWorkspaceHasErrors,
				[relativePath]: false
			};
		}
		if (projectWorkspaceValidationReady[relativePath] === undefined) {
			projectWorkspaceValidationReady = {
				...projectWorkspaceValidationReady,
				[relativePath]: true
			};
		}
	}

	function getProjectIncludeFileContents(details: Project | null | undefined): Record<string, string> {
		return Object.fromEntries(
			(details?.includeFiles ?? []).flatMap((file) =>
				file.content === undefined ? [] : [[file.relativePath, file.content] as const]
			)
		);
	}

	function getDirtyIncludeDrafts(): Record<string, string> {
		return Object.fromEntries(
			Object.entries(includeFilesState).filter(([relativePath, content]) => content !== serverIncludeFiles[relativePath])
		);
	}

	function clearLoadedProjectWorkspaceCache() {
		loadedIncludeFileContents = {};
		loadedDirectoryFileContents = {};
		loadedProjectWorkspaceContents = {};
		projectWorkspaceContents = {};
		projectWorkspaceLoadErrors = {};
		projectWorkspaceLoading = {};
		projectWorkspaceFileMetadata = {};
		projectWorkspaceFilePromises = {};
	}

	function rebaseEditorDraft(details: Project, options: RebaseEditorDraftOptions = {}) {
		const envDraft = inputs.envContent.value;
		const shouldPreserveEnvDraft = options.preserveEditableDrafts === true && envDraft !== serverEnvContent;
		const dirtyIncludeDrafts = options.preserveEditableDrafts === true ? getDirtyIncludeDrafts() : {};

		if (options.clearLoadedFileCache === true) {
			clearLoadedProjectWorkspaceCache();
		}

		const normalizedProject = withLoadedProjectIncludeContent(details);
		if (!normalizedProject) return;
		const savedProjectWorkspaceContents =
			options.preserveProjectWorkspaceContents === true ? { ...projectWorkspaceContents } : { ...loadedProjectWorkspaceContents };

		inputs.name.value = normalizedProject.name || '';
		inputs.composeContent.value = normalizedProject.composeContent || '';
		inputs.overrideContent.value = normalizedProject.overrideContent || '';
		inputs.envContent.value = shouldPreserveEnvDraft ? envDraft : normalizedProject.envContent || '';
		projectWorkspaceChanges = [];
		projectWorkspaceContents = savedProjectWorkspaceContents;
		projectWorkspaceHasErrors = Object.fromEntries(
			Object.keys(savedProjectWorkspaceContents).map((relativePath) => [relativePath, false])
		);
		projectWorkspaceValidationReady = Object.fromEntries(
			Object.keys(savedProjectWorkspaceContents).map((relativePath) => [relativePath, true])
		);
		projectWorkspaceLoadErrors = {};
		projectWorkspaceLoading = {};

		const freshIncludeFiles = getProjectIncludeFileContents(normalizedProject);
		includeFilesState = {
			...freshIncludeFiles,
			...Object.fromEntries(
				Object.entries(dirtyIncludeDrafts).filter(([relativePath]) =>
					(normalizedProject.includeFiles ?? []).some((file) => file.relativePath === relativePath)
				)
			)
		};
	}

	async function syncProjectQueries(updatedProject: Project) {
		const currentEnvId = envId;

		// The save response is slim (no directory walks), so merge it into the
		// cached detail instead of replacing it wholesale.
		queryClient.setQueryData(
			queryKeys.projects.detail(currentEnvId, updatedProject.id),
			(old: Project | undefined) => ({ ...old, ...updatedProject }) as Project
		);
		await Promise.all(
			listScopes([currentEnvId]).flatMap((scope) => [
				queryClient.invalidateQueries({
					queryKey: queryKeys.projects.listPrefix(scope)
				}),
				queryClient.invalidateQueries({
					queryKey: queryKeys.projects.statusCounts(scope)
				})
			])
		);
	}

	const checkProjectUpdatesMutation = createMutation(() => ({
		mutationKey: queryKeys.projects.detailCheckUpdates(envId, projectId),
		mutationFn: () => projectService.checkUpdates(projectId, envId),
		onSuccess: async (result) => {
			const currentEnvId = envId;
			summarizeUpdateCheckResult(result);
			await Promise.all([
				refreshProjectDetails(),
				...listScopes([currentEnvId]).flatMap((scope) => [
					queryClient.invalidateQueries({
						queryKey: queryKeys.projects.listPrefix(scope)
					}),
					queryClient.invalidateQueries({
						queryKey: queryKeys.projects.statusCounts(scope)
					})
				])
			]);
		},
		onError: () => {
			toast.error(m.containers_check_updates_failed());
		}
	}));

	function openProjectBackingFile(relativePath: string) {
		const url = new URL((page.shallow?.url ?? page.url).href);
		url.searchParams.set('tab', 'compose');
		url.searchParams.set('workspaceFile', relativePath);
		url.searchParams.set('focusedFrom', selectedTab);
		layoutMode = 'tree';
		projectWorkspaceFolders.reveal([relativePath]);
		openFileTab(`file:${relativePath}`);
		selectedTab = 'compose';
		void goto(url);
	}

	function initializeProjectPreferences() {
		if (!project?.id) return;
		if (lastPrefsProjectId === project.id) return;

		const prefsStorageKey = `arcane.compose.ui:${project.id}`;
		const hadStoredPrefs = sessionStorage.getItem(prefsStorageKey) !== null;
		const layoutPreference = projectEditorLayoutPreference();

		lastPrefsProjectId = project.id;
		prefs = new PersistedState<ComposeUIPrefs>(prefsStorageKey, defaultComposeUIPrefs, {
			storage: 'session',
			syncTabs: false
		});
		const cur = prefs.current ?? {};
		const userSelectedTabForProject = userSelectedTabProjectId === project.id;
		if (!userSelectedTabForProject) selectedTab = urlTab.value;

		composeOpen = cur.composeOpen ?? defaultComposeUIPrefs.composeOpen;
		// Expanding the override collapses the compose editor (accordion), so the
		// override defaults to collapsed to keep compose primary on load.
		overrideOpen = cur.overrideOpen ?? false;
		envOpen = cur.envOpen ?? defaultComposeUIPrefs.envOpen;
		autoScrollStackLogs = cur.autoScroll ?? defaultComposeUIPrefs.autoScroll;
		selectedFilePreference = storageFile
			? `file:${storageFile}`
			: viewOnly
				? 'compose'
				: (cur.selectedFile ?? defaultComposeUIPrefs.selectedFile ?? 'compose');
		openTabsPreference = [selectedFilePreference];
		if (cur.openTabs?.length) openTabsPreference = [...new Set([...cur.openTabs, selectedFilePreference])];
		projectWorkspaceFolders.reveal(
			[...openTabsPreference, selectedFilePreference]
				.filter((key) => key.startsWith('file:') || key.startsWith('dir:'))
				.map((key) => key.slice(key.indexOf(':') + 1))
		);

		// Stored layout only counts when saved under the account default still in effect (legacy prefs count as auto).
		const defaultMode = resolveProjectEditorLayout('tree');
		const storedLayoutValid = hadStoredPrefs && (cur.layoutPreference ?? 'auto') === layoutPreference;
		layoutMode = viewOnly || storageFile ? 'tree' : storedLayoutValid ? (cur.layoutMode ?? defaultMode) : defaultMode;
		// PersistedState seeds storage with the defaults on first mount; persist the
		// resolved state so the resolved layout survives the next visit.
		if (!storedLayoutValid || userSelectedTabForProject) {
			persistPrefs();
		}
		loadSelectedProjectWorkspaceFiles();
	}

	afterNavigate(initializeProjectPreferences);

	async function handleSaveChanges(): Promise<boolean> {
		if (viewOnly || !project) return false;
		if (!hasChanges) return true;
		if (project.isArchived) {
			toast.error(m.projects_archive_edit_blocked());
			return false;
		}
		if (hasAnyErrors) {
			toast.error(m.templates_validation_error());
			return false;
		}

		const formValues = form.data();
		const validated = gitOwnsFiles ? formValues : form.validate();
		if (!validated) return false;

		const { composeContent, envContent, overrideContent } = validated;
		const projectUpdate = changedFields<ProjectUpdate, ProjectWritable>(
			{
				name: serverName,
				composeContent: serverComposeContent,
				envContent: serverEnvContent,
				overrideContent: serverOverrideContent
			},
			gitOwnsFiles
				? { envContent }
				: {
						name: effectiveName,
						composeContent,
						envContent,
						overrideContent
					}
		);
		const workspaceUpdate = buildWorkspaceMultipartUpdate(
			projectWorkspaceChanges,
			{ ...projectWorkspaceContents, ...includeFilesState },
			{ ...loadedProjectWorkspaceContents, ...loadedIncludeFileContents },
			projectWorkspaceStagedFiles,
			projectWorkspaceStagedUploadedText
		);
		let workspaceCommitted = false;
		isLoading.saving = true;
		try {
			const operationResult = await tryCatch(
				(async () => {
					if (workspaceUpdate.fileChanges.length > 0) {
						await projectWorkspaceService.updateWorkspace(
							projectId,
							{ fileChanges: workspaceUpdate.fileChanges },
							workspaceUpdate.files,
							envId
						);
						workspaceCommitted = true;
						projectWorkspaceFolders.keepSaved(projectWorkspaceEntries);

						loadedProjectWorkspaceContents = {
							...loadedProjectWorkspaceContents,
							...projectWorkspaceContents
						};
						loadedIncludeFileContents = {
							...loadedIncludeFileContents,
							...Object.fromEntries(
								changedIncludeFilePaths.flatMap((relativePath) => {
									const content = includeFilesState[relativePath];
									return content === undefined ? [] : [[relativePath, content] as const];
								})
							)
						};
						for (const { relativePath } of workspaceUpdate.fileChanges) {
							if (!relativePath.startsWith('secrets/') && !projectWorkspaceFileMetadata[relativePath]?.protected) continue;
							delete loadedProjectWorkspaceContents[relativePath];
							delete projectWorkspaceContents[relativePath];
						}
						projectWorkspaceChanges = [];
						projectWorkspaceStagedFiles = {};
						projectWorkspaceStagedUploadedText = {};
						await queryClient.invalidateQueries({ queryKey: queryKeys.projects.workspace(envId, projectId) });
					}

					const updatedProject = await projectService.updateProject(projectId, projectUpdate, envId);
					rebaseEditorDraft(updatedProject, {
						preserveProjectWorkspaceContents: true
					});
					await syncProjectQueries(updatedProject);
					toast.success(
						m.common_update_success({ resource: m.project() }),
						activityToastOptions(extractActivityId(updatedProject))
					);
				})()
			);
			if (operationResult.error !== null) {
				const error = operationResult.error;

				const message = error instanceof Error ? error.message : m.common_save_failed();
				toast.error(
					workspaceCommitted
						? m.projects_workspace_saved_configuration_failed({
								error: message
							})
						: message
				);
				return false;
			}
			return true;
		} finally {
			isLoading.saving = false;
		}
	}

	function saveNameIfChanged() {
		if (project?.isArchived) return;
		if (!nameHasChanges) return;
		const validated = form.validate();
		if (!validated) return;
		handleSaveChanges();
	}

	async function handleArchiveToggle() {
		if (!project) return;
		const archiving = !project.isArchived;
		if (archiving && archiveRequiresStopped) {
			toast.error(m.projects_archive_requires_stopped());
			return;
		}

		isLoading.archiving = true;
		try {
			const result = await tryCatch(
				archiving ? projectService.archiveProject(project.id, envId) : projectService.unarchiveProject(project.id, envId)
			);
			await handleApiResultWithCallbacks({
				result,
				message: archiving ? m.compose_archive_failed() : m.compose_unarchive_failed(),
				onSuccess: async () => {
					toast.success(archiving ? m.compose_archive_success() : m.compose_unarchive_success());
					await refreshProjectDetails();
					const currentEnvId = envId;
					await Promise.all(
						listScopes([currentEnvId]).flatMap((scope) => [
							queryClient.invalidateQueries({
								queryKey: queryKeys.projects.listPrefix(scope)
							}),
							queryClient.invalidateQueries({
								queryKey: queryKeys.projects.statusCounts(scope)
							})
						])
					);
				}
			});
		} finally {
			isLoading.archiving = false;
		}
	}

	function persistPrefs() {
		if (!prefs) return;
		prefs.current = {
			tab: selectedTab,
			composeOpen,
			overrideOpen,
			envOpen,
			autoScroll: autoScrollStackLogs,
			layoutMode,
			layoutPreference: projectEditorLayoutPreference(),
			selectedFile,
			openTabs
		};
	}

	type ProjectWorkspaceSource = 'include' | 'directory' | 'workspace';

	function getProjectWorkspaceCacheKey(projectId: string, kind: ProjectWorkspaceSource, relativePath: string): string {
		return `${projectId}:${kind}:${relativePath}`;
	}

	function updateLoadedProjectWorkspaceSource(kind: ProjectWorkspaceSource, relativePath: string, content: string) {
		if (kind === 'include') {
			ensureIncludeFileUiState(relativePath);
			if (loadedIncludeFileContents[relativePath] !== content) {
				loadedIncludeFileContents = {
					...loadedIncludeFileContents,
					[relativePath]: content
				};
			}
			if (includeFilesState[relativePath] === undefined) {
				includeFilesState = {
					...includeFilesState,
					[relativePath]: content
				};
			}
			return;
		}

		if (loadedDirectoryFileContents[relativePath] === content) return;
		loadedDirectoryFileContents = {
			...loadedDirectoryFileContents,
			[relativePath]: content
		};
	}

	function updateLoadedProjectWorkspaceFile(relativePath: string, content: string) {
		ensureProjectWorkspaceUiState(relativePath);
		loadedProjectWorkspaceContents = {
			...loadedProjectWorkspaceContents,
			[relativePath]: content
		};
		if (projectWorkspaceContents[relativePath] === undefined) {
			projectWorkspaceContents = {
				...projectWorkspaceContents,
				[relativePath]: content
			};
		}
		projectWorkspaceLoadErrors = removeWorkspaceFileRecord(projectWorkspaceLoadErrors, relativePath);
	}

	function getProjectWorkspaceFileResource(
		kind: 'workspace',
		relativePath: string
	): WorkspaceFileContent | Promise<WorkspaceFileContent>;
	function getProjectWorkspaceFileResource(
		kind: 'include' | 'directory',
		relativePath: string
	): ProjectIncludeFile | Promise<ProjectIncludeFile>;
	function getProjectWorkspaceFileResource(
		kind: ProjectWorkspaceSource,
		relativePath: string
	): ProjectIncludeFile | WorkspaceFileContent | Promise<ProjectIncludeFile | WorkspaceFileContent> {
		const currentProjectId = project?.id;
		if (!currentProjectId) {
			throw new Error(m.projects_workspace_not_loaded());
		}
		if (kind === 'include') {
			ensureIncludeFileUiState(relativePath);
		} else if (kind === 'workspace') {
			ensureProjectWorkspaceUiState(relativePath);
			if (projectWorkspaceContents[relativePath] !== undefined) {
				return (
					projectWorkspaceFileMetadata[relativePath] ?? {
						path: relativePath,
						relativePath,
						name: workspaceFileBasename(relativePath),
						size: projectWorkspaceContents[relativePath].length,
						mimeType: 'text/plain',
						content: projectWorkspaceContents[relativePath],
						editable: true
					}
				);
			}
		}

		const targetFile =
			kind === 'include'
				? project?.includeFiles?.find((file) => file.relativePath === relativePath)
				: projectWorkspaceEntries.find((file) => file.relativePath === relativePath);

		if (!targetFile) {
			throw new Error(m.workspace_file_not_found());
		}

		if (targetFile.content !== undefined) {
			if (kind === 'workspace') {
				const workspaceTarget = targetFile as WorkspaceDisplayEntry;
				updateLoadedProjectWorkspaceFile(relativePath, workspaceTarget.content ?? '');
				return {
					path: workspaceTarget.path,
					relativePath,
					name: workspaceTarget.name,
					size: workspaceTarget.size,
					mimeType: workspaceTarget.mimeType ?? 'text/plain',
					content: workspaceTarget.content ?? '',
					editable: workspaceTarget.editable !== false,
					readOnlyReason: workspaceTarget.readOnlyReason === 'restore_pending' ? undefined : workspaceTarget.readOnlyReason
				};
			} else {
				updateLoadedProjectWorkspaceSource(kind, relativePath, targetFile.content ?? '');
			}
			return targetFile;
		}

		const serverPath = kind === 'workspace' ? workspaceFileServerPath(projectWorkspaceChanges, relativePath) : relativePath;
		if (serverPath === null) {
			throw new Error(m.workspace_file_not_found());
		}
		const requestKey = getProjectWorkspaceCacheKey(currentProjectId, kind, serverPath);
		const existingPromise = projectWorkspaceFilePromises[requestKey];
		if (existingPromise) {
			return existingPromise;
		}

		const requestedEnvId = envId;
		const pendingFiles = projectWorkspaceFilePromises;
		const promise = (async () => {
			const file = await projectWorkspaceService.getWorkspaceFile(currentProjectId, serverPath, requestedEnvId);
			if (
				kind !== 'workspace' &&
				currentProjectId === projectId &&
				requestedEnvId === envId &&
				pendingFiles === projectWorkspaceFilePromises
			) {
				updateLoadedProjectWorkspaceSource(kind, relativePath, file.content ?? '');
			}
			return file;
		})().finally(() => {
			delete pendingFiles[requestKey];
		});

		projectWorkspaceFilePromises[requestKey] = promise;

		return promise;
	}

	function isWorkspaceDirectoryKey(key: string): boolean {
		if (!key.startsWith('file:')) return false;
		return projectWorkspaceEntries.find((file) => file.relativePath === key.slice(5))?.isDirectory === true;
	}

	function openFileTab(key: string) {
		// The file panel's bound UI-state entries must exist before mount; binding
		// an undefined entry to a $bindable-with-fallback prop throws props_invalid_value.
		if (key.startsWith('file:') && !isWorkspaceDirectoryKey(key)) {
			ensureProjectWorkspaceUiState(key.slice(5));
		}
		if (!isWorkspaceDirectoryKey(key) && !openTabsPreference.includes(key)) {
			openTabsPreference = [...openTabsPreference, key];
		}
		selectedFilePreference = key;
		if (layoutMode === 'tree') {
			persistPrefs();
		}
		loadSelectedProjectWorkspaceFiles();
	}

	function closeFileTab(key: string) {
		// Closing a not-yet-saved override tab cancels the add outright — there's
		// nothing on disk to keep, so the override reverts to the add affordance.
		if (key === 'override' && !overrideExists) {
			overrideEditorRequested = false;
			inputs.overrideContent.value = '';
		}
		if (key === 'env' && !envExists) {
			envEditorRequested = false;
			inputs.envContent.value = '';
		}
		const index = openTabs.indexOf(key);
		const remaining = openTabs.filter((tab) => tab !== key);
		openTabsPreference = openTabsPreference.filter((tab) => tab !== key);
		if (selectedFile === key) {
			selectedFilePreference = remaining[Math.min(Math.max(index - 1, 0), remaining.length - 1)] ?? 'compose';
		}
		persistPrefs();
		loadSelectedProjectWorkspaceFiles();
	}

	function treeTabLabel(key: string): string {
		if (key === 'compose') return composeFileName;
		if (key === 'override') return overrideFileName;
		if (key === 'env') return '.env';
		return workspaceFileBasename(key.startsWith('file:') ? key.slice(5) : key);
	}

	function treeTabTitle(key: string): string {
		if (key === 'compose') return composeFileName;
		if (key === 'override') return overrideFileName;
		if (key === 'env') return '.env';
		return key.startsWith('file:') ? key.slice(5) : key;
	}

	function treeTabPending(key: string): boolean {
		if (dirtyFileKeys.has(key)) return true;
		if (!key.startsWith('file:')) return false;
		const relativePath = key.slice(5);
		return projectWorkspaceEntries.find((file) => file.relativePath === relativePath)?.pending === true;
	}

	function selectProjectWorkspaceFile(key: string) {
		openFileTab(key);
	}

	function handleAddOverride() {
		overrideEditorRequested = true;
		overrideOpen = true;
		openFileTab('override');
	}

	async function handleRemoveOverride() {
		overrideEditorRequested = false;
		overrideOpen = false;
		const existed = overrideExists;
		inputs.overrideContent.value = '';
		if (existed) {
			await handleSaveChanges();
		}
	}

	function handleAddEnv() {
		envEditorRequested = true;
		envOpen = true;
		openFileTab('env');
	}

	async function handleRemoveEnv() {
		envEditorRequested = false;
		const existed = envExists;
		inputs.envContent.value = '';
		if (existed) {
			await handleSaveChanges();
		}
	}

	function confirmRemoveFile(name: string, action: () => Promise<void>) {
		openConfirmDialog({
			title: m.delete_name({ name }),
			message: m.common_remove_confirm({ resource: name }),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action
			}
		});
	}

	async function loadProjectWorkspaceFile(kind: 'workspace' | 'include' | 'directory', relativePath: string) {
		const requestedProjectId = projectId;
		const requestedEnvId = envId;
		const pendingFiles = projectWorkspaceFilePromises;
		const requestedServerPath = workspaceFileServerPath(projectWorkspaceChanges, relativePath);
		if (
			kind === 'workspace' &&
			(!relativePath || projectWorkspaceContents[relativePath] !== undefined || projectWorkspaceLoading[relativePath])
		) {
			return;
		}

		projectWorkspaceLoading = {
			...projectWorkspaceLoading,
			[relativePath]: true
		};
		projectWorkspaceLoadErrors = removeWorkspaceFileRecord(projectWorkspaceLoadErrors, relativePath);

		try {
			const operationResult = await tryCatch(
				(async () => {
					if (kind === 'workspace') {
						const file = await getProjectWorkspaceFileResource(kind, relativePath);
						if (
							requestedProjectId !== projectId ||
							requestedEnvId !== envId ||
							pendingFiles !== projectWorkspaceFilePromises ||
							requestedServerPath !== workspaceFileServerPath(projectWorkspaceChanges, relativePath)
						)
							return;
						projectWorkspaceFileMetadata = {
							...projectWorkspaceFileMetadata,
							[relativePath]: file
						};
						if (file.editable && !file.protected) updateLoadedProjectWorkspaceFile(relativePath, file.content ?? '');
					} else {
						await getProjectWorkspaceFileResource(kind, relativePath);
					}
				})()
			);
			if (operationResult.error !== null) {
				if (
					requestedProjectId !== projectId ||
					requestedEnvId !== envId ||
					pendingFiles !== projectWorkspaceFilePromises ||
					requestedServerPath !== workspaceFileServerPath(projectWorkspaceChanges, relativePath)
				)
					return;
				const error = operationResult.error;

				projectWorkspaceLoadErrors = {
					...projectWorkspaceLoadErrors,
					[relativePath]: error instanceof Error ? error.message : String(error)
				};
			}
		} finally {
			if (requestedProjectId === projectId && requestedEnvId === envId && pendingFiles === projectWorkspaceFilePromises) {
				projectWorkspaceLoading = removeWorkspaceFileRecord(projectWorkspaceLoading, relativePath);
			}
		}
	}

	function loadSelectedProjectWorkspaceFiles() {
		const relativePath = selectedProjectWorkspacePath;
		if (
			relativePath &&
			selectedProjectWorkspaceEntry &&
			!selectedProjectWorkspaceEntry.isDirectory &&
			projectWorkspaceContents[relativePath] === undefined &&
			!projectWorkspaceFileMetadata[relativePath] &&
			!projectWorkspaceLoading[relativePath] &&
			projectWorkspaceLoadErrors[relativePath] === undefined
		) {
			void loadProjectWorkspaceFile('workspace', relativePath);
		}
		const sourcePath = selectedIncludeTab;
		if (!sourcePath || projectWorkspaceLoading[sourcePath] || projectWorkspaceLoadErrors[sourcePath] !== undefined) return;
		if (includeFilePaths.has(sourcePath)) {
			if (includeFilesState[sourcePath] === undefined) void loadProjectWorkspaceFile('include', sourcePath);
		} else if (loadedDirectoryFileContents[sourcePath] === undefined) {
			void loadProjectWorkspaceFile('directory', sourcePath);
		}
	}

	watch(
		() => data.globalVariablesError,
		(error) => {
			if (error) toast.error(m.common_load_failed({ resource: m.variables_title() }), { description: error });
		}
	);

	onMount(() => {
		let active = true;
		const cache = queryClient.getQueryCache();
		// Route data can disappear before this mounted page unsubscribes.
		const workspaceQueryKey = queryKeys.projects.workspace(envId, projectId);
		const detailQueryKey = queryKeys.projects.detail(envId, projectId);
		const loadAfterUpdate = async () => {
			await tick();
			if (!active) return;
			initializeProjectPreferences();
			loadSelectedProjectWorkspaceFiles();
		};
		const unsubscribe = cache.subscribe((event) => {
			if (event.type !== 'updated' || (event.action.type !== 'success' && event.action.type !== 'error')) return;
			const workspace = cache.findAll({ queryKey: workspaceQueryKey });
			const detail = cache.find({
				queryKey: detailQueryKey,
				exact: true
			});
			if (workspace.includes(event.query) || event.query === detail) void loadAfterUpdate();
		});
		void loadAfterUpdate();
		return () => {
			active = false;
			unsubscribe();
		};
	});

	function remapProjectWorkspaceState(oldPath: string, newPath: string) {
		projectWorkspaceContents = remapWorkspaceFileRecord(projectWorkspaceContents, oldPath, newPath);
		loadedProjectWorkspaceContents = remapWorkspaceFileRecord(loadedProjectWorkspaceContents, oldPath, newPath);
		projectWorkspaceHasErrors = remapWorkspaceFileRecord(projectWorkspaceHasErrors, oldPath, newPath);
		projectWorkspaceValidationReady = remapWorkspaceFileRecord(projectWorkspaceValidationReady, oldPath, newPath);
		projectWorkspaceLoadErrors = remapWorkspaceFileRecord(projectWorkspaceLoadErrors, oldPath, newPath);
		projectWorkspaceLoading = removeWorkspaceFileRecord(projectWorkspaceLoading, oldPath);
		projectWorkspaceFileMetadata = remapWorkspaceFileRecord(projectWorkspaceFileMetadata, oldPath, newPath);
		projectWorkspaceStagedFiles = remapWorkspaceFileRecord(projectWorkspaceStagedFiles, oldPath, newPath);
		projectWorkspaceStagedUploadedText = remapWorkspaceFileRecord(projectWorkspaceStagedUploadedText, oldPath, newPath);
		includeFilesState = remapWorkspaceFileRecord(includeFilesState, oldPath, newPath);
		loadedIncludeFileContents = remapWorkspaceFileRecord(loadedIncludeFileContents, oldPath, newPath);
		includeFilesPanelStates = remapWorkspaceFileRecord(includeFilesPanelStates, oldPath, newPath);
		includeFilesHasErrors = remapWorkspaceFileRecord(includeFilesHasErrors, oldPath, newPath);
		includeFilesValidationReady = remapWorkspaceFileRecord(includeFilesValidationReady, oldPath, newPath);
		openTabsPreference = openTabsPreference.map((tab) => remapSelectedWorkspaceFileKey(tab, oldPath, newPath) ?? tab);
		const remappedSelection = remapSelectedWorkspaceFileKey(selectedFile, oldPath, newPath);
		if (remappedSelection) {
			selectedFilePreference = remappedSelection;
		}
		loadSelectedProjectWorkspaceFiles();
	}

	function removeProjectWorkspaceState(relativePath: string) {
		projectWorkspaceContents = removeWorkspaceFileRecord(projectWorkspaceContents, relativePath);
		loadedProjectWorkspaceContents = removeWorkspaceFileRecord(loadedProjectWorkspaceContents, relativePath);
		projectWorkspaceHasErrors = removeWorkspaceFileRecord(projectWorkspaceHasErrors, relativePath);
		projectWorkspaceValidationReady = removeWorkspaceFileRecord(projectWorkspaceValidationReady, relativePath);
		projectWorkspaceLoadErrors = removeWorkspaceFileRecord(projectWorkspaceLoadErrors, relativePath);
		projectWorkspaceLoading = removeWorkspaceFileRecord(projectWorkspaceLoading, relativePath);
		projectWorkspaceFileMetadata = removeWorkspaceFileRecord(projectWorkspaceFileMetadata, relativePath);
		projectWorkspaceStagedFiles = removeWorkspaceFileRecord(projectWorkspaceStagedFiles, relativePath);
		projectWorkspaceStagedUploadedText = removeWorkspaceFileRecord(projectWorkspaceStagedUploadedText, relativePath);
		includeFilesState = removeWorkspaceFileRecord(includeFilesState, relativePath);
		loadedIncludeFileContents = removeWorkspaceFileRecord(loadedIncludeFileContents, relativePath);
		includeFilesPanelStates = removeWorkspaceFileRecord(includeFilesPanelStates, relativePath);
		includeFilesHasErrors = removeWorkspaceFileRecord(includeFilesHasErrors, relativePath);
		includeFilesValidationReady = removeWorkspaceFileRecord(includeFilesValidationReady, relativePath);
		openTabsPreference = openTabsPreference.filter((tab) => !isWorkspaceFileSelectionUnder(tab, relativePath));
		if (isWorkspaceFileSelectionUnder(selectedFile, relativePath)) {
			selectedFilePreference = openTabs[0] ?? 'compose';
		}
		loadSelectedProjectWorkspaceFiles();
	}

	async function createProjectWorkspaceFile(parentPath: string, name: string, content = '', stagedFile?: File) {
		if (!(await projectWorkspaceFolders.load(parentPath))) return;
		const relativePath = planProjectWorkspaceFileCreate(projectWorkspacePaths, parentPath, name, composeFileName);
		if (!relativePath) return;
		projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'create_file', relativePath }];
		projectWorkspaceContents = {
			...projectWorkspaceContents,
			[relativePath]: content
		};
		loadedProjectWorkspaceContents = {
			...loadedProjectWorkspaceContents,
			[relativePath]: content
		};
		if (stagedFile) {
			projectWorkspaceStagedFiles = {
				...projectWorkspaceStagedFiles,
				[relativePath]: stagedFile
			};
			projectWorkspaceStagedUploadedText = {
				...projectWorkspaceStagedUploadedText,
				[relativePath]: content
			};
		}
		projectWorkspaceFileMetadata = {
			...projectWorkspaceFileMetadata,
			[relativePath]: {
				path: relativePath,
				relativePath,
				name: workspaceFileBasename(relativePath),
				size: content.length,
				mimeType: stagedFile?.type || 'text/plain',
				content,
				editable: true
			}
		};
		projectWorkspaceLoadErrors = removeWorkspaceFileRecord(projectWorkspaceLoadErrors, relativePath);
		ensureProjectWorkspaceUiState(relativePath);
		openFileTab(`file:${relativePath}`);
	}

	async function uploadProjectWorkspaceFiles(parentPath: string, files: File[]): Promise<string | void> {
		const file = files[0];
		if (!file) return m.workspace_upload_file_required();
		const result = await readWorkspaceUpload(file, projectWorkspaceMaxFileSizeMb);
		if (result.error) return result.error;
		if (result.binary) {
			if (!(await projectWorkspaceFolders.load(parentPath))) return;
			const relativePath = planProjectWorkspaceFileCreate(projectWorkspacePaths, parentPath, file.name, composeFileName);
			if (!relativePath) return;
			projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'create_file', relativePath }];
			projectWorkspaceStagedFiles = {
				...projectWorkspaceStagedFiles,
				[relativePath]: file
			};
			projectWorkspaceFileMetadata = {
				...projectWorkspaceFileMetadata,
				[relativePath]: {
					path: relativePath,
					relativePath,
					name: file.name,
					size: file.size,
					mimeType: file.type || 'application/octet-stream',
					editable: false,
					readOnlyReason: 'binary'
				}
			};
			projectWorkspaceLoadErrors = removeWorkspaceFileRecord(projectWorkspaceLoadErrors, relativePath);
			openFileTab(`file:${relativePath}`);
			return;
		}
		await createProjectWorkspaceFile(parentPath, file.name, result.content ?? '', file);
	}

	async function downloadProjectWorkspaceFile(relativePath: string) {
		const serverPath = workspaceFileServerPath(projectWorkspaceChanges, relativePath);
		if (serverPath === null) return;
		const operationResult = await tryCatch(
			(async () => {
				await projectWorkspaceService.downloadWorkspaceFile(projectId, serverPath, envId);
			})()
		);
		if (operationResult.error !== null) {
			const error = operationResult.error;

			toast.error(error instanceof Error ? error.message : m.common_download_error());
		}
	}

	async function createProjectWorkspaceFolder(parentPath: string, name: string) {
		if (!(await projectWorkspaceFolders.load(parentPath))) return;
		const relativePath = planProjectWorkspaceFileCreate(projectWorkspacePaths, parentPath, name, composeFileName);
		if (!relativePath) return;
		projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'create_folder', relativePath }];
		selectedFilePreference = `file:${relativePath}`;
	}

	function renameProjectWorkspaceFile(relativePath: string, newName: string) {
		const plan = planProjectWorkspaceFileRename(projectWorkspacePaths, relativePath, newName, composeFileName);
		if (!plan) return;
		projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'rename', relativePath, newName: plan.newName }];
		remapProjectWorkspaceState(relativePath, plan.newPath);
	}

	async function moveProjectWorkspaceFile(relativePath: string, newParentPath: string) {
		if (!(await projectWorkspaceFolders.load(newParentPath))) return;
		const entry = projectWorkspaceEntries.find((file) => file.relativePath === relativePath);
		const newPath = planWorkspaceFileMove(entry, projectWorkspacePaths, relativePath, newParentPath);
		if (!newPath) return;
		projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'move', relativePath, newParentPath }];
		remapProjectWorkspaceState(relativePath, newPath);
	}

	async function deleteProjectWorkspaceFile(relativePath: string) {
		const entry = projectWorkspaceEntries.find((file) => file.relativePath === relativePath);
		if (!entry) return;
		if (
			projectWorkspaceChanges.some(
				(change) =>
					(change.operation === 'rename' || change.operation === 'move') &&
					(entry.pending || workspaceFilePathMatches(change.relativePath, relativePath))
			)
		) {
			projectWorkspaceChanges = [...projectWorkspaceChanges, { operation: 'delete', relativePath, recursive: entry.isDirectory }];
			removeProjectWorkspaceState(relativePath);
			return;
		}
		if (
			projectWorkspaceChanges.some(
				(change) =>
					(change.operation === 'create_file' || change.operation === 'create_folder') &&
					workspaceFilePathMatches(relativePath, change.relativePath)
			)
		) {
			projectWorkspaceChanges = projectWorkspaceChanges.filter(
				(change) => !workspaceFilePathMatches(change.relativePath, relativePath)
			);
			removeProjectWorkspaceState(relativePath);
			return;
		}
		const environmentId = envId;
		const result = await tryCatch(
			projectWorkspaceService.updateWorkspace(
				projectId,
				{ fileChanges: [{ operation: 'delete', relativePath, recursive: entry.isDirectory }] },
				[],
				environmentId
			)
		);
		if (result.error !== null) {
			toast.error(m.common_delete_failed({ resource: entry.name }), {
				description: extractApiErrorMessage(result.error)
			});
			return;
		}
		projectWorkspaceFolders.forget(relativePath);
		projectWorkspaceChanges = projectWorkspaceChanges.filter(
			(change) => !workspaceFilePathMatches(change.relativePath, relativePath)
		);
		removeProjectWorkspaceState(relativePath);
		toast.success(m.common_delete_success({ resource: entry.name }), activityToastOptions(result.data.activityId));
		await queryClient.invalidateQueries({ queryKey: queryKeys.projects.workspace(environmentId, projectId) });
	}

	function toggleIncludeFileTab(relativePath: string) {
		ensureIncludeFileUiState(relativePath);
		if (selectedIncludeTab === relativePath) selectedIncludeTabPreference = null;
		else selectedIncludeTabPreference = relativePath;
		loadSelectedProjectWorkspaceFiles();
	}

	const allComposeContents = $derived.by(() => {
		return [inputs.composeContent.value, inputs.overrideContent.value, ...Object.values(includeFilesState)].filter(
			(value) => value.length > 0
		);
	});
	const codeEditorContext = {
		get envContent() {
			return inputs.envContent.value;
		},
		get composeContents() {
			return allComposeContents;
		},
		get globalVariables() {
			return globalVariableMap;
		}
	};

	async function refreshProjectDetails(options: RefreshProjectDetailsOptions = {}) {
		if (!projectId) return;
		await handleApiResultWithCallbacks({
			result: await tryCatch(projectService.getProjectForEnvironment(envId, projectId)),
			message: m.common_refresh_failed({ resource: m.project() }),
			onSuccess: async (updatedProject) => {
				if (options.forceRebaseDraft || !hasChanges) {
					rebaseEditorDraft(updatedProject, options);
				}
				await syncProjectQueries(updatedProject);
			}
		});
	}

	async function handleCheckProjectUpdates() {
		await checkProjectUpdatesMutation.mutateAsync();
	}

	function formatUrlLabel(raw: string): string {
		const trimmed = raw.trim();
		if (!trimmed) return raw;
		try {
			const parsed = new URL(trimmed);
			return parsed.host || parsed.hostname || trimmed;
		} catch {
			return trimmed;
		}
	}

	const backUrl = $derived.by(() => {
		const previous = previousResourcePath(page.url.href, '');
		if (previous.startsWith('/system/managed-storage')) return previous;
		return '/projects';
	});

	function composePanelProps() {
		return {
			title: composeFileName,
			language: 'yaml',
			validationMode: 'compose',
			error: inputs.composeContent.error ?? undefined,
			readOnly: !canEditCompose,
			fileId: `project:${projectId}:compose`,
			originalValue: serverComposeContent,
			enableDiff: true,
			editorContext: codeEditorContext
		} as const;
	}

	function overridePanelProps() {
		return {
			title: overrideFileName,
			language: 'yaml',
			validationMode: 'compose',
			error: inputs.overrideContent.error ?? undefined,
			readOnly: !canEditOverride,
			fileId: `project:${projectId}:override`,
			originalValue: serverOverrideContent,
			enableDiff: true,
			editorContext: codeEditorContext
		} as const;
	}

	function envPanelProps() {
		return {
			title: '.env',
			language: 'env',
			validationMode: 'env',
			error: inputs.envContent.error ?? undefined,
			readOnly: !canEditEnv,
			fileId: `project:${projectId}:env`,
			originalValue: serverEnvContent,
			enableDiff: true,
			editorContext: codeEditorContext
		} as const;
	}

	let changingHost = $state(false);
	let hostDestination = $state('');
	let savingHost = $state(false);
	let hostError = $state('');
	const hostChoices = $derived(
		readableEnvironments('projects:create').filter(
			({ id }) => id !== envId && hasPermission('projects:deploy', id) && hasPermission('projects:read', id)
		)
	);
	const canChangeHost = $derived(canUpdateProject && canArchiveProject && !project?.isArchived && hostChoices.length > 0);
	const hostChangeAllowed = $derived(canChangeHost && project?.status === 'stopped' && !hasChanges);

	function openDeployHost() {
		selectedTab = 'deploy';
		urlTab.select('deploy');
		changingHost = true;
		hostDestination = '';
		hostError = '';
	}

	async function saveDeployHost(event: SubmitEvent) {
		event.preventDefault();
		if (!hostChangeAllowed || savingHost || !hostDestination) return;
		const destinationId = hostDestination;
		savingHost = true;
		hostError = '';
		try {
			const moved = await projectService.changeDeployHost(projectId, envId, destinationId);
			await Promise.all([
				queryClient.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(envId) }),
				queryClient.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(destinationId) })
			]);
			const target = new URL(page.url.href);
			target.pathname = target.pathname.replace(/[^/]+$/, encodeURIComponent(moved.id));
			target.searchParams.set('env', destinationId);
			target.searchParams.set('tab', 'deploy');
			await goto(target);
			changingHost = false;
		} catch (error) {
			hostError = error instanceof Error ? error.message : m.common_unknown();
		} finally {
			savingHost = false;
		}
	}

	const projectExtraActions = $derived.by((): ActionButton[] => {
		const list: ActionButton[] = [];
		if (canArchiveProject) {
			list.push({
				id: 'archive',
				action: 'archive',
				label: project?.isArchived ? m.projects_unarchive() : m.projects_archive(),
				group: 'manage',
				placement: project?.isArchived ? 'primary' : undefined,
				loading: isLoading.archiving,
				disabled: archiveRequiresStopped,
				disabledReason: archiveRequiresStopped ? m.projects_archive_requires_stopped() : undefined,
				onclick: handleArchiveToggle
			});
		}
		return list;
	});
	async function getTemplateSource() {
		const content = reusableComposeSource(inputs.composeContent.value);
		const overrideContent = reusableComposeSource(inputs.overrideContent.value);
		const references = composeTemplateFilePaths([content, overrideContent]);
		const files = await Promise.all(
			references.map(async (relativePath) => {
				const draft = projectWorkspaceContents[relativePath];
				const serverPath = workspaceFileServerPath(projectWorkspaceChanges, relativePath);
				const file =
					draft === undefined && serverPath
						? await projectWorkspaceService.getWorkspaceFile(projectId, serverPath, envId)
						: undefined;
				const source = draft ?? file?.content;
				if (
					(relativePath.startsWith('secrets/') || projectWorkspaceFileMetadata[relativePath]?.protected || file?.protected) &&
					!isSopsWorkspaceFile(source ?? '')
				)
					throw new Error(m.templates_protected_file_changed());
				if (source === undefined) throw new Error(m.workspace_file_not_found());
				return { relativePath, content: encodeTemplateFile(new TextEncoder().encode(source)) };
			})
		);
		return {
			content,
			envContent: inputs.envContent.value,
			bundle: files.length || overrideContent ? { files, overrideContent } : undefined
		};
	}
</script>

{#snippet projectComposeTab(project: Project)}
	<Tabs.Content value="compose" class="h-full min-h-0">
		{#if viewOnly}
			<div class="flex h-full min-h-0 flex-col">
				{#if storageFile}
					{#if storageFile === '.env' || storageFile.startsWith('secrets/') || selectedProjectWorkspaceMetadata?.protected}
						<p role="status">{m.storage_read_only()}</p>
					{:else if selectedProjectWorkspacePath}
						{@render workspaceFileEditor(selectedProjectWorkspacePath)}
					{:else}
						<p role="status">{m.common_loading()}</p>
					{/if}
				{:else}
					<CodePanel {...composePanelProps()} open={true} value={serverComposeContent} readOnly />
				{/if}
			</div>
		{:else}
			<div class="flex h-full min-h-0 flex-col">
				{@render configurationErrorNotice()}
				{@render gitSourceNotice()}
				{@render composeFilesNotice()}
				{#if lastPrefsProjectId === project.id}
					<div class="mb-3 flex shrink-0 flex-wrap items-center justify-between gap-2">
						<div class="flex min-w-0 flex-wrap items-center gap-3">
							<div class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground" data-compose-deploy-target>
								<span class="shrink-0">{m.deploy_to()}</span>
								<span class="max-w-40 truncate" title={environmentName(envId)}>{environmentName(envId)}</span>
							</div>
							<label
								for="layout-mode-toggle"
								class="cursor-pointer text-xs text-muted-foreground"
								title={m.project_view_description()}
							>
								{m.workspace()}
							</label>
							<Switch
								id="layout-mode-toggle"
								checked={layoutMode === 'tree'}
								aria-label={m.project_view_description()}
								onCheckedChange={(checked) => {
									layoutMode = checked ? 'tree' : 'classic';
									if (checked) {
										openFileTab('compose');
										selectedIncludeTabPreference = null;
									}
									persistPrefs();
								}}
							/>
						</div>

						{#if canUpdateProject}
							{#if layoutMode !== 'tree' || !selectedProjectWorkspacePath}
								<SaveAsTemplate
									sourceName={project.name}
									kind="compose"
									disabled={!inputs.composeContent.value.trim() || hasAnyErrors}
									getSource={getTemplateSource}
								/>
							{/if}
							<div
								class={cn(
									// Negative margins cancel the border + padding so toggling the highlight never shifts layout.
									'-my-1.25 -mr-1.25 flex items-center gap-2 rounded-xl border py-1 pr-1 pl-3 transition-colors duration-200',
									hasChanges ? 'border-warning/30 bg-warning/10' : 'border-transparent'
								)}
							>
								<span role="status" class={cn('text-xs', hasChanges ? 'font-medium text-warning' : 'text-muted-foreground')}>
									{hasChanges
										? m.common_unsaved_changes()
										: serverComposeContent
											? m.common_all_changes_saved()
											: m.compose_source_unavailable()}
								</span>
								{#if hasChanges}
									<ArcaneButton
										action="base"
										tone="outline"
										icon={ResetIcon}
										customLabel={m.common_reset()}
										disabled={isLoading.saving}
										onclick={() => rebaseEditorDraft(project)}
									/>
								{/if}
								<ArcaneButton
									action="save"
									tone={hasChanges ? 'outline-warning' : undefined}
									class="min-w-20"
									disabled={!canSave}
									loading={isLoading.saving}
									loadingLabel={m.common_saving()}
									shortcut={['mod', 's']}
									onclick={handleSaveChanges}
								/>
							</div>
						{/if}
					</div>

					{#if layoutMode === 'tree' && projectWorkspaceFolders.truncated}
						<Alert.Root class="mb-3 shrink-0">
							<AlertIcon class="size-4" />
							<Alert.Description>{m.volumes_workspace_truncated()}</Alert.Description>
						</Alert.Root>
					{/if}

					<div class="min-h-0 flex-1">
						{#if layoutMode === 'tree'}
							<div class="flex h-full min-h-0 flex-col">
								<ResizableSplit
									class="h-full min-h-0 flex-1"
									{...composeTreeSplitProps}
									bind:size={treePaneWidth}
									ariaLabel={m.compose_editor_resize_files_panel()}
									persistKey="arcane.compose.split:tree"
									persistStorage="local"
									onResizeEnd={persistPrefs}
								>
									{#snippet first()}
										<WorkspaceFileTreePanel
											leadingRows={projectWorkspaceLeadingRows}
											rootMenuItems={projectWorkspaceRootMenuItems}
											entries={projectWorkspaceEntries}
											loadedFolders={projectWorkspaceFolders.loaded}
											onOpenFolder={projectWorkspaceFolders.load}
											{selectedFile}
											disabled={!canEditProjectWorkspace}
											readOnlyMessage={gitOwnsFiles ? m.projects_workspace_readonly_git() : undefined}
											onSelect={selectProjectWorkspaceFile}
											onCreateFile={createProjectWorkspaceFile}
											onCreateFolder={createProjectWorkspaceFolder}
											onUpload={uploadProjectWorkspaceFiles}
											onDownload={downloadProjectWorkspaceFile}
											validateName={(name, parentPath) => validateProjectWorkspaceFileName(name, parentPath, composeFileName)}
											onRename={renameProjectWorkspaceFile}
											onMove={moveProjectWorkspaceFile}
											onDelete={deleteProjectWorkspaceFile}
										/>
									{/snippet}

									{#snippet second()}
										<!-- fallow-ignore-next-line code-duplication -- compose editor tree panel; per-page bindings/persistKey/file-rendering diverge -->
										<EditorTabStrip tabs={treeTabs} activeKey={activeTreeTab} onSelect={openFileTab} onClose={closeFileTab}>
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
											{@render activeWorkspaceEditor()}
										</EditorTabStrip>
									{/snippet}
								</ResizableSplit>
							</div>
						{:else}
							<div class="flex h-full min-h-0 flex-col gap-4">
								{@render includeFileNavigation(project)}

								{#if selectedIncludeTab}
									{@render selectedIncludeEditor(project, selectedIncludeTab)}
								{:else}
									{#key `arcane.compose.split:${project.id}:classic`}
										<ResizableSplit
											class="min-h-0 flex-1 lg:gap-2"
											firstClass="flex min-h-0 flex-col"
											secondClass="flex min-h-0 flex-col"
											bind:size={composeSplitWidth}
											minSize={minComposePaneWidth}
											minSecondSize={minEnvPaneWidth}
											defaultRatio={0.6}
											stackBelow={1024}
											ariaLabel={m.compose_editor_resize_compose_env()}
											persistKey={`arcane.compose.split:${project.id}:classic`}
											onResizeEnd={persistPrefs}
										>
											{#snippet first()}
												{@render composeOverrideEditor()}
											{/snippet}

											{#snippet second()}
												<div class="flex min-h-0 flex-1 flex-col">
													{#if configurationError}
														{@render envUnavailable()}
													{:else if envActive}
														<CodePanel
															{...envPanelProps()}
															bind:open={envOpen}
															bind:value={inputs.envContent.value}
															bind:hasErrors={envHasErrors}
															bind:validationReady={envValidationReady}
														/>
													{:else if canEditEnv}
														<button
															type="button"
															class="flex shrink-0 items-center gap-2 rounded-lg border border-dashed border-border px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
															onclick={handleAddEnv}
														>
															<CreateFileIcon class="size-4 shrink-0" />
															<span>{m.add_env_file()}</span>
														</button>
													{/if}
												</div>
											{/snippet}
										</ResizableSplit>
									{/key}
								{/if}
							</div>
						{/if}
					</div>
				{/if}
			</div>
		{/if}
	</Tabs.Content>
{/snippet}

{#snippet workspaceFileEditor(relativePath: string)}
	{#if projectWorkspaceLoadErrors[relativePath]}
		<div class="flex h-full min-h-0 items-center justify-center px-4 text-sm text-destructive">
			{projectWorkspaceLoadErrors[relativePath]}
		</div>
	{:else if selectedProjectWorkspaceMetadata?.protected || relativePath.startsWith('secrets/')}
		<StackSecretEditor
			loadValue={async () => {
				if (projectWorkspaceContents[relativePath] !== undefined) return projectWorkspaceContents[relativePath];
				const serverPath = workspaceFileServerPath(projectWorkspaceChanges, relativePath);
				if (!serverPath) return '';
				const file = await projectWorkspaceService.getWorkspaceFile(projectId, serverPath, envId, true);
				return file.content ?? '';
			}}
			filePath={relativePath}
			label={relativePath.startsWith('secrets/') ? m.stack_secret_value() : m.swarm_configs_content_label()}
			onChange={canEditProjectWorkspace && selectedProjectWorkspaceMetadata?.editable !== false
				? (value) => (projectWorkspaceContents[relativePath] = value)
				: undefined}
		/>
	{:else if selectedProjectWorkspaceMetadata?.editable === false && selectedProjectWorkspaceMetadata.content === undefined}
		<div class="flex h-full min-h-0 items-center justify-center px-4 text-center text-sm text-muted-foreground">
			{workspaceReadOnlyMessage(selectedProjectWorkspaceMetadata.readOnlyReason, projectWorkspaceMaxFileSizeMb)}
		</div>
	{:else if selectedProjectWorkspaceMetadata?.editable === false}
		<CodePanel
			variant="plain"
			open={true}
			title={relativePath}
			language={workspaceFileLanguage(relativePath)}
			validationMode="none"
			value={selectedProjectWorkspaceMetadata.content ?? ''}
			readOnly={true}
			editorContext={codeEditorContext}
		/>
	{:else if projectWorkspaceContents[relativePath] === undefined}
		<div class="flex h-full min-h-0 items-center justify-center text-muted-foreground">
			{m.common_loading()}
		</div>
	{:else}
		<CodePanel
			variant="plain"
			open={true}
			title={relativePath}
			language={workspaceFileLanguage(relativePath)}
			validationMode="none"
			bind:value={projectWorkspaceContents[relativePath]}
			readOnly={!canEditProjectWorkspace}
			bind:hasErrors={projectWorkspaceHasErrors[relativePath]}
			bind:validationReady={projectWorkspaceValidationReady[relativePath]}
			fileId={`project:${projectId}:file:${relativePath}`}
			originalValue={loadedProjectWorkspaceContents[relativePath] ?? ''}
			enableDiff={true}
			editorContext={codeEditorContext}
			bind:outlineOpen={treeOutlineOpen}
			bind:diffOpen={treeDiffOpen}
			bind:commandPaletteOpen={treeCommandPaletteOpen}
		/>
	{/if}
{/snippet}

{#snippet projectStatus(project: Project)}
	{#if project.status}
		{@const showTooltip = project.status.toLowerCase() === 'unknown' && project.statusReason}
		{#if showTooltip}
			<ArcaneTooltip.Root>
				<ArcaneTooltip.Trigger>
					<Badge variant={getStatusVariant(project.status)} minWidth="20">
						{capitalizeFirstLetter(project.status)}
					</Badge>
				</ArcaneTooltip.Trigger>
				<ArcaneTooltip.Content>
					<p class="max-w-xs text-xs">{project.statusReason}</p>
				</ArcaneTooltip.Content>
			</ArcaneTooltip.Root>
		{:else}
			<Badge variant={getStatusVariant(project.status)} minWidth="20">
				{capitalizeFirstLetter(project.status)}
			</Badge>
		{/if}
	{/if}
{/snippet}

{#snippet overrideEditorToolbar(overrideExpanded: boolean)}
	<div class="flex shrink-0 items-center gap-1 px-2 py-1 {overrideExpanded ? 'border-b border-border' : ''}">
		<button
			type="button"
			class="flex min-w-0 flex-1 items-center gap-2 py-1 text-sm font-medium hover:text-foreground"
			aria-expanded={overrideOpen}
			onclick={() => (overrideOpen = !overrideOpen)}
		>
			{#if overrideOpen}
				<ArrowDownIcon class="size-4 shrink-0 text-muted-foreground" />
			{:else}
				<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
			{/if}
			<FileTextIcon class="size-4 shrink-0 text-muted-foreground" />
			<span class="truncate">{overrideFileName}</span>
			{#if overrideHasChanges}
				<span class="size-1.5 shrink-0 rounded-full bg-primary" role="img" aria-label={m.common_unsaved_changes()}></span>
			{/if}
			{#if !overrideOpen}
				<span class="hidden truncate text-xs font-normal text-muted-foreground sm:inline">{m.compose_override_hint()}</span>
			{/if}
		</button>
		{#if overrideExpanded}
			<ArcaneButton
				action="base"
				tone={overrideOutlineOpen ? 'outline-primary' : 'ghost'}
				size="icon"
				showLabel={false}
				icon={FileTextIcon}
				customLabel={m.compose_editor_toggle_outline()}
				onclick={() => (overrideOutlineOpen = !overrideOutlineOpen)}
			/>
			<ArcaneButton
				action="base"
				tone={overrideDiffOpen ? 'outline-primary' : 'ghost'}
				size="icon"
				showLabel={false}
				icon={ArrowsUpDownIcon}
				customLabel={m.compose_editor_toggle_diff()}
				onclick={() => (overrideDiffOpen = !overrideDiffOpen)}
			/>
			<ArcaneButton
				action="base"
				tone="ghost"
				size="icon"
				showLabel={false}
				icon={SearchIcon}
				customLabel={m.compose_editor_command_palette()}
				onclick={() => (overrideCommandPaletteOpen = true)}
			/>
		{/if}
		{#if canEditOverride}
			<button
				type="button"
				class="flex shrink-0 items-center p-1.5 text-muted-foreground hover:text-destructive"
				onclick={handleRemoveOverride}
				aria-label={m.compose_override_remove()}
			>
				<TrashIcon class="size-4 shrink-0" />
			</button>
		{/if}
	</div>
{/snippet}

{#snippet projectContainersTab(project: Project)}
	<Tabs.Content value="containers" layout="table">
		{#if selectedTab === 'containers' && canListContainers}
			{@render configurationErrorNotice()}
			{#key `${envId}:${project.id}`}
				<ProjectContainersPanel projectId={project.id} environmentId={envId} />
			{/key}
		{/if}
	</Tabs.Content>
{/snippet}

{#snippet projectLogsTab(project: Project)}
	<Tabs.Content value="logs" class="h-full min-h-0">
		{#if selectedTab === 'logs' && canViewProjectLogs}
			{#key project.id}
				<ProjectsLogsPanel projectId={project.id} environmentId={envId} bind:autoScroll={autoScrollStackLogs} />
			{/key}
		{/if}
	</Tabs.Content>
{/snippet}

{#snippet selectedIncludeEditor(project: Project, selectedIncludeTab: string)}
	{@const includeFile = project?.includeFiles?.find((f) => f.relativePath === selectedIncludeTab)}
	{@const workspaceEntry = projectWorkspaceEntries.find((f) => f.relativePath === selectedIncludeTab)}
	{@const dirFile = !includeFile ? workspaceEntry : undefined}
	{@const sourceLocked = workspaceEntry?.locked === true}
	{#if projectWorkspaceLoadErrors[selectedIncludeTab]}
		<div class="flex h-full min-h-0 items-center justify-center rounded-lg border px-4 text-sm text-destructive">
			{projectWorkspaceLoadErrors[selectedIncludeTab]}
		</div>
	{:else if includeFile && includeFilesState[includeFile.relativePath] !== undefined}
		<CodePanel
			bind:open={includeFilesPanelStates[includeFile.relativePath]}
			title={includeFile.relativePath}
			language="yaml"
			validationMode="compose"
			bind:value={includeFilesState[includeFile.relativePath]}
			readOnly={sourceLocked}
			bind:hasErrors={includeFilesHasErrors[includeFile.relativePath]}
			bind:validationReady={includeFilesValidationReady[includeFile.relativePath]}
			fileId={`project:${projectId}:include:${includeFile.relativePath}`}
			originalValue={serverIncludeFiles[includeFile.relativePath] ?? ''}
			enableDiff={true}
			editorContext={codeEditorContext}
		/>
	{:else if dirFile && loadedDirectoryFileContents[dirFile.relativePath] !== undefined}
		<CodePanel
			open={true}
			title={dirFile.relativePath}
			language="env"
			value={loadedDirectoryFileContents[dirFile.relativePath]}
			readOnly={true}
		/>
	{:else}
		<div class="flex h-full min-h-0 items-center justify-center rounded-lg border text-muted-foreground">
			{m.common_loading()}
		</div>
	{/if}
{/snippet}

{#snippet gitSourceNotice()}
	{#if gitOwnsFiles}
		<Alert.Root variant="default" class="mb-4">
			<AlertIcon class="size-4" />
			<Alert.Title>{m.git()} {m.read_only_label()}</Alert.Title>
			<Alert.Description>
				{m.git_managed_readonly_alert()}
				<span class="mt-2 block text-xs text-muted-foreground">{m.git_managed_env_note()}</span>
			</Alert.Description>
		</Alert.Root>
	{/if}
{/snippet}

{#snippet configurationErrorNotice()}
	{#if configurationErrorMessage}
		<Alert.Root variant="destructive" class="mb-4">
			<AlertIcon class="size-4" />
			<Alert.Title>{m.env_file_unreadable_title()}</Alert.Title>
			<Alert.Description>{configurationErrorMessage}</Alert.Description>
		</Alert.Root>
	{/if}
{/snippet}

{#snippet composeFilesNotice()}
	{#if composeFiles.length > 1}
		<Alert.Root variant="default" class="mb-4">
			<AlertIcon class="size-4" />
			<Alert.Title>{m.compose_multiple_files_title()}</Alert.Title>
			<Alert.Description>
				{m.compose_multiple_files_description()}
				<div class="mt-2 flex flex-wrap gap-1.5">
					{#each withOccurrenceKeys(composeFiles) as file (file.key)}
						<span class="rounded-xl bg-muted px-1.5 py-0.5 font-mono text-xs">{file.value}</span>
					{/each}
				</div>
			</Alert.Description>
		</Alert.Root>
	{/if}
{/snippet}

{#snippet envUnavailable()}
	<div
		class="flex h-full min-h-0 flex-1 items-center justify-center rounded-lg border border-border px-4 text-center text-sm text-muted-foreground"
	>
		{m.env_file_unavailable()}
	</div>
{/snippet}

{#snippet activeWorkspaceEditor()}
	{#key activeTreeTab}
		{#if activeTreeTab === 'compose'}
			<CodePanel
				variant="plain"
				{...composePanelProps()}
				bind:open={composeOpen}
				bind:value={inputs.composeContent.value}
				bind:hasErrors={composeHasErrors}
				bind:validationReady={composeValidationReady}
				bind:outlineOpen={treeOutlineOpen}
				bind:diffOpen={treeDiffOpen}
				bind:commandPaletteOpen={treeCommandPaletteOpen}
			/>
		{:else if activeTreeTab === 'override'}
			<div class="flex min-h-0 flex-1 flex-col">
				<div class="flex shrink-0 items-center justify-between gap-2 border-b border-border px-3 py-2">
					<p class="text-xs text-muted-foreground">
						{m.compose_override_hint()}
					</p>
					{#if canEditOverride}
						<button
							type="button"
							class="flex shrink-0 items-center gap-1 text-xs font-medium text-muted-foreground hover:text-destructive"
							onclick={handleRemoveOverride}
						>
							<TrashIcon class="size-3.5 shrink-0" />
							<span>{m.compose_override_remove()}</span>
						</button>
					{/if}
				</div>
				<CodePanel
					variant="plain"
					open={true}
					{...overridePanelProps()}
					bind:value={inputs.overrideContent.value}
					bind:hasErrors={overrideHasErrors}
					bind:validationReady={overrideValidationReady}
					bind:outlineOpen={treeOutlineOpen}
					bind:diffOpen={treeDiffOpen}
					bind:commandPaletteOpen={treeCommandPaletteOpen}
				/>
			</div>
		{:else if activeTreeTab === 'env'}
			{#if configurationError}
				{@render envUnavailable()}
			{:else}
				<CodePanel
					variant="plain"
					{...envPanelProps()}
					bind:open={envOpen}
					bind:value={inputs.envContent.value}
					bind:hasErrors={envHasErrors}
					bind:validationReady={envValidationReady}
					bind:outlineOpen={treeOutlineOpen}
					bind:diffOpen={treeDiffOpen}
					bind:commandPaletteOpen={treeCommandPaletteOpen}
				/>
			{/if}
		{:else if activeTreeTab.startsWith('file:')}
			{@const relativePath = activeTreeTab.slice(5)}
			{@render workspaceFileEditor(relativePath)}
		{/if}
	{/key}
{/snippet}

{#snippet includeFileNavigation(project: Project)}
	{#if project.includeFiles?.length}
		<div class="rounded-lg border border-border bg-card">
			<div class="scrollbar-hide flex gap-2 overflow-x-auto border-b border-border p-2">
				{#each project?.includeFiles ?? [] as includeFile (includeFile.relativePath)}
					<ArcaneButton
						action="base"
						tone={selectedIncludeTab === includeFile.relativePath ? 'outline-primary' : 'ghost'}
						class="shrink-0"
						onclick={() => toggleIncludeFileTab(includeFile.relativePath)}
						icon={FileTextIcon}
						customLabel={includeFile.relativePath}
					/>
				{/each}
			</div>
		</div>
	{/if}
{/snippet}

{#snippet composeOverrideEditor()}
	{@const overrideExpanded = overrideActive && overrideOpen}
	<div class="flex min-h-0 flex-1 flex-col gap-2">
		{#if overrideExpanded}
			<button
				type="button"
				class="flex shrink-0 items-center gap-2 rounded-lg border border-border bg-card px-2 py-2 text-sm font-medium hover:text-foreground"
				aria-expanded="false"
				onclick={() => (overrideOpen = false)}
			>
				<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
				<CodeIcon class="size-4 shrink-0 text-muted-foreground" />
				<span class="truncate">{composeFileName}</span>
				{#if composeHasChanges}
					<span class="size-1.5 shrink-0 rounded-full bg-primary" role="img" aria-label={m.common_unsaved_changes()}></span>
				{/if}
			</button>
		{:else}
			<div class="flex min-h-0 flex-1 flex-col">
				<CodePanel
					{...composePanelProps()}
					bind:open={composeOpen}
					bind:value={inputs.composeContent.value}
					bind:hasErrors={composeHasErrors}
					bind:validationReady={composeValidationReady}
				/>
			</div>
		{/if}
		{#if overrideActive}
			<div
				class="flex min-h-0 flex-col overflow-hidden rounded-lg border border-border bg-card {overrideExpanded
					? 'flex-1'
					: 'shrink-0'}"
			>
				{@render overrideEditorToolbar(overrideExpanded)}
				{#if overrideExpanded}
					<div class="flex min-h-0 flex-1 flex-col">
						<CodePanel
							{...overridePanelProps()}
							variant="plain"
							bind:value={inputs.overrideContent.value}
							bind:hasErrors={overrideHasErrors}
							bind:validationReady={overrideValidationReady}
							bind:outlineOpen={overrideOutlineOpen}
							bind:diffOpen={overrideDiffOpen}
							bind:commandPaletteOpen={overrideCommandPaletteOpen}
						/>
					</div>
				{/if}
			</div>
		{:else if canEditOverride}
			<button
				type="button"
				class="flex shrink-0 items-center gap-2 rounded-lg border border-dashed border-border px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-card hover:text-foreground"
				onclick={handleAddOverride}
			>
				<CreateFileIcon class="size-4 shrink-0" />
				<span>{m.compose_override_add()}</span>
			</button>
		{/if}
	</div>
{/snippet}

{#snippet projectHeader(project: Project)}
	<div class="flex min-w-0 items-center gap-2.5">
		<IconImage
			src={getThemedIconUrl(project, mode.current)}
			alt={project.name}
			fallback={ProjectsIcon}
			class="size-6"
			containerClass="size-9 shrink-0 bg-transparent ring-0"
		/>
		<EditableName
			bind:value={inputs.name.value}
			displayValue={effectiveName}
			bind:ref={nameInputRef}
			variant="inline"
			error={inputs.name.error ?? undefined}
			originalValue={serverName}
			canEdit={canEditName}
			disabledMessage={nameDisabledMessage}
			onCommit={saveNameIfChanged}
			class="min-w-0"
		/>
		{@render projectStatus(project)}
		{#if project.isArchived}
			<Badge variant="gray" minWidth="20">{m.projects_archived_badge()}</Badge>
		{/if}
	</div>
{/snippet}

{#snippet projectHeaderLinks(project: Project)}
	{#if project.urls && project.urls.length > 0}
		<div class="mt-1 flex min-w-0 flex-wrap items-center gap-1.5">
			{#each project.urls as url (url)}
				<a
					class="inline-flex h-6 max-w-40 min-w-0 items-center gap-1.5 rounded-lg border border-info/20 bg-background/70 px-2.5 text-xs font-semibold ring-offset-background transition-colors hover:border-info/40 hover:bg-info/10 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:outline-none sm:max-w-56 md:max-w-72 dark:bg-info/20 dark:hover:bg-info/30"
					href={toSafeHref(url)}
					target="_blank"
					rel="external noopener noreferrer"
					title={url}
				>
					<GlobeIcon class="size-3 text-info" />
					<span class="truncate">{formatUrlLabel(url)}</span>
				</a>
			{/each}
		</div>
	{/if}

	{#if project.lastSyncCommit}
		{@const commitUrl = project.gitRepositoryURL
			? toGitRouteUrl(project.gitRepositoryURL, 'commit', project.lastSyncCommit, '', project.gitRepositoryProvider)
			: null}
		<div class="mt-1 flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
			<div class="flex items-center gap-1.5">
				<span class="hidden sm:inline">{m.commit()}:</span>
				{#if commitUrl}
					<a
						href={commitUrl}
						target="_blank"
						rel="external"
						class="font-mono transition-colors hover:text-primary sm:rounded sm:bg-muted sm:px-1.5 sm:py-0.5"
					>
						{project.lastSyncCommit}
					</a>
				{:else}
					<span class="font-mono sm:rounded sm:bg-muted sm:px-1.5 sm:py-0.5">
						{project.lastSyncCommit}
					</span>
				{/if}
			</div>
		</div>
	{/if}
{/snippet}

{#if project && focusedFile && !project.isDiscovered}
	<ResourceDetailLayout
		title={workspaceFileBasename(focusedFile)}
		icon={focusedFrom === 'secrets' ? SecretsIcon : ConfigsIcon}
		backUrl={focusedBack}
		actions={[
			{
				id: 'reset',
				action: 'base',
				label: m.common_reset(),
				placement: 'secondary',
				disabled: !hasChanges || isLoading.saving,
				onclick: () => rebaseEditorDraft(project)
			},
			{
				id: 'save',
				action: 'save',
				label: m.common_save(),
				placement: 'primary',
				disabled: !canSave,
				loading: isLoading.saving,
				onclick: () => void handleSaveChanges()
			}
		]}
	>
		<p role="status" class="text-sm text-muted-foreground">
			{hasChanges ? m.common_unsaved_changes() : m.common_all_changes_saved()}
		</p>
		<div class="flex min-h-80 flex-col">
			{@render workspaceFileEditor(focusedFile)}
		</div>
	</ResourceDetailLayout>
{:else if project}
	<TabbedPageLayout
		{backUrl}
		backLabel={m.common_back()}
		{tabItems}
		{selectedTab}
		onTabChange={(value: string) => {
			userSelectedTabProjectId = project.id;
			selectedTab = value as ProjectTab;
			urlTab.select(value);
			persistPrefs();
		}}
	>
		{#snippet headerInfo()}
			{@render projectHeader(project)}
		{/snippet}

		{#snippet headerActions()}
			{#if project.isDiscovered}
				{@const onboardHref = projectOnboardHref(project, envId)}
				{#if onboardHref}
					<ArcaneButton action="create" customLabel={m.onboard_project()} href={resourceDetailHref(onboardHref)} />
				{/if}
			{:else if viewOnly}
				{#if hasPermission('projects:update', envId) && !project.isArchived}
					<ArcaneButton
						action="edit"
						customLabel={m.storage_edit_workspace()}
						onclick={() => {
							const url = new URL(page.url.href);
							url.searchParams.delete('viewOnly');
							void goto(url);
						}}
					/>
				{/if}
			{:else}
				{#if hostChangeAllowed}
					<ArcaneButton
						action="edit"
						tone="outline"
						customLabel={m.deployment_change_host()}
						onclick={openDeployHost}
						disabled={savingHost}
					/>
				{/if}
				<ActionButtons
					id={project.id}
					environmentId={envId}
					name={project.name}
					type="project"
					itemState={project.status}
					{hasBuildDirective}
					disableRedeploy={!!project.redeployDisabled}
					archived={!!project.isArchived}
					sourceEditor={selectedTab === 'compose'}
					disabled={savingHost ||
						composeActionsBlocked ||
						(selectedTab === 'compose' && (!serverComposeContent || isLoading.saving || (hasChanges && !canSave)))}
					disabledReason={composeActionsBlocked ? m.env_file_unreadable_title() : undefined}
					bind:startLoading={isLoading.deploying}
					bind:stopLoading={isLoading.stopping}
					bind:restartLoading={isLoading.restarting}
					bind:removeLoading={isLoading.removing}
					bind:redeployLoading={isLoading.redeploying}
					onActionComplete={() => {
						void refreshProjectDetails();
						void queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(envId) });
					}}
					onRefresh={async () => {
						await refreshProjectDetails({
							clearLoadedFileCache: true
						});
						await Promise.all([
							queryClient.invalidateQueries({ queryKey: queryKeys.projects.workspace(envId, projectId) }),
							queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(envId) })
						]);
					}}
					extraActions={projectExtraActions}
					hasUnsavedChanges={hasChanges}
					onSaveChanges={handleSaveChanges}
				/>
			{/if}
		{/snippet}

		{#snippet tabContent()}
			<Tabs.Content value="overview" layout="panel">
				<div class="space-y-4 rounded-lg border border-border p-4 sm:p-6">
					<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
						<KeyValueCard label={m.common_name()}>{project.name}</KeyValueCard>
						<KeyValueCard label={m.common_status()}>{@render projectStatus(project)}</KeyValueCard>
						<KeyValueCard label={m.deployment_host()}>{environmentName(envId)}</KeyValueCard>
						<KeyValueCard label={m.source()}
							>{project.isDiscovered ? m.deployment_discovered() : m.deployment_saved_project()}</KeyValueCard
						>
						<KeyValueCard label={m.deployment_last_updated()}>{formatOptionalDateTime(project.updatedAt)}</KeyValueCard>
						<KeyValueCard label={m.containers()}>{projectContainerCounts(project)?.text ?? '—'}</KeyValueCard>
						<KeyValueCard label={m.common_working_directory()}>{project.path}</KeyValueCard>
						<KeyValueCard label={m.services()}>{project.serviceCount ?? m.common_unknown()}</KeyValueCard>
					</div>
					<div class="flex flex-wrap gap-3">
						<ProjectTagEditor
							tags={project.tags ?? []}
							availableTags={availableProjectTags}
							canEdit={canUpdateProject}
							onToggle={handleProjectTagToggle}
						/>
						<ProjectUpdateItem
							updateInfo={project.updateInfo}
							environmentId={envId}
							onCheck={handleCheckProjectUpdates}
							checking={checkProjectUpdatesMutation.isPending}
							disabled={!!project.isDiscovered || !!project.isArchived || composeActionsBlocked}
						/>
					</div>
					{@render projectHeaderLinks(project)}
				</div>
			</Tabs.Content>
			{@render projectContainersTab(project)}

			<Tabs.Content value="deploy">
				<div class="space-y-4">
					<PageCard title={m.deployment_host()} description={environmentName(envId)}>
						{#if hostChangeAllowed && changingHost}
							<form class="space-y-2" onsubmit={saveDeployHost}>
								<div class="flex flex-wrap items-center gap-2">
									<select
										class="min-w-0 rounded-md border bg-background p-2"
										aria-label={m.deployment_host()}
										bind:value={hostDestination}
										required
										disabled={savingHost}
									>
										<option value="" disabled>{m.deployment_host()}</option>
										{#each hostChoices as host (host.id)}<option value={host.id}>{host.name}</option>{/each}
									</select>
									<ArcaneButton
										type="submit"
										action="save"
										customLabel={m.deployment_save_host()}
										disabled={!hostDestination || savingHost}
										loading={savingHost}
									/>
									<ArcaneButton action="cancel" disabled={savingHost} onclick={() => (changingHost = false)} />
								</div>
								<p class="text-sm text-muted-foreground">{m.deployment_host_move_details()}</p>
								{#if hostError}<p role="alert">{hostError}</p>{/if}
							</form>
						{:else if canChangeHost && project.status !== 'stopped'}
							<p class="text-sm text-muted-foreground">{m.deployment_stop_to_change_host()}</p>
						{/if}
					</PageCard>
					{#if serverComposeContent}
						<SourceDocument
							title={project.isDiscovered ? m.deployment_observed_compose() : m.deployment_saved_compose()}
							value={serverComposeContent}
							language="yaml"
						>
							{#snippet actions()}
								{#if canEditCompose && !project.isDiscovered}
									<ArcaneButton
										action="edit"
										onclick={() => {
											selectedTab = 'compose';
											urlTab.select('compose');
										}}
									/>
								{/if}
							{/snippet}
						</SourceDocument>
						{#if serverOverrideContent}
							<SourceDocument title={m.compose_override_file()} value={serverOverrideContent} language="yaml" />
						{/if}
					{:else}
						<p role="status">{m.compose_source_unavailable()}</p>
					{/if}
				</div>
			</Tabs.Content>

			{@render projectComposeTab(project)}

			{#each ['networks', 'volumes'] as const as kind (kind)}
				<Tabs.Content value={kind} layout="table">
					{#if selectedTab === kind}
						{#key `${envId}:${project.id}:${kind}`}
							<ProjectAttachedResources {kind} projectId={project.id} environmentId={envId} />
						{/key}
					{/if}
				</Tabs.Content>
			{/each}
			{#each ['configs', 'secrets'] as const as kind (kind)}
				<Tabs.Content value={kind} layout="table">
					{#if selectedTab === kind}
						<ProjectFileResources {kind} resources={project.fileResources?.[kind] ?? []} onOpenFile={openProjectBackingFile} />
					{/if}
				</Tabs.Content>
			{/each}

			{@render projectLogsTab(project)}
		{/snippet}
	</TabbedPageLayout>
{:else}
	<div class="flex min-h-screen items-center justify-center">
		<div class="text-center">
			<div class="mb-6 inline-flex rounded-full bg-muted/50 p-6">
				<ProjectsIcon class="size-10 text-muted-foreground" />
			</div>
			<h2 class="mb-3 text-2xl font-medium">
				{data.error ? m.common_action_failed() : m.common_not_found_title({ resource: m.project() })}
			</h2>
			<p class="mb-8 max-w-md text-center text-muted-foreground">
				{data.error ||
					m.common_not_found_description({
						resource: m.project().toLowerCase()
					})}
			</p>
			<ArcaneButton
				action="base"
				tone="outline"
				href="/projects"
				icon={ArrowLeftIcon}
				customLabel={m.common_back_to({ resource: m.projects_title() })}
			/>
		</div>
	</div>
{/if}
