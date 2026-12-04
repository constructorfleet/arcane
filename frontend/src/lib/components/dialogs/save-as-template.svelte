<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import IfPermitted from '#lib/components/if-permitted.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ResponsiveDialog } from '#lib/components/ui/responsive-dialog/index.js';
	import { CreateFileIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateService } from '#lib/services/template-service.js';
	import type { TemplateKind } from '#lib/types/template.js';
	import type { TemplateCreate } from '#lib/types/ui/template.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { templateKindLabel } from '#lib/utils/typed-template.js';

	let {
		sourceName,
		kind,
		disabled = false,
		size = 'default',
		getSource
	}: {
		sourceName: string;
		kind: TemplateKind;
		disabled?: boolean;
		size?: 'icon' | 'default';
		getSource: () =>
			| Omit<TemplateCreate, 'name' | 'description' | 'kind'>
			| Promise<Omit<TemplateCreate, 'name' | 'description' | 'kind'>>;
	} = $props();

	const queryClient = useQueryClient();
	let open = $state(false);
	let name = $state('');
	let description = $state('');
	let saving = $state(false);
	let error = $state('');

	function openDialog() {
		name = sourceName;
		description = '';
		error = '';
		open = true;
	}

	async function saveTemplate(event: SubmitEvent) {
		event.preventDefault();
		const submittedName = name.trim();
		if (!submittedName || saving) return;
		error = '';
		saving = true;
		try {
			await templateService.createTemplate({
				...(await getSource()),
				name: submittedName,
				description: description.trim(),
				kind
			});
			open = false;
			toast.success(m.common_create_success({ resource: submittedName }));
			void queryClient.invalidateQueries({ queryKey: queryKeys.templates.all });
		} catch (failure) {
			error = extractApiErrorMessage(failure);
		} finally {
			saving = false;
		}
	}
</script>

<IfPermitted perm="templates:create">
	<ArcaneButton
		action="base"
		tone="outline"
		{size}
		icon={size === 'icon' ? CreateFileIcon : null}
		customLabel={m.templates_save_as_template()}
		title={m.templates_save_as_template()}
		{disabled}
		onclick={openDialog}
	/>
</IfPermitted>

<ResponsiveDialog
	bind:open
	dismissible={!saving}
	title={m.templates_save_as_template()}
	description={m.templates_saved_copy_hint()}
>
	<form class="space-y-3" onsubmit={saveTemplate}>
		<p class="text-sm text-muted-foreground">{m.templates_type()} · {templateKindLabel(kind)}</p>
		<label class="block space-y-1 text-sm">
			<span>{m.common_name()}</span>
			<Input bind:value={name} required disabled={saving} />
		</label>
		<label class="block space-y-1 text-sm">
			<span>{m.common_description()}</span>
			<Input bind:value={description} disabled={saving} />
		</label>
		{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
		<div class="flex justify-end gap-2">
			<ArcaneButton action="cancel" disabled={saving} onclick={() => (open = false)} />
			<ArcaneButton action="save" type="submit" loading={saving} disabled={!name.trim()} />
		</div>
	</form>
</ResponsiveDialog>
