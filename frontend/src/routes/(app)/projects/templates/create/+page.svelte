<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { templateService } from '#lib/services/template-service.js';
	import type { TemplateKind } from '#lib/types/template.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { createForm } from '#lib/utils/settings.svelte.js';
	import {
		createNamedTemplateSchema,
		getTemplateEditorValidationState,
		hasTemplateEditorErrors,
		validateTemplateEditorForm
	} from '#lib/utils/template-editor.js';
	import { globalVariablesToMap } from '#lib/utils/template-load.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { reusableComposeSource, templateKindLabel } from '#lib/utils/typed-template.js';

	import TemplateEditorWorkspace from '../components/template-editor-workspace.svelte';

	let { data } = $props();

	let saving = $state(false);
	let kind = $state<TemplateKind>(untrack(() => data.kind));
	let validation = $state({
		composeHasErrors: false,
		envHasErrors: false,
		composeValidationReady: false,
		envValidationReady: false
	});

	const globalVariableMap = $derived(globalVariablesToMap(data.globalVariables));

	const formSchema = createNamedTemplateSchema();

	const initialValues = {
		name: '',
		description: '',
		composeContent: '',
		envContent: ''
	};

	const form = createForm<typeof formSchema>(formSchema, initialValues, { preserveWhitespace: ['composeContent', 'envContent'] });
	let inputs = $derived(form.inputs);

	const hasEditorErrors = $derived(
		hasTemplateEditorErrors(
			getTemplateEditorValidationState(
				validation.composeValidationReady,
				validation.envValidationReady,
				validation.composeHasErrors,
				validation.envHasErrors
			)
		)
	);
	const canCreate = $derived(!!inputs.name.value && !!inputs.composeContent.value && !hasEditorErrors && !saving);

	async function handleCreate() {
		const validated = validateTemplateEditorForm(
			getTemplateEditorValidationState(
				validation.composeValidationReady,
				validation.envValidationReady,
				validation.composeHasErrors,
				validation.envHasErrors
			),
			form.validate
		);
		if (!validated) return;

		saving = true;
		await handleApiResultWithCallbacks({
			result: await tryCatch(
				Promise.resolve().then(() =>
					templateService.createTemplate({
						name: validated.name,
						description: validated.description,
						content: reusableComposeSource(validated.composeContent),
						kind,
						envContent: validated.envContent
					})
				)
			),
			message: m.templates_create_template_failed(),
			setLoadingState: (value) => (saving = value),
			onSuccess: async (created) => {
				toast.success(m.templates_create_template_success({ name: validated.name }));
				await goto(resolve('/(app)/projects/templates/[id]', { id: created.id }));
			}
		});
	}
</script>

<TemplateEditorWorkspace
	{kind}
	bind:inputs
	bind:validation
	fileIdPrefix="templates:create"
	{globalVariableMap}
	{saving}
	onSubmit={handleCreate}
>
	{#snippet toolbarActions()}
		<label class="flex items-center gap-2 text-sm">
			<span>{m.templates_type()}</span>
			<select class="rounded-lg border border-input bg-background px-3 py-2" bind:value={kind} disabled={saving}>
				{#each ['compose', 'stack'] as option (option)}
					<option value={option}>{templateKindLabel(option as TemplateKind)}</option>
				{/each}
			</select>
		</label>
		<ArcaneButton action="cancel" onclick={() => goto(resolve('/(app)/projects/templates'))} disabled={saving} />
		<ArcaneButton
			action="create"
			customLabel={m.templates_create_template()}
			onclick={handleCreate}
			disabled={!canCreate}
			loading={saving}
			loadingLabel={m.common_action_creating()}
		/>
	{/snippet}
</TemplateEditorWorkspace>
