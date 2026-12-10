<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Snippet } from 'svelte';

	import CodePanel from '#lib/components/code-panel.svelte';
	import ComposeSourceHeader from '#lib/components/compose-source-header.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import ResourceHeaderIdentity from '#lib/components/resource-detail/resource-header-identity.svelte';
	import TemplateWorkspaceFiles from '#lib/components/workspace-editor/template-workspace-files.svelte';
	import { TemplateIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { TemplateBundle, TemplateKind } from '#lib/types/template.js';
	import type { FormInputs } from '#lib/types/ui/form.js';
	import { preventDefault } from '#lib/utils/settings.svelte.js';
	import { decodeTemplateWorkspace } from '#lib/utils/typed-template.js';
	import { detectWorkspaceFileLanguage, isSopsWorkspaceFile } from '#lib/utils/workspace-files.js';

	import EditableName from '../../components/editable-name.svelte';

	interface ValidationState {
		composeHasErrors: boolean;
		envHasErrors: boolean;
		composeValidationReady: boolean;
		envValidationReady: boolean;
	}

	type NamedTemplateValues = {
		name: string;
		description: string;
		composeContent: string;
		envContent: string;
	};

	let {
		inputs = $bindable(),
		validation = $bindable(),
		originalName = '',
		originalCompose,
		originalEnv,
		fileIdPrefix,
		globalVariableMap,
		saving = false,
		lockNameAndDescription = false,
		onSubmit,
		toolbarActions,
		kind,
		backHref = resolve('/(app)/projects/templates'),
		status = m.common_unsaved_changes(),
		bundle,
		overrideContent = $bindable(''),
		fileContents = $bindable({})
	}: {
		inputs: FormInputs<NamedTemplateValues>;
		validation: ValidationState;
		originalName?: string;
		originalCompose?: string;
		originalEnv?: string;
		fileIdPrefix: string;
		globalVariableMap: Record<string, string>;
		saving?: boolean;
		lockNameAndDescription?: boolean;
		onSubmit: () => void;
		toolbarActions: Snippet;
		kind: TemplateKind;
		backHref?: string;
		status?: string;
		bundle?: TemplateBundle;
		overrideContent?: string;
		fileContents?: Record<string, string>;
	} = $props();

	const workspace = $derived(decodeTemplateWorkspace(bundle));
	let nameInputRef = $state<HTMLInputElement | null>(null);
	const enableDiff = $derived(originalCompose !== undefined);
	const lockedMessage = $derived(lockNameAndDescription ? m.templates_name_description_locked() : undefined);
</script>

<div class="flex h-full min-h-0 flex-col">
	<ComposeSourceHeader {backHref} {status}>
		{#snippet identity()}
			<ResourceHeaderIdentity icon={TemplateIcon}>
				<EditableName
					bind:value={inputs.name.value}
					bind:ref={nameInputRef}
					variant="inline"
					error={inputs.name.error ?? undefined}
					originalValue={originalName}
					placeholder={m.templates_template_name_placeholder()}
					canEdit={!saving && !lockNameAndDescription}
					disabledMessage={lockedMessage}
				/>
			</ResourceHeaderIdentity>
		{/snippet}
		{#snippet actions()}{@render toolbarActions()}{/snippet}
	</ComposeSourceHeader>
	<div class="flex min-h-0 flex-1 overflow-hidden">
		<div class="mx-auto flex h-full w-full max-w-full min-w-0 flex-col px-2 pb-6 sm:px-6 sm:pb-6">
			<form class="flex min-h-0 flex-1 flex-col gap-4" onsubmit={preventDefault(onSubmit)}>
				<div class="flex-shrink-0 px-1 pt-1">
					<div class="max-w-2xl">
						<FormInput
							input={inputs.description}
							label={m.common_description()}
							placeholder={m.templates_template_description_placeholder()}
							description={lockedMessage}
							disabled={saving || lockNameAndDescription}
						/>
					</div>
				</div>

				<TemplateWorkspaceFiles {bundle} entries={workspace.initialFiles}>
					{#snippet compose()}
						<CodePanel
							title={bundle?.composePath ?? 'compose.yaml'}
							variant="plain"
							language="yaml"
							validationMode="compose"
							bind:value={inputs.composeContent.value}
							error={inputs.composeContent.error ?? undefined}
							readOnly={saving}
							bind:hasErrors={validation.composeHasErrors}
							bind:validationReady={validation.composeValidationReady}
							fileId="{fileIdPrefix}:compose"
							originalValue={originalCompose}
							{enableDiff}
							editorContext={{
								composeTarget: kind === 'compose' ? undefined : 'stack',
								envContent: inputs.envContent.value,
								composeContents: [inputs.composeContent.value],
								globalVariables: globalVariableMap
							}}
						/>
					{/snippet}

					{#snippet env()}
						<CodePanel
							title=".env"
							variant="plain"
							language="env"
							bind:value={inputs.envContent.value}
							error={inputs.envContent.error ?? undefined}
							readOnly={saving}
							bind:hasErrors={validation.envHasErrors}
							bind:validationReady={validation.envValidationReady}
							fileId="{fileIdPrefix}:env"
							originalValue={originalEnv}
							{enableDiff}
							editorContext={{
								envContent: inputs.envContent.value,
								composeContents: [inputs.composeContent.value],
								globalVariables: globalVariableMap
							}}
						/>
					{/snippet}
					{#snippet override()}
						<CodePanel
							title="compose.override.yaml"
							variant="plain"
							language="yaml"
							validationMode="compose"
							bind:value={overrideContent}
							readOnly={saving}
							fileId="{fileIdPrefix}:override"
							editorContext={{
								composeTarget: kind === 'compose' ? undefined : 'stack',
								envContent: inputs.envContent.value,
								composeContents: [inputs.composeContent.value, overrideContent],
								globalVariables: globalVariableMap
							}}
						/>
					{/snippet}
					{#snippet file(filename)}
						{@const value = fileContents[filename] ?? ''}
						{#if workspace.initialBinaryFiles[filename]}
							<p class="p-4">{m.workspace_binary_readonly()}</p>
						{:else if filename.startsWith('secrets/') || isSopsWorkspaceFile(value)}
							<p class="p-4">{m.storage_read_only()}</p>
						{:else}
							<CodePanel
								title={filename}
								variant="plain"
								language={detectWorkspaceFileLanguage(filename, value)}
								validationMode="none"
								bind:value={fileContents[filename]}
								readOnly={saving}
								fileId="{fileIdPrefix}:{filename}"
							/>
						{/if}
					{/snippet}
				</TemplateWorkspaceFiles>
			</form>
		</div>
	</div>
</div>
