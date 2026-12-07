<script lang="ts">
	import type { ResolvedPathname } from '$app/types';
	import type { Snippet } from 'svelte';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import EnvironmentSettingsScopeBar from '#lib/components/settings/environment-settings-scope-bar.svelte';
	import { EmptyState } from '#lib/components/states/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { useEnvironmentSettingsScope } from '#lib/hooks/use-environment-settings-scope.svelte.js';
	import { ArrowLeftIcon, ConnectionIcon } from '#lib/icons/index.js';
	import { SettingsPageLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { hasPermission } from '#lib/utils/auth.js';

	import type { EnvironmentSettingsValues } from './environment-form-schema';
	import EnvironmentSettingsForm from './environment-settings-form.svelte';
	import type { EnvironmentSettingsContent } from './tab-props';

	let {
		title,
		description,
		backHref,
		keys,
		permissions = [],
		content
	}: {
		title: string;
		description?: string;
		backHref?: ResolvedPathname;
		keys: (keyof EnvironmentSettingsValues)[];
		permissions?: string[];
		content: Snippet<[EnvironmentSettingsContent, ReturnType<typeof useEnvironmentSettingsScope>]>;
	} = $props();

	const scope = useEnvironmentSettingsScope(() => permissions);
	const readOnly = $derived(
		scope.entries.some(
			({ environment, settings }) => settings.readOnly || !hasPermission('environment-settings:update', environment.id)
		)
	);
</script>

<SettingsPageLayout {title} {description} showReadOnlyTag={readOnly}>
	{#snippet mainContent()}
		<div class="space-y-6">
			{#if backHref}
				<ArcaneButton action="base" tone="outline" href={backHref} icon={ArrowLeftIcon} customLabel={m.common_back()} />
			{/if}
			<EnvironmentSettingsScopeBar
				selectedId={scope.selectedId}
				environments={scope.environments}
				offlineCount={scope.offlineCount}
			/>
			{#if scope.isLoading}
				<div class="flex h-32 items-center justify-center">
					<Spinner class="size-8" />
				</div>
			{:else if scope.entries.length === 0}
				<EmptyState icon={ConnectionIcon} title={m.environments_settings_offline_title()} />
			{:else}
				<fieldset disabled={readOnly} class="contents">
					{#key scope.version}
						<EnvironmentSettingsForm {scope} {keys} {content} {readOnly} />
					{/key}
				</fieldset>
			{/if}
		</div>
	{/snippet}
</SettingsPageLayout>
