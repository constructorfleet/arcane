<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery, skipToken, useQueryClient } from '@tanstack/svelte-query';
	import { PersistedState } from 'runed';
	import { onMount, tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { SvelteMap } from 'svelte/reactivity';

	import { ActionButtonGroup } from '#lib/components/action-button-group/index.js';
	import type { ActionButton } from '#lib/components/action-button-group/types.js';
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import InUseStatus from '#lib/components/arcane-table/cells/in-use-status.svelte';
	import CodePanel from '#lib/components/code-panel.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog//index.js';
	import EditorTabStrip from '#lib/components/editor-tab-strip.svelte';
	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import ResourceConsumers from '#lib/components/resource-consumers.svelte';
	import { DetailSection, KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import RawInspect from '#lib/components/resource-detail/raw-inspect.svelte';
	import { swarmManagerQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	// fallow-ignore-file code-duplication -- useUrlTab initialization is the hook's intended per-page integration surface
	import * as Card from '#lib/components/ui/card/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ResponsiveDialog } from '#lib/components/ui/responsive-dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { useEnvironmentSettings } from '#lib/hooks/use-environment-settings.svelte.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import { useWorkspaceFolders } from '#lib/hooks/use-workspace-folders.svelte.js';
	import { VolumesIcon, TagIcon, InfoIcon, ContainersIcon, FileTextIcon, AlertIcon, OverviewIcon } from '#lib/icons/index.js';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { volumeWorkspaceFolderQuery, volumeWorkspaceStorageQuery } from '#lib/query/volumes.js';
	import { volumeBackupService } from '#lib/services/volume-backup-service.js';
	import { volumeService } from '#lib/services/volume-service.js';
	import { volumeWorkspaceService } from '#lib/services/volume-workspace-service.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import type { VolumeWorkspaceFileContent } from '#lib/types/ui/volume.js';
	import type { VolumeBackupEntry, VolumeWorkspaceFileChange, Volume } from '#lib/types/volume.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { composeTreeSplitProps } from '#lib/utils/compose-flow.js';
	import { environmentHref } from '#lib/utils/environments.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import {
		buildWorkspaceMultipartUpdate,
		isWorkspaceFileSelectionUnder,
		joinWorkspaceFilePath,
		remapSelectedWorkspaceFileKey,
		remapWorkspaceFileRecord,
		removeWorkspaceFileRecord,
		readWorkspaceUpload,
		validateWorkspaceFileName,
		workspaceFileBasename,
		workspaceFileLanguage,
		workspaceFileParentPath,
		workspaceFilePathMatches,
		workspaceFileServerPath
	} from '#lib/utils/workspace-files.js';

	import VolumeAgentRecords from '../components/volume-agent-records.svelte';
	import BackupList from '../components/volume-backup-table.svelte';
	import VolumeFilesystemUsage from '../components/volume-filesystem-usage.svelte';
	import { volumeWorkspaceReadOnlyMessage } from '../components/volume-workspace-utils';

	let { data } = $props();
	let volume = $derived(data.volume);
	let active = true;

	const currentEnvId = $derived(data.envId);
	const logicalVolume = $derived(data.logicalVolume);
	const ownerName = $derived(volume?.labels?.['com.docker.stack.namespace'] ?? '');
	const ownerManager = createQuery(() => ({
		...swarmManagerQueryOptions({
			environmentId: currentEnvId,
			clusterId: logicalVolume?.clusterId ?? volume?.clusterId,
			nodeId: volume?.nodeId,
			permission: 'swarm-stacks:read'
		}),
		enabled: !!ownerName
	}));
	const environmentSettings = useEnvironmentSettings(() => currentEnvId);
	const volumeSettings = $derived(environmentSettings.current?.runtime);
	// Until the backup volume name is known, the volume cannot be removed.
	const backupVolumeName = $derived(volumeSettings ? volumeSettings.backupVolumeName || 'arcane-backups' : undefined);
	const isBackupVolume = $derived(!backupVolumeName || volume?.name === backupVolumeName);

	const canDeleteVolume = $derived(hasPermission('volumes:delete', currentEnvId));
	const canReadVolume = $derived(hasPermission('volumes:read', currentEnvId));
	const canUploadVolume = $derived(hasPermission('volumes:upload', currentEnvId));
	const canBackupVolume = $derived(hasPermission('volumes:backup', currentEnvId));
	const volumeWorkspaceMaxFileSizeMb = $derived(environmentSettings.current?.values.volumeWorkspaceMaxFileSizeMb ?? 10);

	const isLoading = $state({ remove: false, save: false });
	const createdDate = $derived(volume?.createdAt ? formatDateTimeShort(volume.createdAt) : m.common_unknown());

	const tabItems = $derived([
		{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
		{ value: 'inspect', label: m.common_inspect() },
		{ value: 'containers', label: m.containers() },
		{ value: 'services', label: m.services() },
		{ value: 'workspace', label: m.workspace() },
		{ value: 'backups', label: m.volumes_nav_backups() }
	]);
	const urlTab = useUrlTab({
		validTabs: () => tabItems.map((tab) => tab.value),
		aliases: () => ({ config: 'inspect' }),
		defaultTab: () => 'overview'
	});
	const selectedTab = $derived(urlTab.value);
	const filesystemStorage = createQuery(() => ({
		...volumeWorkspaceStorageQuery(currentEnvId, volume?.name ?? ''),
		enabled:
			!!volume?.name &&
			selectedTab === 'overview' &&
			canReadVolume &&
			(!logicalVolume || logicalVolume.workspaceState === 'active')
	}));

	const queryClient = useQueryClient();

	let workspaceRequested = $state(false);
	const workspaceEnabled = $derived(
		!!volume?.name &&
			selectedTab === 'workspace' &&
			workspaceRequested &&
			canReadVolume &&
			(!logicalVolume || logicalVolume.workspaceState === 'active')
	);
	let workspaceFileChanges = $state<VolumeWorkspaceFileChange[]>([]);
	let workspaceFileContents = $state<Record<string, string>>({});
	let loadedWorkspaceFileContents = $state<Record<string, string>>({});
	let workspaceFileMetadata = $state<Record<string, VolumeWorkspaceFileContent>>({});
	let workspaceFileLoadErrors = $state<Record<string, string>>({});
	let failedImagePreview = $state('');
	let workspaceFileLoading = $state<Record<string, boolean>>({});
	let workspaceRestoreRecords = $state<Record<string, true>>({});
	let workspaceStagedFiles = $state<Record<string, File>>({});
	let workspaceStagedUploadedText = $state<Record<string, string>>({});
	const workspaceFileLoadVersions = new SvelteMap<string, number>();
	let selectedWorkspaceFile = $state('');
	let openWorkspaceTabs = $state<string[]>([]);
	let workspaceTreePaneWidth = $state(420);
	type VolumeWorkspaceUIPrefs = { selectedFile: string; openTabs: string[] };
	let workspacePrefs: PersistedState<VolumeWorkspaceUIPrefs> | null = null;
	let lastWorkspacePrefsKey = '';

	let showWorkspaceRestore = $state(false);
	let workspaceRestorePath = $state('');
	let workspaceBackups = $state<VolumeBackupEntry[]>([]);
	let selectedWorkspaceBackupId = $state('');
	let loadingWorkspaceBackups = $state(false);
	const workspaceBackupPathQuery = createQuery(() => {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		const backupId = selectedWorkspaceBackupId;
		const path = workspaceRestorePath;
		return {
			queryKey: queryKeys.volumes.backupHasPath(environmentId, volumeName ?? '', backupId, path),
			queryFn: volumeName ? () => volumeBackupService.backupHasPath(backupId, `/${path}`, environmentId) : skipToken,
			enabled: !!volumeName && showWorkspaceRestore && !!backupId && !!path && canReadVolume && canBackupVolume,
			retry: false
		};
	});
	const checkingWorkspaceBackup = $derived(workspaceBackupPathQuery.isFetching);
	const workspaceBackupHasPath = $derived.by(() => {
		if (workspaceBackupPathQuery.isFetching || workspaceBackupPathQuery.error) return null;
		return workspaceBackupPathQuery.data ?? null;
	});

	const workspaceFolders = useWorkspaceFolders({
		folderQuery: (path) => volumeWorkspaceFolderQuery(currentEnvId, volume?.name ?? '', path),
		enabled: () => workspaceEnabled,
		changes: () => workspaceFileChanges
	});
	$effect(() => {
		if (workspaceEnabled && workspaceFolders.root?.data) {
			// Opening Workspace may have started the helper required by the volume list's usage column.
			void queryClient.invalidateQueries({ queryKey: queryKeys.volumes.all, refetchType: 'none' });
		}
	});

	const visibleWorkspaceFiles = $derived.by(() =>
		workspaceFolders.displayFiles.map((file) => {
			const modeType = file.mode?.[0];
			const metadata = workspaceFileMetadata[file.relativePath];
			const editable = metadata?.editable ?? file.editable;
			return {
				...file,
				editable,
				readOnlyReason: metadata?.readOnlyReason ?? file.readOnlyReason,
				locked:
					!file.isDirectory &&
					(editable === false || file.isSymlink === true || (!!modeType && modeType !== '-' && modeType !== 'd'))
			};
		})
	);
	const workspaceFilePaths = $derived.by(() => new Set(visibleWorkspaceFiles.map((file) => file.relativePath)));
	const changedWorkspaceTextPaths = $derived.by(() =>
		Object.keys(workspaceFileContents).filter(
			(relativePath) => workspaceFileContents[relativePath] !== loadedWorkspaceFileContents[relativePath]
		)
	);
	const hasWorkspaceChanges = $derived(workspaceFileChanges.length > 0 || changedWorkspaceTextPaths.length > 0);
	const canSaveWorkspace = $derived(
		hasWorkspaceChanges &&
			!isLoading.save &&
			workspaceFileChanges.every((change) => {
				switch (change.operation) {
					case 'create_file':
					case 'create_folder':
					case 'update_file':
						return canUploadVolume;
					case 'rename':
					case 'move':
						return canUploadVolume && canDeleteVolume;
					case 'delete':
						return canDeleteVolume;
					case 'restore_file':
						return canBackupVolume;
				}
			}) &&
			(changedWorkspaceTextPaths.length === 0 || canUploadVolume)
	);
	const validWorkspaceTabs = $derived(
		openWorkspaceTabs.filter((key) => {
			if (!key.startsWith('file:')) return false;
			const entry = visibleWorkspaceFiles.find((file) => file.relativePath === key.slice(5));
			return !!entry && !entry.isDirectory;
		})
	);
	const activeWorkspaceTab = $derived(
		validWorkspaceTabs.includes(selectedWorkspaceFile) ? selectedWorkspaceFile : (validWorkspaceTabs[0] ?? '')
	);
	const workspaceTabs = $derived(
		validWorkspaceTabs.map((key) => {
			const relativePath = key.slice(5);
			return {
				key,
				label: workspaceFileBasename(relativePath),
				title: relativePath,
				iconClass: 'text-muted-foreground',
				pending:
					changedWorkspaceTextPaths.includes(relativePath) ||
					visibleWorkspaceFiles.find((file) => file.relativePath === relativePath)?.pending === true
			};
		})
	);
	const selectedWorkspaceEntry = $derived.by(() => {
		if (!activeWorkspaceTab.startsWith('file:')) return undefined;
		return visibleWorkspaceFiles.find((file) => file.relativePath === activeWorkspaceTab.slice(5));
	});
	const selectedWorkspaceMetadata = $derived(
		activeWorkspaceTab.startsWith('file:') ? workspaceFileMetadata[activeWorkspaceTab.slice(5)] : undefined
	);

	afterNavigate(async () => {
		workspaceRequested = selectedTab === 'workspace';
		initializeVolumePreferences();
		await tick();
		if (active && workspaceEnabled) loadSelectedWorkspaceFile();
	});

	function initializeVolumePreferences() {
		if (!active || !volume?.name) return;
		const key = `arcane.volume.workspace.ui:${currentEnvId}:${volume.name}`;
		if (lastWorkspacePrefsKey === key) return;
		lastWorkspacePrefsKey = key;
		workspacePrefs = new PersistedState<VolumeWorkspaceUIPrefs>(
			key,
			{ selectedFile: '', openTabs: [] },
			{
				storage: 'session',
				syncTabs: false
			}
		);
		selectedWorkspaceFile = workspacePrefs.current.selectedFile;
		openWorkspaceTabs = workspacePrefs.current.openTabs;
		workspaceFolders.reveal(
			[...openWorkspaceTabs, selectedWorkspaceFile].filter((key) => key.startsWith('file:')).map((key) => key.slice(5))
		);
		loadSelectedWorkspaceFile();
	}

	function persistWorkspacePrefs() {
		if (!workspacePrefs) return;
		workspacePrefs.current = { selectedFile: selectedWorkspaceFile, openTabs: openWorkspaceTabs };
	}

	function workspaceReadOnlyMessage(reason?: string): string {
		return volumeWorkspaceReadOnlyMessage(reason as VolumeWorkspaceFileContent['readOnlyReason'], volumeWorkspaceMaxFileSizeMb);
	}

	function closeWorkspaceTab(key: string) {
		const index = validWorkspaceTabs.indexOf(key);
		const remaining = validWorkspaceTabs.filter((tab) => tab !== key);
		openWorkspaceTabs = openWorkspaceTabs.filter((tab) => tab !== key);
		if (selectedWorkspaceFile === key) {
			selectedWorkspaceFile = remaining[Math.min(Math.max(index - 1, 0), remaining.length - 1)] ?? '';
		}
		persistWorkspacePrefs();
		loadSelectedWorkspaceFile();
	}

	function openWorkspaceFile(key: string) {
		const relativePath = key.startsWith('file:') ? key.slice(5) : '';
		const entry = visibleWorkspaceFiles.find((file) => file.relativePath === relativePath);
		if (!entry) return;
		if (entry.isDirectory) {
			selectedWorkspaceFile = key;
			persistWorkspacePrefs();
			loadSelectedWorkspaceFile();
			return;
		}
		if (!openWorkspaceTabs.includes(key)) openWorkspaceTabs = [...openWorkspaceTabs, key];
		selectedWorkspaceFile = key;
		persistWorkspacePrefs();
		loadSelectedWorkspaceFile();
	}

	async function loadWorkspaceFile(relativePath: string) {
		if (!active || !workspaceEnabled || !volume?.name) return;
		if (!relativePath || workspaceFileMetadata[relativePath] || workspaceFileLoading[relativePath]) return;
		const entry = visibleWorkspaceFiles.find((file) => file.relativePath === relativePath);
		if (!entry || entry.isDirectory) return;
		if (workspaceRestoreRecords[relativePath]) {
			workspaceFileMetadata = {
				...workspaceFileMetadata,
				[relativePath]: {
					path: entry.path,
					relativePath,
					name: entry.name,
					size: entry.size,
					mimeType: '',
					editable: false,
					readOnlyReason: 'restore_pending'
				}
			};
			return;
		}
		if (entry.isSymlink) {
			workspaceFileMetadata = {
				...workspaceFileMetadata,
				[relativePath]: {
					path: entry.path,
					relativePath,
					name: entry.name,
					size: entry.size,
					mimeType: '',
					editable: false,
					readOnlyReason: 'symlink'
				}
			};
			return;
		}
		const serverPath = workspaceFileServerPath(workspaceFileChanges, relativePath);
		if (serverPath === null) return;

		workspaceFileLoading = { ...workspaceFileLoading, [relativePath]: true };
		workspaceFileLoadErrors = removeWorkspaceFileRecord(workspaceFileLoadErrors, relativePath);
		const loadVersion = workspaceFileLoadVersions.get(relativePath) ?? 0;
		const requestedEnvId = currentEnvId;
		const requestedVolumeName = volume.name;
		try {
			const operationResult = await tryCatch(
				(async () => {
					const file = await volumeWorkspaceService.getWorkspaceFile(requestedVolumeName, serverPath, requestedEnvId);
					if (
						!active ||
						requestedEnvId !== currentEnvId ||
						requestedVolumeName !== volume?.name ||
						loadVersion !== (workspaceFileLoadVersions.get(relativePath) ?? 0)
					)
						return;
					workspaceFileMetadata = { ...workspaceFileMetadata, [relativePath]: file };
					if (file.editable) {
						const content = file.content ?? '';
						loadedWorkspaceFileContents = { ...loadedWorkspaceFileContents, [relativePath]: content };
						if (workspaceFileContents[relativePath] === undefined) {
							workspaceFileContents = { ...workspaceFileContents, [relativePath]: content };
						}
					}
				})()
			);
			if (operationResult.error !== null) {
				const error = operationResult.error;
				if (
					!active ||
					requestedEnvId !== currentEnvId ||
					requestedVolumeName !== volume?.name ||
					loadVersion !== (workspaceFileLoadVersions.get(relativePath) ?? 0)
				)
					return;
				workspaceFileLoadErrors = {
					...workspaceFileLoadErrors,
					[relativePath]: error instanceof Error ? error.message : String(error)
				};
			}
		} finally {
			if (
				active &&
				requestedEnvId === currentEnvId &&
				requestedVolumeName === volume?.name &&
				loadVersion === (workspaceFileLoadVersions.get(relativePath) ?? 0)
			) {
				workspaceFileLoading = removeWorkspaceFileRecord(workspaceFileLoading, relativePath);
			}
		}
	}

	function loadSelectedWorkspaceFile() {
		if (!workspaceEnabled) return;
		if (!activeWorkspaceTab.startsWith('file:')) return;
		const relativePath = activeWorkspaceTab.slice(5);
		if (!workspaceFileMetadata[relativePath] && !workspaceFileLoadErrors[relativePath]) void loadWorkspaceFile(relativePath);
	}

	onMount(() => {
		const cache = queryClient.getQueryCache();
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		const loadAfterUpdate = async () => {
			await tick();
			if (!active || !volumeName) return;
			initializeVolumePreferences();
			loadSelectedWorkspaceFile();
		};
		const unsubscribe = cache.subscribe((event) => {
			if (!active || !volumeName || (event.type !== 'updated' && event.type !== 'observerResultsUpdated')) return;
			const backupPath = cache.find({
				queryKey: queryKeys.volumes.backupHasPath(environmentId, volumeName, selectedWorkspaceBackupId, workspaceRestorePath),
				exact: true
			});
			if (event.query === backupPath) {
				notifyWorkspaceBackupError(event.query.state.error);
			}
			if (event.type !== 'updated' || event.action.type !== 'success') return;
			if (cache.findAll({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) }).includes(event.query)) {
				void loadAfterUpdate();
			}
		});
		void loadAfterUpdate();
		notifyWorkspaceBackupError(workspaceBackupPathQuery.error);
		return () => {
			active = false;
			unsubscribe();
		};
	});

	async function createVolumeWorkspaceFile(parentPath: string, name: string) {
		const normalizedName = validateWorkspaceFileName(name);
		if (!normalizedName || !(await workspaceFolders.load(parentPath))) return;
		const relativePath = joinWorkspaceFilePath(parentPath, normalizedName);
		if (workspaceFilePaths.has(relativePath)) {
			toast.error(m.workspace_file_duplicate_name());
			return;
		}
		workspaceFileChanges = [...workspaceFileChanges, { operation: 'create_file', relativePath }];
		workspaceFileContents = { ...workspaceFileContents, [relativePath]: '' };
		loadedWorkspaceFileContents = { ...loadedWorkspaceFileContents, [relativePath]: '' };
		workspaceFileMetadata = {
			...workspaceFileMetadata,
			[relativePath]: {
				path: `/${relativePath}`,
				relativePath,
				name: normalizedName,
				size: 0,
				mimeType: 'text/plain',
				content: '',
				editable: true
			}
		};
		openWorkspaceFile(`file:${relativePath}`);
	}

	async function createVolumeWorkspaceFolder(parentPath: string, name: string) {
		const normalizedName = validateWorkspaceFileName(name);
		if (!normalizedName || !(await workspaceFolders.load(parentPath))) return;
		const relativePath = joinWorkspaceFilePath(parentPath, normalizedName);
		if (workspaceFilePaths.has(relativePath)) {
			toast.error(m.workspace_file_duplicate_name());
			return;
		}
		workspaceFileChanges = [...workspaceFileChanges, { operation: 'create_folder', relativePath }];
		selectedWorkspaceFile = `file:${relativePath}`;
		persistWorkspacePrefs();
		loadSelectedWorkspaceFile();
	}

	function remapVolumeWorkspaceState(oldPath: string, newPath: string) {
		workspaceFileContents = remapWorkspaceFileRecord(workspaceFileContents, oldPath, newPath);
		loadedWorkspaceFileContents = remapWorkspaceFileRecord(loadedWorkspaceFileContents, oldPath, newPath);
		workspaceFileMetadata = remapWorkspaceFileRecord(workspaceFileMetadata, oldPath, newPath);
		workspaceStagedFiles = remapWorkspaceFileRecord(workspaceStagedFiles, oldPath, newPath);
		workspaceStagedUploadedText = remapWorkspaceFileRecord(workspaceStagedUploadedText, oldPath, newPath);
		workspaceFileLoadErrors = remapWorkspaceFileRecord(workspaceFileLoadErrors, oldPath, newPath);
		for (const relativePath of Object.keys(workspaceFileLoading)) {
			if (workspaceFilePathMatches(relativePath, oldPath)) expireWorkspaceFileLoad(relativePath);
		}
		workspaceFileLoading = removeWorkspaceFileRecord(workspaceFileLoading, oldPath);
		workspaceRestoreRecords = remapWorkspaceFileRecord(workspaceRestoreRecords, oldPath, newPath);
		openWorkspaceTabs = openWorkspaceTabs.map((tab) => remapSelectedWorkspaceFileKey(tab, oldPath, newPath) ?? tab);
		const remappedSelection = remapSelectedWorkspaceFileKey(selectedWorkspaceFile, oldPath, newPath);
		if (remappedSelection) selectedWorkspaceFile = remappedSelection;
		persistWorkspacePrefs();
		loadSelectedWorkspaceFile();
	}

	function renameVolumeWorkspaceFile(relativePath: string, newName: string) {
		const normalizedName = validateWorkspaceFileName(newName);
		if (!normalizedName) return;
		const newPath = joinWorkspaceFilePath(workspaceFileParentPath(relativePath), normalizedName);
		if (newPath !== relativePath && workspaceFilePaths.has(newPath)) {
			toast.error(m.workspace_file_duplicate_name());
			return;
		}
		workspaceFileChanges = [...workspaceFileChanges, { operation: 'rename', relativePath, newName: normalizedName }];
		remapVolumeWorkspaceState(relativePath, newPath);
	}

	async function moveVolumeWorkspaceFile(relativePath: string, newParentPath: string) {
		if (newParentPath === workspaceFileParentPath(relativePath) || !(await workspaceFolders.load(newParentPath))) return;
		const entry = visibleWorkspaceFiles.find((file) => file.relativePath === relativePath);
		if (!entry) return;
		if (entry.isDirectory && newParentPath && workspaceFilePathMatches(newParentPath, relativePath)) {
			toast.error(m.workspace_file_invalid_move_destination());
			return;
		}
		const newPath = joinWorkspaceFilePath(newParentPath, workspaceFileBasename(relativePath));
		if (workspaceFilePaths.has(newPath)) {
			toast.error(m.workspace_file_duplicate_name());
			return;
		}
		workspaceFileChanges = [...workspaceFileChanges, { operation: 'move', relativePath, newParentPath }];
		remapVolumeWorkspaceState(relativePath, newPath);
	}

	function removeVolumeWorkspaceState(relativePath: string) {
		workspaceFileContents = removeWorkspaceFileRecord(workspaceFileContents, relativePath);
		loadedWorkspaceFileContents = removeWorkspaceFileRecord(loadedWorkspaceFileContents, relativePath);
		workspaceFileMetadata = removeWorkspaceFileRecord(workspaceFileMetadata, relativePath);
		workspaceStagedFiles = removeWorkspaceFileRecord(workspaceStagedFiles, relativePath);
		workspaceStagedUploadedText = removeWorkspaceFileRecord(workspaceStagedUploadedText, relativePath);
		workspaceFileLoadErrors = removeWorkspaceFileRecord(workspaceFileLoadErrors, relativePath);
		workspaceFileLoading = removeWorkspaceFileRecord(workspaceFileLoading, relativePath);
		workspaceRestoreRecords = removeWorkspaceFileRecord(workspaceRestoreRecords, relativePath);
		openWorkspaceTabs = openWorkspaceTabs.filter((tab) => !isWorkspaceFileSelectionUnder(tab, relativePath));
		if (isWorkspaceFileSelectionUnder(selectedWorkspaceFile, relativePath)) selectedWorkspaceFile = openWorkspaceTabs[0] ?? '';
		persistWorkspacePrefs();
		loadSelectedWorkspaceFile();
	}

	async function deleteVolumeWorkspaceFile(relativePath: string) {
		const entry = visibleWorkspaceFiles.find((file) => file.relativePath === relativePath);
		if (!entry) return;
		if (
			workspaceFileChanges.some(
				(change) =>
					(change.operation === 'rename' || change.operation === 'move') &&
					(entry.pending || workspaceFilePathMatches(change.relativePath, relativePath))
			)
		) {
			workspaceFileChanges = [...workspaceFileChanges, { operation: 'delete', relativePath, recursive: entry.isDirectory }];
			removeVolumeWorkspaceState(relativePath);
			return;
		}
		if (
			workspaceFileChanges.some(
				(change) =>
					(change.operation === 'create_file' || change.operation === 'create_folder') &&
					workspaceFilePathMatches(relativePath, change.relativePath)
			)
		) {
			workspaceFileChanges = workspaceFileChanges.filter(
				(change) => !workspaceFilePathMatches(change.relativePath, relativePath)
			);
			removeVolumeWorkspaceState(relativePath);
			return;
		}
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		if (!active || !volumeName) return;
		const result = await tryCatch(
			volumeWorkspaceService.updateWorkspace(
				volumeName,
				{ fileChanges: [{ operation: 'delete', relativePath, recursive: entry.isDirectory }] },
				[],
				environmentId
			)
		);
		if (!active || environmentId !== currentEnvId || volumeName !== volume?.name) return;
		await handleApiResultWithCallbacks({
			result,
			message: m.common_delete_failed({ resource: entry.name }),
			onSuccess: async (response) => {
				workspaceFolders.forget(relativePath);
				workspaceFileChanges = workspaceFileChanges.filter(
					(change) => !workspaceFilePathMatches(change.relativePath, relativePath)
				);
				removeVolumeWorkspaceState(relativePath);
				toast.success(m.common_delete_success({ resource: entry.name }), activityToastOptions(response.activityId));
				await queryClient.invalidateQueries({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) });
			}
		});
	}

	async function stageVolumeUpload(parentPath: string, file: File, overwrite: boolean) {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		if (!active || !volumeName) return;
		const relativePath = joinWorkspaceFilePath(parentPath, file.name);
		const existing = visibleWorkspaceFiles.find((entry) => entry.relativePath === relativePath);
		if (existing?.isDirectory) return;
		const upload = await readWorkspaceUpload(file, volumeWorkspaceMaxFileSizeMb);
		if (!active || environmentId !== currentEnvId || volumeName !== volume?.name) return;
		if (upload.error) return upload.error;
		if (upload.binary) {
			workspaceFileChanges = [...workspaceFileChanges, { operation: overwrite ? 'update_file' : 'create_file', relativePath }];
			workspaceStagedFiles = { ...workspaceStagedFiles, [relativePath]: file };
			workspaceFileContents = removeWorkspaceFileRecord(workspaceFileContents, relativePath);
			workspaceStagedUploadedText = removeWorkspaceFileRecord(workspaceStagedUploadedText, relativePath);
			workspaceFileMetadata = {
				...workspaceFileMetadata,
				[relativePath]: {
					path: `/${relativePath}`,
					relativePath,
					name: file.name,
					size: file.size,
					mimeType: file.type || 'application/octet-stream',
					editable: false,
					readOnlyReason: 'binary'
				}
			};
			openWorkspaceFile(`file:${relativePath}`);
			return;
		}
		const uploadedText = upload.content ?? '';
		workspaceFileChanges = [...workspaceFileChanges, { operation: overwrite ? 'update_file' : 'create_file', relativePath }];
		workspaceStagedFiles = { ...workspaceStagedFiles, [relativePath]: file };
		workspaceStagedUploadedText = { ...workspaceStagedUploadedText, [relativePath]: uploadedText };
		workspaceFileMetadata = {
			...workspaceFileMetadata,
			[relativePath]: {
				path: `/${relativePath}`,
				relativePath,
				name: file.name,
				size: file.size,
				mimeType: file.type || 'application/octet-stream',
				editable: true
			}
		};
		workspaceFileContents = { ...workspaceFileContents, [relativePath]: uploadedText };
		openWorkspaceFile(`file:${relativePath}`);
	}

	async function uploadVolumeWorkspaceFiles(parentPath: string, files: File[]): Promise<string | void> {
		const invalidFile = files.find((file) => !validateWorkspaceFileName(file.name));
		if (invalidFile) return m.workspace_file_invalid_name();
		if (new Set(files.map((file) => file.name)).size !== files.length) return m.workspace_file_duplicate_name();
		if (!(await workspaceFolders.load(parentPath))) return;
		const directoryCollision = files.find((file) =>
			visibleWorkspaceFiles.some(
				(entry) => entry.relativePath === joinWorkspaceFilePath(parentPath, file.name) && entry.isDirectory
			)
		);
		if (directoryCollision) return m.workspace_file_duplicate_name();

		const collisions = files.filter((file) => workspaceFilePaths.has(joinWorkspaceFilePath(parentPath, file.name)));
		for (const file of files.filter((candidate) => !collisions.includes(candidate))) {
			const error = await stageVolumeUpload(parentPath, file, false);
			if (error) return error;
		}
		if (collisions.length > 0) {
			openConfirmDialog({
				title: m.volumes_workspace_upload_collision_title(),
				message: m.volumes_workspace_upload_collision_message({
					paths: collisions.map((file) => joinWorkspaceFilePath(parentPath, file.name)).join('\n')
				}),
				confirm: {
					label: m.upload(),
					action: async () => {
						for (const file of collisions) {
							const error = await stageVolumeUpload(parentPath, file, true);
							if (error) toast.error(error);
						}
					}
				}
			});
		}
	}

	function clearVolumeWorkspaceDrafts() {
		for (const relativePath of Object.keys(workspaceFileLoading)) expireWorkspaceFileLoad(relativePath);
		workspaceFileChanges = [];
		workspaceFileContents = {};
		loadedWorkspaceFileContents = {};
		workspaceFileMetadata = {};
		workspaceStagedFiles = {};
		workspaceStagedUploadedText = {};
		workspaceFileLoadErrors = {};
		workspaceFileLoading = {};
		workspaceRestoreRecords = {};
	}

	function expireWorkspaceFileLoad(relativePath: string) {
		workspaceFileLoadVersions.set(relativePath, (workspaceFileLoadVersions.get(relativePath) ?? 0) + 1);
	}

	async function refreshRestoredVolumeWorkspace() {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		if (!active || !volumeName) return;
		await queryClient.cancelQueries({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) });
		if (!active || environmentId !== currentEnvId || volumeName !== volume?.name) return;
		clearVolumeWorkspaceDrafts();
		await queryClient.invalidateQueries({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) });
	}

	async function handleSaveVolumeWorkspace() {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		if (!active || !volumeName || !canSaveWorkspace) return;
		const update = buildWorkspaceMultipartUpdate(
			workspaceFileChanges,
			workspaceFileContents,
			loadedWorkspaceFileContents,
			workspaceStagedFiles,
			workspaceStagedUploadedText
		);
		isLoading.save = true;
		const result = await tryCatch(
			volumeWorkspaceService.updateWorkspace(volumeName, { fileChanges: update.fileChanges }, update.files, environmentId)
		);
		if (!active || environmentId !== currentEnvId || volumeName !== volume?.name) return;
		await handleApiResultWithCallbacks({
			result,
			message: m.common_save_failed(),
			setLoadingState: (value) => (isLoading.save = value),
			onSuccess: async (response) => {
				workspaceFolders.keepSaved(visibleWorkspaceFiles);
				clearVolumeWorkspaceDrafts();
				toast.success(m.volumes_workspace_save_success(), activityToastOptions(response.activityId));
				await queryClient.invalidateQueries({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) });
			}
		});
	}

	async function openWorkspaceRestoreDialog(relativePath: string) {
		const environmentId = currentEnvId;
		const name = volume?.name;
		if (!active || !name) return;
		workspaceRestorePath = relativePath;
		workspaceBackups = [];
		selectedWorkspaceBackupId = '';
		showWorkspaceRestore = true;
		loadingWorkspaceBackups = true;
		try {
			const operationResult = await tryCatch(
				(async () => {
					const response = await volumeBackupService.listBackups(name, { pagination: { page: 1, limit: 100 } }, environmentId);
					if (!active || environmentId !== currentEnvId || name !== volume?.name || workspaceRestorePath !== relativePath) return;
					workspaceBackups = response.data;
					selectedWorkspaceBackupId = response.data[0]?.id ?? '';
				})()
			);
			if (!active || environmentId !== currentEnvId || name !== volume?.name || workspaceRestorePath !== relativePath) return;
			if (operationResult.error !== null) {
				const error = operationResult.error;

				toast.error(error instanceof Error ? error.message : m.common_failed());
			}
		} finally {
			if (active && environmentId === currentEnvId && name === volume?.name && workspaceRestorePath === relativePath) {
				loadingWorkspaceBackups = false;
			}
		}
	}

	let lastWorkspaceBackupError: unknown;
	function notifyWorkspaceBackupError(error: unknown) {
		if (!active || !volume?.name || !showWorkspaceRestore || !error || error === lastWorkspaceBackupError) return;
		lastWorkspaceBackupError = error;
		if (error instanceof Error) toast.error(error.message);
		else toast.error(m.common_failed());
	}

	function stageWorkspaceRestore() {
		if (!active || !volume?.name || !workspaceRestorePath || !selectedWorkspaceBackupId || workspaceBackupHasPath !== true)
			return;
		workspaceFileChanges = [
			...workspaceFileChanges,
			{
				operation: 'restore_file',
				relativePath: workspaceRestorePath,
				backupId: selectedWorkspaceBackupId
			}
		];
		removeVolumeWorkspaceState(workspaceRestorePath);
		workspaceRestoreRecords = { ...workspaceRestoreRecords, [workspaceRestorePath]: true };
		showWorkspaceRestore = false;
		toast.success(m.volumes_workspace_restore_staged());
	}

	function formatWorkspaceBackupLabel(backup: VolumeBackupEntry): string {
		return `${backup.id} · ${bytes.format(backup.size, { unitSeparator: ' ' }) ?? '-'}`;
	}

	async function downloadVolumeWorkspaceFile(relativePath: string) {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		const serverPath = workspaceFileServerPath(workspaceFileChanges, relativePath);
		if (!active || !volumeName || serverPath === null) return;
		const operationResult = await tryCatch(
			(async () => {
				await volumeWorkspaceService.downloadWorkspaceFile(volumeName, serverPath, environmentId);
			})()
		);
		if (!active || environmentId !== currentEnvId || volumeName !== volume?.name) return;
		if (operationResult.error !== null) {
			const error = operationResult.error;

			toast.error(error instanceof Error ? error.message : m.common_download_error());
		}
	}

	async function handleRemoveVolumeConfirm(volumeName: string) {
		if (!active || !volume) return;
		const safeName = volumeName?.trim() || m.common_unknown();
		if (!backupVolumeName || safeName === backupVolumeName) return;
		const message = volume.inUse
			? `${m.volumes_remove_confirm_message({ name: safeName })}\n\n${m.volumes_remove_in_use_warning()}`
			: m.volumes_remove_confirm_message({ name: safeName });

		// The dialog outlives navigation, so it removes the volume from the environment it was opened for.
		const environmentId = currentEnvId;
		openConfirmDialog({
			title: m.common_remove_title({ resource: m.resource_volume() }),
			message,
			confirm: {
				label: m.common_remove(),
				destructive: true,
				action: async () => {
					isLoading.remove = true;
					await handleApiResultWithCallbacks({
						result: await tryCatch(volumeService.deleteVolume(safeName, environmentId)),
						message: m.volumes_remove_failed({ name: safeName }),
						setLoadingState: (value) => (isLoading.remove = value),
						onSuccess: async (data) => {
							toast.success(m.volumes_remove_success({ name: safeName }), activityToastOptions(extractActivityId(data)));
							goto(resolve('/(app)/volumes'));
						}
					});
				}
			}
		});
	}

	const actions: ActionButton[] = $derived.by(() => {
		const items: ActionButton[] = [];
		if (hasWorkspaceChanges) {
			items.push({
				id: 'save-workspace',
				action: 'save',
				placement: 'primary',
				label: m.common_save_changes(),
				loading: isLoading.save,
				disabled: !canSaveWorkspace,
				onclick: handleSaveVolumeWorkspace
			});
		}
		if (canDeleteVolume && !logicalVolume) {
			items.push({
				id: 'remove',
				action: 'remove',
				group: 'danger',
				destructive: true,
				placement: 'secondary',
				label: m.common_remove(),
				loading: isLoading.remove,
				disabled: isLoading.remove || isBackupVolume,
				onclick: () => handleRemoveVolumeConfirm(volume.name)
			});
		}
		return items;
	});

	async function stopWorkspaceLoad() {
		const environmentId = currentEnvId;
		const volumeName = volume?.name;
		workspaceRequested = false;
		urlTab.select('overview');
		if (volumeName) await queryClient.cancelQueries({ queryKey: queryKeys.volumes.workspace(environmentId, volumeName) });
	}

	function onTabChange(value: string) {
		if (value === 'workspace' && logicalVolume && selectedTab !== 'workspace' && !hasWorkspaceChanges) {
			const target = new URL(window.location.href);
			target.searchParams.set('tab', 'workspace');
			window.location.assign(target.href);
			return;
		}
		workspaceRequested = value === 'workspace';
		urlTab.select(value);
	}
</script>

{#snippet volumeWorkspaceFileEditor(volume: Volume, relativePath: string)}
	{@const previewKey = `${currentEnvId}:${volume.name}:${relativePath}`}
	{#if workspaceFileLoadErrors[relativePath]}
		<div class="flex h-full items-center justify-center px-4 text-sm text-destructive">
			{workspaceFileLoadErrors[relativePath]}
		</div>
	{:else if workspaceFileLoading[relativePath] || !selectedWorkspaceMetadata}
		<div class="flex h-full items-center justify-center text-muted-foreground">
			<Spinner class="size-5" />
		</div>
	{:else if selectedWorkspaceMetadata.editable && workspaceFileContents[relativePath] !== undefined}
		<CodePanel
			variant="plain"
			open={true}
			title={relativePath}
			language={workspaceFileLanguage(relativePath)}
			validationMode="none"
			bind:value={workspaceFileContents[relativePath]}
			readOnly={!canUploadVolume}
			fileId={`volume:${currentEnvId}:${volume.name}:${relativePath}`}
			originalValue={loadedWorkspaceFileContents[relativePath] ?? ''}
			enableDiff={true}
		/>
	{:else if selectedWorkspaceMetadata.previewData && ['image/png', 'image/jpeg', 'image/gif'].includes(selectedWorkspaceMetadata.mimeType) && failedImagePreview !== previewKey}
		<div class="flex h-full min-h-0 flex-col gap-4 p-4">
			<div class="flex min-h-0 flex-1 items-center justify-center overflow-auto rounded-lg border bg-muted/20 p-4">
				<img
					src={`data:${selectedWorkspaceMetadata.mimeType};base64,${selectedWorkspaceMetadata.previewData}`}
					alt={workspaceFileBasename(relativePath)}
					class="max-h-full max-w-full object-contain"
					onerror={() => (failedImagePreview = previewKey)}
				/>
			</div>
			<div class="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
				<span>{selectedWorkspaceMetadata.mimeType} · {bytes.format(selectedWorkspaceMetadata.size, { unitSeparator: ' ' })}</span>
				<ArcaneButton action="base" customLabel={m.common_download()} onclick={() => downloadVolumeWorkspaceFile(relativePath)} />
			</div>
		</div>
	{:else}
		<div class="flex h-full items-center justify-center p-6">
			<Card.Root class="w-full max-w-xl">
				<Card.Header icon={FileTextIcon}>
					<div class="min-w-0">
						<Card.Title>{workspaceFileBasename(relativePath)}</Card.Title>
						<Card.Description>{workspaceReadOnlyMessage(selectedWorkspaceMetadata.readOnlyReason)}</Card.Description>
					</div>
				</Card.Header>
				<Card.Content>
					<div class="flex flex-col gap-2 text-sm text-muted-foreground">
						<p>{m.common_size()}: {bytes.format(selectedWorkspaceMetadata.size, { unitSeparator: ' ' })}</p>
						{#if selectedWorkspaceMetadata.mimeType}<p>
								{m.common_type()}: {selectedWorkspaceMetadata.mimeType}
							</p>{/if}
						{#if failedImagePreview === previewKey}<p role="status" class="text-destructive">
								{m.image_preview_unavailable()}
							</p>{/if}
						{#if selectedWorkspaceMetadata.readOnlyReason === 'binary'}<p>{m.image_preview_limits()}</p>{/if}
						{#if selectedWorkspaceMetadata.readOnlyReason === 'binary' || selectedWorkspaceMetadata.readOnlyReason === 'too_large'}
							<ArcaneButton
								action="base"
								customLabel={m.common_download()}
								onclick={() => downloadVolumeWorkspaceFile(relativePath)}
							/>
						{/if}
						{#if selectedWorkspaceEntry?.linkTarget}<p>
								{m.volumes_symlink_target_tooltip({ target: selectedWorkspaceEntry.linkTarget })}
							</p>{/if}
					</div>
				</Card.Content>
			</Card.Root>
		</div>
	{/if}
{/snippet}

{#snippet volumeWorkspaceTree()}
	<WorkspaceFileTreePanel
		title={m.volumes_workspace_files()}
		leadingRows={[]}
		entries={visibleWorkspaceFiles}
		loadedFolders={workspaceFolders.loaded}
		onOpenFolder={workspaceFolders.load}
		selectedFile={selectedWorkspaceFile}
		disabled={isLoading.save}
		uploadDescription={m.volumes_workspace_upload_description()}
		rootDestinationLabel={m.volumes_workspace_root_destination()}
		rootPathMessage={m.volumes_workspace_root_path()}
		deleteConfirmMessage={(name) => m.volumes_workspace_delete_confirm({ name })}
		lockedLabel={m.volumes_workspace_locked_file()}
		onSelect={openWorkspaceFile}
		onCreateFile={canUploadVolume ? createVolumeWorkspaceFile : undefined}
		onCreateFolder={canUploadVolume ? createVolumeWorkspaceFolder : undefined}
		onUpload={canUploadVolume ? uploadVolumeWorkspaceFiles : undefined}
		multipleUploads={true}
		allowUploadOverwrite={true}
		validateName={validateWorkspaceFileName}
		onRename={canUploadVolume && canDeleteVolume ? renameVolumeWorkspaceFile : undefined}
		onMove={canUploadVolume && canDeleteVolume ? moveVolumeWorkspaceFile : undefined}
		onDelete={canDeleteVolume ? deleteVolumeWorkspaceFile : undefined}
		onDownload={downloadVolumeWorkspaceFile}
		onRestore={canBackupVolume ? openWorkspaceRestoreDialog : undefined}
	/>
{/snippet}

{#snippet workspaceRestoreForm()}
	<div class="space-y-4 py-2">
		<Alert.Root size="sm">
			<InfoIcon class="size-4" />
			<Alert.Description>{m.volumes_backup_safety_info()}</Alert.Description>
		</Alert.Root>
		{#if workspaceRestorePath}
			<code class="block rounded-xl bg-muted/40 px-2 py-1 font-mono text-xs break-all">/{workspaceRestorePath}</code>
		{/if}
		{#if loadingWorkspaceBackups}
			<div class="flex items-center gap-2 text-sm text-muted-foreground">
				<Spinner class="size-4" />
				{m.common_loading()}
			</div>
		{:else if workspaceBackups.length === 0}
			<div class="text-sm text-muted-foreground">{m.volumes_workspace_no_backups()}</div>
		{:else}
			<div class="space-y-2">
				<Label for="workspace-restore-backup">{m.volumes_workspace_backup()}</Label>
				<Select.Root
					type="single"
					value={selectedWorkspaceBackupId}
					onValueChange={(value) => {
						selectedWorkspaceBackupId = value;
					}}
				>
					<Select.Trigger id="workspace-restore-backup" class="h-10 w-full overflow-hidden">
						<span class="min-w-0 flex-1 truncate">
							{workspaceBackups.find((backup) => backup.id === selectedWorkspaceBackupId)
								? formatWorkspaceBackupLabel(workspaceBackups.find((backup) => backup.id === selectedWorkspaceBackupId)!)
								: m.volumes_workspace_backup()}
						</span>
					</Select.Trigger>
					<Select.Content>
						{#each workspaceBackups as backup (backup.id)}
							<Select.Item value={backup.id}>{formatWorkspaceBackupLabel(backup)}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			{#if checkingWorkspaceBackup}
				<div class="flex items-center gap-2 text-xs text-muted-foreground">
					<Spinner class="size-3" />
					{m.common_loading()}
				</div>
			{:else if workspaceBackupHasPath === false}
				<div class="text-xs text-destructive">{m.volumes_workspace_backup_missing_file()}</div>
			{/if}
		{/if}
	</div>
{/snippet}

{#snippet volumeWorkspace(volume: Volume)}
	{#if !canReadVolume}
		<div class="flex min-h-96 items-center justify-center rounded-lg border text-sm text-muted-foreground">
			{m.common_access_denied()}
		</div>
	{:else if workspaceFolders.root?.isPending}
		<div
			class="flex min-h-96 flex-col items-center justify-center gap-4 rounded-lg border px-4 text-center text-muted-foreground"
		>
			<Spinner class="size-6" />
			<p class="max-w-lg text-sm">{m.workspace_read_waiting()}</p>
			<ArcaneButton action="cancel" customLabel={m.stop_waiting()} onclick={stopWorkspaceLoad} />
		</div>
	{:else if workspaceFolders.root?.error}
		<div class="flex min-h-96 flex-col items-center justify-center gap-4 rounded-lg border px-4 text-center text-sm">
			<p class="font-semibold">{m.workspace_unavailable()}</p>
			<p class="max-w-lg break-words text-destructive" role="status">
				{workspaceFolders.root.error instanceof Error ? workspaceFolders.root.error.message : m.common_failed()}
			</p>
			<p class="max-w-lg text-muted-foreground">{m.check_volume_attachment()}</p>
			<div class="flex flex-wrap justify-center gap-2">
				<ArcaneButton action="refresh" customLabel={m.common_retry()} onclick={() => workspaceFolders.root?.refetch()} />
				{#if volume.scope === 'global'}
					<ArcaneButton action="base" tone="outline" onclick={stopWorkspaceLoad}>
						{m.active_mount_information()}
					</ArcaneButton>
				{/if}
				<ArcaneButton action="base" tone="outline" href={resolve('/(app)/volumes')}>{m.resource_volumes_cap()}</ArcaneButton>
			</div>
		</div>
	{:else}
		<div class="space-y-3">
			{#if workspaceEnabled && workspaceFolders.root?.data}
				<p class="flex flex-wrap items-baseline gap-x-2 text-sm">
					<span class="font-medium">{m.backing_filesystem()}</span>
					<VolumeFilesystemUsage environmentId={currentEnvId} volumeName={volume.name} />
				</p>
			{/if}
			{#if workspaceFolders.truncated}
				<Alert.Root>
					<AlertIcon class="size-4" />
					<Alert.Description>{m.volumes_workspace_truncated()}</Alert.Description>
				</Alert.Root>
			{/if}
			<div class="flex h-screen-inset-15 min-h-128 flex-col">
				{#key `arcane.volume.workspace.split:${currentEnvId}:${volume.name}`}
					<ResizableSplit
						class="h-full min-h-0 flex-1"
						{...composeTreeSplitProps}
						bind:size={workspaceTreePaneWidth}
						ariaLabel={m.compose_editor_resize_files_panel()}
						persistKey={`arcane.volume.workspace.split:${currentEnvId}:${volume.name}`}
					>
						{#snippet first()}
							{@render volumeWorkspaceTree()}
						{/snippet}

						{#snippet second()}
							<EditorTabStrip
								tabs={workspaceTabs}
								activeKey={activeWorkspaceTab}
								onSelect={openWorkspaceFile}
								onClose={closeWorkspaceTab}
							>
								{#if !activeWorkspaceTab}
									<div class="flex h-full items-center justify-center px-4 text-sm text-muted-foreground">
										{m.volumes_workspace_select_file()}
									</div>
								{:else}
									{@const relativePath = activeWorkspaceTab.slice(5)}
									{@render volumeWorkspaceFileEditor(volume, relativePath)}
								{/if}
							</EditorTabStrip>
						{/snippet}
					</ResizableSplit>
				{/key}
			</div>
		</div>
	{/if}
{/snippet}

{#snippet volumeOverview(volume: Volume)}
	<DetailSection title={m.common_details_title({ resource: m.resource_volume_cap() })} class="border-t-0 pt-0">
		<KeyValueGrid>
			<KeyValueCard label={m.common_created()} valueFormat="text">{createdDate}</KeyValueCard>
			<KeyValueCard label={m.common_driver()}>{volume.driver}</KeyValueCard>
			<KeyValueCard label={m.docker_scope()}>{volume.scope}</KeyValueCard>
			<KeyValueCard label={m.common_mountpoint()}>{volume.mountpoint}</KeyValueCard>
			<KeyValueCard label={m.swarm_node()}
				>{environmentStore.available.find((agent) => agent.id === currentEnvId)?.name ?? currentEnvId}</KeyValueCard
			>
			{#if filesystemStorage.data && !filesystemStorage.isError}
				<KeyValueCard label={m.filesystem_disk_usage()}
					>{m.filesystem_usage_ratio({
						used: bytes.format(filesystemStorage.data.usedBytes, { unitSeparator: '' }) ?? '-',
						total: bytes.format(filesystemStorage.data.totalBytes, { unitSeparator: '' }) ?? '-'
					})}</KeyValueCard
				>
			{/if}
		</KeyValueGrid>
	</DetailSection>

	<DetailSection title={m.linked_resources()}
		><KeyValueGrid>
			<KeyValueCard label={m.containers()} valueFormat="custom"
				><button class="text-primary-text hover:underline" onclick={() => onTabChange('containers')}>{m.containers()}</button
				></KeyValueCard
			>
			<KeyValueCard label={m.services()} valueFormat="custom"
				><button class="text-primary-text hover:underline" onclick={() => onTabChange('services')}>{m.services()}</button
				></KeyValueCard
			>
			{#if ownerName}<KeyValueCard label={m.swarm_stack()} valueFormat="custom"
					>{#if ownerManager.data}<a
							class="text-primary-text hover:underline"
							href={resourceDetailHref(
								environmentHref(
									`${resolve('/(app)/swarm/stacks/[name]', { name: ownerName })}?cluster=${encodeURIComponent(ownerManager.data.clusterId)}`,
									ownerManager.data.id
								)
							)}>{ownerName}</a
						>{:else}<span>{ownerName}</span><span class="ml-2 text-xs text-muted-foreground"
							>{ownerManager.isPending ? m.common_loading() : m.common_unavailable()}</span
						>{/if}</KeyValueCard
				>{/if}
		</KeyValueGrid></DetailSection
	>

	{#if volume.options && Object.keys(volume.options).length > 0}
		<DetailSection title={m.common_driver_options()} icon={VolumesIcon}>
			<KeyValueGrid>
				{#each Object.entries(volume.options) as [key, value] (key)}
					<KeyValueCard label={key} valueTitle={m.common_click_to_select()}>{value}</KeyValueCard>
				{/each}
			</KeyValueGrid>
		</DetailSection>
	{/if}

	{#if volume.labels && Object.keys(volume.labels).length > 0}
		<DetailSection title={m.common_labels()} icon={TagIcon}>
			<KeyValueGrid>
				{#each Object.entries(volume.labels) as [key, value] (key)}
					<KeyValueCard label={key} valueTitle={m.common_click_to_select()}>{value}</KeyValueCard>
				{/each}
			</KeyValueGrid>
		</DetailSection>
	{/if}

	<VolumeAgentRecords volume={logicalVolume ?? volume} environmentId={currentEnvId} />
{/snippet}

{#if volume}
	<TabbedPageLayout backUrl="/volumes" backLabel={m.resource_volumes_cap()} {tabItems} {selectedTab} {onTabChange}>
		{#snippet headerInfo()}
			<div class="flex min-h-9 min-w-0 items-center gap-2">
				<VolumesIcon class="size-5 shrink-0 text-primary" />
				<h1 class="min-w-0 truncate font-semibold" title={volume.name}>{volume.name}</h1>
				<InUseStatus inUse={volume.inUse} />
			</div>
		{/snippet}

		{#snippet headerActions()}
			<ActionButtonGroup buttons={actions} />
		{/snippet}

		{#snippet tabContent(tab)}
			<div class="space-y-6">
				{#if data.logicalFailures.length > 0}
					<Alert.Root variant="warning-subtle" icon={AlertIcon}>
						<Alert.Description
							>{m.all_environments_unavailable({
								environments: data.logicalFailures
									.map(({ environment, message }) => `${environment.name} (${message})`)
									.join(', ')
							})}</Alert.Description
						>
					</Alert.Root>
				{/if}
				{#if data.logicalExcluded.length > 0}
					<Alert.Root variant="warning-subtle" icon={AlertIcon}>
						<Alert.Description>{m.volume_agent_records_excluded({ agents: data.logicalExcluded.join(', ') })}</Alert.Description>
					</Alert.Root>
				{/if}
				{#if tab === 'overview'}
					<Tabs.Content value="overview" layout="panel">
						<div class="space-y-6">{@render volumeOverview(volume)}</div>
					</Tabs.Content>
				{:else if tab === 'inspect'}
					<Tabs.Content value="inspect">
						<RawInspect data={volume} />
					</Tabs.Content>
				{:else if tab === 'containers' || tab === 'services'}
					<Tabs.Content value={tab} layout="panel"
						><ResourceConsumers
							kind={tab}
							sources={[
								{
									environmentId: currentEnvId,
									environmentName: environmentStore.available.find((agent) => agent.id === currentEnvId)?.name,
									volumeName: volume.name
								}
							]}
						/></Tabs.Content
					>
				{:else if tab === 'workspace'}
					{#if logicalVolume && logicalVolume.workspaceState !== 'active'}
						<Alert.Root variant="warning-subtle" icon={AlertIcon}>
							<Alert.Description>
								{logicalVolume.workspaceState === 'ambiguous'
									? m.multiple_active_volume_attachments()
									: m.no_active_volume_attachment()}
							</Alert.Description>
						</Alert.Root>
					{:else}
						{@render volumeWorkspace(volume)}
					{/if}
				{:else if tab === 'backups'}
					{#key `${currentEnvId}:${volume.name}`}
						<BackupList
							volumeName={volume.name}
							environmentId={currentEnvId}
							{hasWorkspaceChanges}
							onWorkspaceRestored={refreshRestoredVolumeWorkspace}
						/>
					{/key}
				{/if}
			</div>
		{/snippet}
	</TabbedPageLayout>
{:else}
	<div class="flex flex-col items-center justify-center px-4 py-16 text-center">
		<div class="mb-4 rounded-full bg-muted/30 p-4">
			<ContainersIcon class="size-10 text-muted-foreground opacity-70" />
		</div>
		<h2 class="mb-2 text-xl font-medium">{m.common_not_found_title({ resource: m.resource_volumes_cap() })}</h2>
		<p class="mb-6 text-muted-foreground">
			{m.common_not_found_description({ resource: m.resource_volumes_cap().toLowerCase() })}
		</p>

		<ArcaneButton
			action="cancel"
			customLabel={m.common_back_to({ resource: m.resource_volumes_cap() })}
			onclick={() => goto(resolve('/(app)/volumes'))}
		/>
	</div>
{/if}

<ResponsiveDialog
	open={!!volume && showWorkspaceRestore}
	onOpenChange={(open) => (showWorkspaceRestore = open)}
	title={m.volumes_workspace_restore()}
	description={m.volumes_workspace_backup_restore_desc()}
	contentClass="sm:max-w-130"
>
	{@render workspaceRestoreForm()}

	{#snippet footer()}
		<ArcaneButton action="cancel" onclick={() => (showWorkspaceRestore = false)} />
		<ArcaneButton
			action="confirm"
			customLabel={m.volumes_workspace_restore_file()}
			onclick={stageWorkspaceRestore}
			disabled={loadingWorkspaceBackups || checkingWorkspaceBackup || workspaceBackupHasPath !== true}
		/>
	{/snippet}
</ResponsiveDialog>
