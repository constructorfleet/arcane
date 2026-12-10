<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateService } from '#lib/services/template-service.js';
	import { changedFields } from '#lib/utils/payload.js';
	import { previousResourcePath } from '#lib/utils/resource-navigation.js';
	import { createForm } from '#lib/utils/settings.svelte.js';
	import { createNamedTemplateSchema, getTemplateEditorSaveState, runTemplateEditorSave } from '#lib/utils/template-editor.js';
	import { globalVariablesToMap } from '#lib/utils/template-load.js';
	import { decodeTemplateWorkspace, encodeTemplateFile } from '#lib/utils/typed-template.js';

	import TemplateEditorWorkspace from '../../components/template-editor-workspace.svelte';

	let { data } = $props();
	const queryClient = useQueryClient();
	const template = $derived(data.templateData.template);
	const originalBundle = $derived(template.bundle);
	const originalFiles = $derived(decodeTemplateWorkspace(originalBundle).initialContents);
	const backHref = $derived(previousResourcePath(page.url.href, resolve('/(app)/projects/templates/[id]', { id: template.id })));
	const globalVariableMap = $derived(globalVariablesToMap(data.globalVariables));
	const formSchema = createNamedTemplateSchema();
	const original = $derived({
		name: template.name,
		description: template.description ?? '',
		composeContent: data.templateData.content,
		envContent: data.templateData.envContent ?? ''
	});
	const form = createForm<typeof formSchema>(
		formSchema,
		untrack(() => original),
		{
			preserveWhitespace: ['composeContent', 'envContent']
		}
	);

	let validation = $state({
		composeHasErrors: false,
		envHasErrors: false,
		composeValidationReady: false,
		envValidationReady: false
	});
	let saving = $state(false);
	let overrideContent = $state(untrack(() => originalBundle?.overrideContent ?? ''));
	let fileContents = $state(untrack(() => ({ ...originalFiles })));
	const bundle = $derived.by(() => {
		if (!originalBundle) return undefined;
		const files = originalBundle.files?.map((file) => {
			const value = fileContents[file.relativePath];
			return value === undefined || value === originalFiles[file.relativePath]
				? file
				: { ...file, content: encodeTemplateFile(new TextEncoder().encode(value)) };
		});
		return {
			...originalBundle,
			...(overrideContent !== (originalBundle.overrideContent ?? '') ? { overrideContent } : {}),
			...(files ? { files } : {})
		};
	});
	const hasChanges = $derived(
		form.inputs.name.value !== original.name ||
			form.inputs.description.value !== original.description ||
			form.inputs.composeContent.value !== original.composeContent ||
			form.inputs.envContent.value !== original.envContent ||
			JSON.stringify(bundle) !== JSON.stringify(originalBundle)
	);
	const saveState = $derived(getTemplateEditorSaveState(validation, hasChanges));

	async function save() {
		await runTemplateEditorSave({
			validationState: saveState.validationState,
			validate: form.validate,
			save: ({ name, description, composeContent, envContent }) =>
				templateService.updateTemplate(
					template.id,
					changedFields(
						{
							name: original.name,
							description: original.description,
							content: original.composeContent,
							envContent: original.envContent,
							bundle: originalBundle
						},
						{ name, description, content: composeContent, envContent, bundle }
					)
				),
			failureMessage: m.templates_save_template_failed(),
			setLoading: (value) => (saving = value),
			onSuccess: async (validated) => {
				await Promise.all([
					queryClient.invalidateQueries({ queryKey: queryKeys.templates.all }),
					queryClient.invalidateQueries({ queryKey: queryKeys.templates.content(template.id) })
				]);
				toast.success(m.templates_save_template_success({ name: validated.name }));
				await goto(backHref, { refreshAll: true });
			}
		});
	}
</script>

<TemplateEditorWorkspace
	kind={template.kind ?? 'compose'}
	bind:inputs={form.inputs}
	bind:validation
	originalName={original.name}
	originalCompose={original.composeContent}
	originalEnv={original.envContent}
	fileIdPrefix="templates:custom:{template.id}"
	{globalVariableMap}
	{saving}
	{backHref}
	status={hasChanges ? m.common_unsaved_changes() : m.swarm_stack_source_unchanged()}
	bundle={originalBundle}
	bind:overrideContent
	bind:fileContents
	lockNameAndDescription={data.templateData.isFolderTemplate}
	onSubmit={save}
>
	{#snippet toolbarActions()}
		<ArcaneButton action="cancel" customLabel={m.common_cancel()} onclick={() => goto(backHref)} disabled={saving} />
		<ArcaneButton
			action="save"
			disabled={!saveState.canSave || saving}
			loading={saving}
			loadingLabel={m.common_saving()}
			onclick={save}
		/>
	{/snippet}
</TemplateEditorWorkspace>
