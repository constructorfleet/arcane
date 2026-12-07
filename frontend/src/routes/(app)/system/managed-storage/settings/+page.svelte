<script lang="ts">
	import { resolve } from '$app/paths';

	import EnvironmentSettingsPage from '#lib/components/settings/environment/environment-settings-page.svelte';
	import SettingsRow from '#lib/components/settings/settings-row.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';
</script>

<EnvironmentSettingsPage
	title={m.managed_storage_settings()}
	description={m.managed_storage_settings_description()}
	backHref={resolve('/(app)/system/managed-storage')}
	keys={['projectsDirectory', 'templatesDirectory', 'swarmStackSourcesDirectory', 'swarmSopsAgeRecipients']}
>
	{#snippet content({ formInputs, mixed, lock, settings })}
		<div class="space-y-6">
			<SettingsSection title={m.managed_storage_bundle_settings()}>
				{#if settings.values.projectsDirectory !== undefined}
					<SettingsRow
						for="projects-directory"
						label={m.general_projects_directory_label()}
						description={m.general_projects_directory_help()}
						error={formInputs.projectsDirectory.error}
						mixed={mixed('projectsDirectory')}
						lock={lock('projectsDirectory')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="projects-directory"
								bind:value={formInputs.projectsDirectory.value}
								aria-invalid={!!formInputs.projectsDirectory.error}
								placeholder={mixed('projectsDirectory') ? m.mixed() : undefined}
								disabled={!!lock('projectsDirectory')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
				{#if settings.values.templatesDirectory !== undefined}
					<SettingsRow
						for="templates-directory"
						label={m.general_templates_directory_label()}
						description={m.general_templates_directory_help()}
						error={formInputs.templatesDirectory.error}
						mixed={mixed('templatesDirectory')}
						lock={lock('templatesDirectory')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="templates-directory"
								bind:value={formInputs.templatesDirectory.value}
								aria-invalid={!!formInputs.templatesDirectory.error}
								placeholder={mixed('templatesDirectory') ? m.mixed() : undefined}
								disabled={!!lock('templatesDirectory')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
				{#if settings.values.swarmStackSourcesDirectory !== undefined}
					<SettingsRow
						for="swarm-stack-sources-directory"
						label={m.environments_swarm_stack_source_label()}
						description={m.environments_swarm_stack_source_help()}
						error={formInputs.swarmStackSourcesDirectory.error}
						mixed={mixed('swarmStackSourcesDirectory')}
						lock={lock('swarmStackSourcesDirectory')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="swarm-stack-sources-directory"
								bind:value={formInputs.swarmStackSourcesDirectory.value}
								aria-invalid={!!formInputs.swarmStackSourcesDirectory.error}
								placeholder={mixed('swarmStackSourcesDirectory') ? m.mixed() : undefined}
								disabled={!!lock('swarmStackSourcesDirectory')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
				{#if settings.values.swarmSopsAgeRecipients !== undefined}
					<SettingsRow
						for="swarm-sops-age-recipients"
						label={m.swarm_sops_age_recipients()}
						description={m.swarm_sops_age_recipients_help()}
						error={formInputs.swarmSopsAgeRecipients.error}
						mixed={mixed('swarmSopsAgeRecipients')}
						lock={lock('swarmSopsAgeRecipients')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="swarm-sops-age-recipients"
								bind:value={formInputs.swarmSopsAgeRecipients.value}
								aria-invalid={!!formInputs.swarmSopsAgeRecipients.error}
								placeholder={mixed('swarmSopsAgeRecipients') ? m.mixed() : undefined}
								disabled={!!lock('swarmSopsAgeRecipients')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
			</SettingsSection>
		</div>
	{/snippet}
</EnvironmentSettingsPage>
