<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import RowListEditor from '#lib/components/form/row-list-editor.svelte';
	import type { EnvironmentSettingsContent } from '#lib/components/settings/environment/tab-props.js';
	import SettingsRow from '#lib/components/settings/settings-row.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectDirectoriesQuery } from '#lib/query/projects.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	let { formInputs, mixed, lock, environmentId }: EnvironmentSettingsContent = $props();
	const directoriesQuery = createQuery(() => ({
		...projectDirectoriesQuery(environmentId ?? '', 'settings'),
		enabled: !!environmentId,
		staleTime: 0
	}));
	const missingPaths = $derived(
		new Set((directoriesQuery.data ?? []).filter((status) => !status.exists).map((status) => status.path))
	);
</script>

<SettingsRow
	label={m.additional_project_directories()}
	description={m.additional_project_directories_description()}
	error={formInputs.projectsDirectories.error}
	lock={lock('projectsDirectories')}
	mixed={mixed('projectsDirectories')}
>
	{#snippet children()}
		<fieldset disabled={!!lock('projectsDirectories')} class="contents">
			<RowListEditor
				bind:rows={formInputs.projectsDirectories.value}
				createRow={() => ({ path: '', enabled: true })}
				addLabel={m.add_directory()}
				removeLabel={m.common_remove()}
			>
				{#snippet children(row)}
					<div class="min-w-0 flex-1">
						<Input
							type="text"
							bind:value={row.path}
							aria-label={m.general_projects_directory_label()}
							aria-invalid={!!formInputs.projectsDirectories.error}
							placeholder={mixed('projectsDirectories') ? m.mixed() : undefined}
							mono
						/>
						{#if missingPaths.has(row.path.trim())}
							<p class="mt-1.5 text-xs text-warning">{m.directory_not_found_in_container()}</p>
						{/if}
					</div>
					<Switch bind:checked={row.enabled} aria-label={m.common_enabled()} />
				{/snippet}
			</RowListEditor>
		</fieldset>
		{#if directoriesQuery.error}
			<p class="mt-1.5 text-xs text-warning">
				{m.compose_optional_resource_load_failed({
					resource: m.additional_project_directories(),
					message: extractApiErrorMessage(directoriesQuery.error)
				})}
			</p>
		{/if}
	{/snippet}
</SettingsRow>
