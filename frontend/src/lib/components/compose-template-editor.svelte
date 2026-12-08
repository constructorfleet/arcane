<script lang="ts">
	import CodePanel from '#lib/components/code-panel.svelte';
	import TemplateWorkspaceFiles from '#lib/components/workspace-editor/template-workspace-files.svelte';

	interface ValidationState {
		composeHasErrors: boolean;
		envHasErrors: boolean;
		composeValidationReady: boolean;
		envValidationReady: boolean;
	}

	interface Props {
		composeValue: string;
		envValue: string;
		originalCompose: string;
		originalEnv: string;
		validation: ValidationState;
		globalVariableMap: Record<string, string>;
		fileIdPrefix: string;
		readOnly?: boolean;
		composeError?: string | null;
		envError?: string | null;
	}

	let {
		composeValue = $bindable(),
		envValue = $bindable(),
		originalCompose,
		originalEnv,
		validation = $bindable(),
		globalVariableMap,
		fileIdPrefix,
		readOnly = false,
		composeError,
		envError
	}: Props = $props();
</script>

<TemplateWorkspaceFiles>
	{#snippet compose()}
		<CodePanel
			title="compose.yaml"
			language="yaml"
			validationMode="compose"
			variant="plain"
			bind:value={composeValue}
			{readOnly}
			error={composeError ?? undefined}
			bind:hasErrors={validation.composeHasErrors}
			bind:validationReady={validation.composeValidationReady}
			fileId="{fileIdPrefix}:compose"
			originalValue={originalCompose}
			enableDiff
			editorContext={{ envContent: envValue, composeContents: [composeValue], globalVariables: globalVariableMap }}
		/>
	{/snippet}
	{#snippet env()}
		<CodePanel
			title=".env"
			language="env"
			variant="plain"
			bind:value={envValue}
			{readOnly}
			error={envError ?? undefined}
			bind:hasErrors={validation.envHasErrors}
			bind:validationReady={validation.envValidationReady}
			fileId="{fileIdPrefix}:env"
			originalValue={originalEnv}
			enableDiff
			editorContext={{ envContent: envValue, composeContents: [composeValue], globalVariables: globalVariableMap }}
		/>
	{/snippet}
</TemplateWorkspaceFiles>
