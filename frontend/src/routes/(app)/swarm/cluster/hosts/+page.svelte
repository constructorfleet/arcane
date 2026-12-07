<script lang="ts">
	import { resolve } from '$app/paths';

	import EnvironmentSettingsPage from '#lib/components/settings/environment/environment-settings-page.svelte';
	import SettingsRow from '#lib/components/settings/settings-row.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { ClusterIcon } from '#lib/icons/index.js';
	import { SettingsAreaLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';

	import ProjectDiscoveryPaths from './project-discovery-paths.svelte';
</script>

<SettingsAreaLayout rootUrl={resolve('/(app)/swarm/cluster')} rootTitle={m.cluster()} rootIcon={ClusterIcon}>
	<EnvironmentSettingsPage
		title={m.host_storage_settings()}
		description={m.host_storage_settings_description()}
		backHref={resolve('/(app)/swarm/cluster')}
		keys={['projectsDirectories', 'followProjectSymlinks', 'diskUsagePath']}
	>
		{#snippet content({ formInputs, mixed, lock, settings }, scope)}
			<div class="space-y-6">
				<SettingsSection title={m.host_compose_discovery()}>
					{#if settings.values.projectsDirectories !== undefined}
						<ProjectDiscoveryPaths
							{formInputs}
							{mixed}
							{lock}
							{settings}
							environmentId={scope.entries.length === 1 ? scope.primaryId : ''}
						/>
					{/if}
					{#if settings.values.followProjectSymlinks !== undefined}
						<SettingsRow
							for="follow-project-symlinks"
							label={m.general_follow_project_symlinks_label()}
							description={m.general_follow_project_symlinks_help()}
							layout="switch"
							mixed={mixed('followProjectSymlinks')}
							lock={lock('followProjectSymlinks')}
						>
							{#snippet children({ describedBy })}
								<Switch
									id="follow-project-symlinks"
									bind:checked={formInputs.followProjectSymlinks.value}
									data-mixed={!!mixed('followProjectSymlinks') || undefined}
									disabled={!!lock('followProjectSymlinks')}
									aria-describedby={describedBy}
								/>
							{/snippet}
						</SettingsRow>
					{/if}
				</SettingsSection>
				<SettingsSection title={m.host_disk_usage_measurement()}>
					{#if settings.values.diskUsagePath !== undefined}
						<SettingsRow
							for="disk-usage-path"
							label={m.disk_usage_settings()}
							description={m.disk_usage_settings_description()}
							error={formInputs.diskUsagePath.error}
							mixed={mixed('diskUsagePath')}
							lock={lock('diskUsagePath')}
						>
							{#snippet children({ describedBy, errorId })}
								<Input
									id="disk-usage-path"
									bind:value={formInputs.diskUsagePath.value}
									aria-invalid={!!formInputs.diskUsagePath.error}
									placeholder={mixed('diskUsagePath') ? m.mixed() : undefined}
									disabled={!!lock('diskUsagePath')}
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
</SettingsAreaLayout>
