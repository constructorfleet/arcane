<script lang="ts">
	import { resolve } from '$app/paths';

	import EnvironmentSettingsPage from '#lib/components/settings/environment/environment-settings-page.svelte';
	import SettingsRow from '#lib/components/settings/settings-row.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';
</script>

<EnvironmentSettingsPage
	title={m.backup_retention_settings()}
	description={m.backup_cleanup_description()}
	backHref={resolve('/(app)/system/backups')}
	keys={['unmanagedBackupRetentionDays']}
>
	{#snippet content({ formInputs, mixed, lock, settings })}
		<div class="space-y-6">
			<SettingsSection>
				{#if settings.values.unmanagedBackupRetentionDays !== undefined}
					<SettingsRow
						for="unmanaged-backup-retention-days"
						label={m.unmanaged_backup_retention_days()}
						description={m.unmanaged_backup_retention_days_description()}
						helpText={m.unmanaged_backup_retention_days_help()}
						error={formInputs.unmanagedBackupRetentionDays.error}
						mixed={mixed('unmanagedBackupRetentionDays')}
						lock={lock('unmanagedBackupRetentionDays')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="unmanaged-backup-retention-days"
								type="number"
								bind:value={formInputs.unmanagedBackupRetentionDays.value}
								aria-invalid={!!formInputs.unmanagedBackupRetentionDays.error}
								placeholder={mixed('unmanagedBackupRetentionDays') ? m.mixed() : undefined}
								disabled={!!lock('unmanagedBackupRetentionDays')}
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
