<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import type { ActionButton } from '#lib/components/action-button-group/types.js';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import SourceDocument from '#lib/components/resource-detail/source-document.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import TemplateWorkspaceFiles from '#lib/components/workspace-editor/template-workspace-files.svelte';
	import { ExternalLinkIcon, TemplateIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateService } from '#lib/services/template-service.js';
	import { showErrorToast } from '#lib/utils/api.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { previousResourcePath, resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import {
		decodeTemplateWorkspace,
		templateAuthoringHref,
		templateCreatePermission,
		templateKindLabel
	} from '#lib/utils/typed-template.js';
	import { detectWorkspaceFileLanguage, isSopsWorkspaceFile } from '#lib/utils/workspace-files.js';

	let { data } = $props();
	const queryClient = useQueryClient();
	const template = $derived(data.templateData.template);
	const bundle = $derived(template.bundle);
	const workspace = $derived(decodeTemplateWorkspace(bundle));
	const backUrl = $derived(
		previousResourcePath(page.url.href, resolve(`/(app)/projects/templates?tab=${template.kind ?? 'compose'}`))
	);
	const status = $state({ isDeleting: false, isDownloading: false });

	const localVersionOfRemote = $derived.by(() => {
		if (!template.isRemote || !template.metadata?.remoteUrl) return null;
		return data.allTemplates.find((t) => !t.isRemote && t.metadata?.remoteUrl === template.metadata?.remoteUrl);
	});

	const canDownload = $derived(template.isRemote && !localVersionOfRemote && hasShownPermission('templates:create'));

	async function handleDownload() {
		if (status.isDownloading || !canDownload) return;
		status.isDownloading = true;
		try {
			const operationResult = await tryCatch(
				(async () => {
					const downloadedTemplate = await templateService.download(template.id);
					toast.success(m.templates_downloaded_success({ name: template.name }));
					if (downloadedTemplate?.id) {
						await goto(resolve('/(app)/projects/templates/[id]', { id: downloadedTemplate.id }), { replace: true });
					} else {
						await Promise.all([
							queryClient.invalidateQueries({
								queryKey: queryKeys.templates.content(template.id)
							}),
							queryClient.invalidateQueries({
								queryKey: queryKeys.templates.all
							})
						]);
						await refreshAll();
					}
				})()
			);
			if (operationResult.error !== null) {
				const error = operationResult.error;

				console.error('Error downloading template:', error);
				showErrorToast(m.templates_download_failed(), error);
			}
		} finally {
			status.isDownloading = false;
		}
	}

	async function handleDelete() {
		if (status.isDeleting) return;
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.resource_template() }),
			message: m.common_delete_confirm({
				resource: `${m.resource_template()} "${template.name}"`
			}),
			confirm: {
				label: m.templates_delete_template(),
				destructive: true,
				action: async () => {
					status.isDeleting = true;
					const operationResult = await tryCatch(
						(async () => {
							await templateService.deleteTemplate(template.id);
							toast.success(
								m.common_delete_success({
									resource: `${m.resource_template()} "${template.name}"`
								})
							);
							await goto(backUrl);
						})()
					);
					if (operationResult.error !== null) {
						const error = operationResult.error;

						console.error('Error deleting template:', error);
						showErrorToast(m.common_delete_failed({ resource: `${m.resource_template()} "${template.name}"` }), error);
						status.isDeleting = false;
					}
				}
			}
		});
	}

	const actions = $derived.by(() => {
		const buttons: ActionButton[] = [];
		if (!template.isRemote && hasShownPermission('templates:update')) {
			buttons.push({
				id: 'edit',
				action: 'edit',
				placement: 'secondary',
				label: m.common_edit(),
				onclick: () => goto(resourceDetailHref(resolve('/(app)/projects/templates/[id]/edit', { id: template.id })))
			});
		}
		if (hasShownPermission(templateCreatePermission(template.kind))) {
			buttons.push({
				id: 'deploy',
				action: 'deploy',
				placement: 'primary',
				label: m.deploy_from_template(),
				onclick: () => goto(resourceDetailHref(templateAuthoringHref(template)))
			});
		}
		if (canDownload) {
			buttons.push({
				id: 'download',
				action: 'base',
				label: m.templates_download(),
				loading: status.isDownloading,
				disabled: status.isDownloading,
				onclick: handleDownload
			});
		} else if (localVersionOfRemote) {
			buttons.push({
				id: 'view-local',
				action: 'base',
				label: m.templates_view_local_version(),
				onclick: () => goto(resolve('/(app)/projects/templates/[id]', { id: localVersionOfRemote.id }))
			});
		}
		if (!template.isRemote && hasShownPermission('templates:delete')) {
			buttons.push({
				id: 'delete',
				action: 'remove',
				placement: 'menu',
				destructive: true,
				label: m.templates_delete_template(),
				disabled: status.isDeleting,
				onclick: handleDelete
			});
		}
		return buttons;
	});

	const documentationHost = $derived.by(() => {
		const url = template.metadata?.documentationUrl;
		if (!url) return null;
		try {
			return new URL(url).hostname;
		} catch {
			return url;
		}
	});

	const metaItems = $derived(
		[
			{ label: m.common_version(), value: template.metadata?.version ?? '' },
			{ label: m.common_author(), value: template.metadata?.author ?? '' },
			{
				label: m.common_updated(),
				value: template.metadata?.updatedAt ? formatDateTimeShort(template.metadata.updatedAt) : ''
			}
		].filter((item) => item.value !== '')
	);
</script>

<ResourceDetailLayout icon={TemplateIcon} {backUrl} title={template.name} subtitle={templateKindLabel(template.kind)} {actions}>
	<section aria-label={m.common_overview()} class="rounded-lg border border-border p-4 sm:p-6">
		<KeyValueGrid>
			<KeyValueCard label={m.common_description()}>{template.description || m.common_na()}</KeyValueCard>
			<KeyValueCard label={m.source()}>{template.isRemote ? m.templates_remote() : m.local()}</KeyValueCard>
			{#if template.registry?.name}<KeyValueCard label={m.common_registry()}>{template.registry.name}</KeyValueCard>{/if}
			{#each metaItems as item (item.label)}<KeyValueCard label={item.label}>{item.value}</KeyValueCard>{/each}
			{#if template.metadata?.documentationUrl}
				<KeyValueCard label={m.common_documentation()} valueFormat="custom">
					<a
						href={template.metadata.documentationUrl}
						target="_blank"
						rel="external noopener noreferrer"
						class="inline-flex items-center gap-1 break-all text-primary-text hover:underline"
					>
						{documentationHost}<ExternalLinkIcon class="size-3.5 shrink-0" />
					</a>
				</KeyValueCard>
			{/if}
			{#if template.metadata?.tags?.length}
				<KeyValueCard label={m.common_tags()} valueFormat="custom">
					<div class="flex flex-wrap gap-1.5">
						{#each template.metadata.tags as tag, index (`${index}:${tag}`)}<Badge variant="outline">{tag}</Badge>{/each}
					</div>
				</KeyValueCard>
			{/if}
		</KeyValueGrid>
	</section>
	<TemplateWorkspaceFiles {bundle} entries={workspace.initialFiles}>
		{#snippet compose()}
			<SourceDocument title={bundle?.composePath ?? 'compose.yaml'} value={data.templateData.content} language="yaml" />
		{/snippet}
		{#snippet env()}
			<SourceDocument title=".env" value={data.templateData.envContent ?? ''} language="env" />
		{/snippet}
		{#snippet override()}
			<SourceDocument title="compose.override.yaml" value={bundle?.overrideContent ?? ''} language="yaml" />
		{/snippet}
		{#snippet file(filename)}
			{@const value = workspace.initialContents[filename] ?? ''}
			{#if workspace.initialBinaryFiles[filename]}
				<p class="p-4">{m.workspace_binary_readonly()}</p>
			{:else if filename.startsWith('secrets/') || isSopsWorkspaceFile(value)}
				<p class="p-4">{m.storage_read_only()}</p>
			{:else}
				<SourceDocument title={filename} {value} language={detectWorkspaceFileLanguage(filename, value)} />
			{/if}
		{/snippet}
	</TemplateWorkspaceFiles>
</ResourceDetailLayout>
