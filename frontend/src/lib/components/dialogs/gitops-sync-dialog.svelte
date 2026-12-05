<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import GitopsDialogFooter from '#lib/components/dialogs/gitops-dialog-footer.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ResponsiveDialog } from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { settingsService } from '#lib/services/settings-service.js';
	import type { GitOpsSync, GitOpsSyncMode } from '#lib/types/gitops.js';
	import type { GitOpsSyncCreate, GitOpsSyncUpdate } from '#lib/types/ui/gitops.js';

	import GitOpsSyncForm from './gitops-sync-form.svelte';

	type GitOpsSyncDialogProps = {
		open: boolean;
		syncToEdit: GitOpsSync | null;
		intent: 'backup' | 'schedule';
		environmentId: string;
		targetType?: string;
		projectId?: string;
		onSubmit: (detail: { sync: GitOpsSyncCreate | GitOpsSyncUpdate; isEditMode: boolean }) => void;
		isLoading: boolean;
	};

	let {
		open = $bindable(false),
		syncToEdit,
		intent,
		environmentId = $bindable(),
		targetType,
		projectId,
		onSubmit,
		isLoading
	}: GitOpsSyncDialogProps = $props();

	const isEditMode = $derived(!!syncToEdit);
	let selectedMode = $state<GitOpsSyncMode>(untrack(() => syncToEdit?.mode ?? 'backup'));

	const settingsQuery = createQuery(() => {
		const requestEnvironmentId = environmentId;
		return {
			queryKey: queryKeys.settings.byEnvironment(requestEnvironmentId),
			queryFn: () => settingsService.getSettingsForEnvironmentMerged(requestEnvironmentId),
			enabled: open
		};
	});
</script>

<ResponsiveDialog
	bind:open
	title={isEditMode
		? m.system_backups_configure()
		: intent === 'schedule'
			? m.system_backups_add_schedule()
			: m.backup_create_now()}
	description={m.git_backups_description()}
	contentClass="sm:max-w-3xl"
>
	{#if settingsQuery.data}
		{#key environmentId}
			<GitOpsSyncForm
				{open}
				{syncToEdit}
				{intent}
				bind:environmentId
				bind:mode={selectedMode}
				{targetType}
				{projectId}
				settings={settingsQuery.data.values}
				{onSubmit}
			/>
		{/key}
	{:else}
		<div class="flex items-center justify-center py-8">
			<Spinner class="size-6" />
		</div>
	{/if}

	{#snippet footer()}
		<GitopsDialogFooter cancelLabel={m.common_cancel()} {isLoading} onCancel={() => (open = false)}>
			{#snippet primary()}
				<Button type="submit" form="sync-form" class="flex-1" disabled={isLoading}>
					{#if isLoading}
						<Spinner class="mr-2 size-4" />
					{/if}
					{isEditMode || intent === 'schedule' ? m.common_save() : m.backup_create_now()}
				</Button>
			{/snippet}
		</GitopsDialogFooter>
	{/snippet}
</ResponsiveDialog>
