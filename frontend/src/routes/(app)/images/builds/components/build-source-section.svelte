<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import BrowseWorkspace from '#lib/components/workspace-editor/browse-workspace.svelte';
	import { FolderOpenIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { workspaceFileParentPath } from '#lib/utils/workspace-files.js';

	import type { BuildWorkspaceDraft } from '../build-workspace-draft.svelte';
	import BuildRemoteContext from './build-remote-context.svelte';

	let {
		workspace,
		contextDir,
		buildsRoot,
		loading,
		contextMode = $bindable(),
		remoteContext = $bindable(),
		onEditFiles
	}: {
		workspace: BuildWorkspaceDraft;
		contextDir: string;
		buildsRoot: string;
		loading: boolean;
		contextMode: 'workspace' | 'remote';
		remoteContext: string;
		onEditFiles: () => void;
	} = $props();

	let choosingFolder = $state(false);
	let folder = $state('');
	const foldersByParent = $derived(
		Map.groupBy(
			workspace.entries
				.filter((entry) => entry.isDirectory && !entry.isSymlink)
				.map((entry) => ({
					name: entry.name,
					path: entry.relativePath,
					relativePath: entry.relativePath,
					isDirectory: true,
					size: entry.size,
					modTime: entry.modTime ?? '',
					isSymlink: false,
					editable: false
				})),
			(entry) => workspaceFileParentPath(entry.relativePath)
		)
	);

	function openFolder(path: string) {
		folder = path.replace(/^\//, '');
	}

	const modeOptions = $derived([
		{ value: 'workspace', label: m.workspace_folder() },
		{ value: 'remote', label: m.git_repository() }
	]);
</script>

<section class="space-y-3">
	<h2 class="text-sm font-semibold">{m.source()}</h2>
	<Tabs.Root value={contextMode} onValueChange={(value) => (contextMode = value === 'remote' ? 'remote' : 'workspace')}>
		<Tabs.List class="min-h-8 w-full sm:w-fit" aria-label={m.build_context()}>
			{#each modeOptions as option (option.value)}
				<Tabs.Trigger value={option.value} size="sm" class="h-7 flex-1 sm:flex-none">{option.label}</Tabs.Trigger>
			{/each}
		</Tabs.List>
	</Tabs.Root>

	{#if contextMode === 'remote'}
		<BuildRemoteContext bind:value={remoteContext} />
	{:else}
		<div class="space-y-2">
			<Label for="build-context-dir">{m.build_context()}</Label>
			<div class="flex items-center gap-2">
				<Input id="build-context-dir" value={contextDir} readonly mono size="sm" class="min-w-0 flex-1" />
				<ArcaneButton
					action="base"
					tone="outline"
					icon={FolderOpenIcon}
					customLabel={m.choose_folder()}
					disabled={loading}
					onclick={() => {
						folder = workspace.contextPath;
						choosingFolder = true;
					}}
				/>
			</div>
			{#if choosingFolder}
				{#key folder}
					<BrowseWorkspace
						title={m.choose_folder()}
						{folder}
						rootLabel={buildsRoot}
						files={foldersByParent.get(folder) ?? []}
						onNavigate={openFolder}
						loadFolder={async (path) => foldersByParent.get(path) ?? []}
					/>
				{/key}
				<div class="flex flex-wrap gap-2">
					<ArcaneButton action="cancel" onclick={() => (choosingFolder = false)} />
					<ArcaneButton
						action="confirm"
						customLabel={m.use_as_build_context()}
						onclick={() => {
							workspace.contextPath = folder;
							choosingFolder = false;
						}}
					/>
				</div>
			{/if}
			<button
				type="button"
				class="text-xs text-muted-foreground underline-offset-2 transition-colors hover:text-foreground hover:underline"
				onclick={onEditFiles}
			>
				{m.build_edit_files_hint()}
			</button>
		</div>
	{/if}
</section>
