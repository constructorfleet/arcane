<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { Project, ProjectIncludeFile } from '#lib/types/project.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';

	let {
		project,
		environmentId,
		includeFile = null,
		rootFilename = 'compose.yml'
	}: {
		project: Project;
		environmentId: string;
		includeFile?: ProjectIncludeFile | null;
		rootFilename?: string;
	} = $props();

	const fileTitle = $derived(includeFile?.relativePath ?? rootFilename);
	const source = $derived(includeFile ? (includeFile.content ?? '') : (project.composeContent ?? ''));
	const projectHref = $derived(
		resolve(`/(app)/projects/[projectId]?tab=compose&env=${encodeURIComponent(environmentId)}`, { projectId: project.id })
	);
</script>

<div class="flex flex-col gap-3">
	<div class="flex justify-end">
		<ArcaneButton
			action="base"
			customLabel={m.container_compose_view_project()}
			onclick={() => goto(resourceDetailHref(projectHref))}
		/>
	</div>
	<CodePanel title={fileTitle} value={source} language="yaml" validationMode="compose" autoHeight readOnly />
</div>
