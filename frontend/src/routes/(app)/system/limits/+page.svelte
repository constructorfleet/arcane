<script lang="ts">
	import { resolve } from '$app/paths';

	import EnvironmentSettingsPage from '#lib/components/settings/environment/environment-settings-page.svelte';
	import SettingsRow from '#lib/components/settings/settings-row.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';
</script>

<EnvironmentSettingsPage
	title={m.system_limits()}
	description={m.system_limits_description()}
	backHref={resolve('/(app)/system')}
	keys={['maxImageUploadSize', 'gitSyncMaxFiles', 'gitSyncMaxTotalSizeMb', 'gitSyncMaxBinarySizeMb']}
>
	{#snippet content({ formInputs, mixed, lock, settings })}
		<div class="space-y-6">
			<SettingsSection title={m.image_upload_limits()}>
				{#if settings.values.maxImageUploadSize !== undefined}
					<SettingsRow
						for="max-upload-size"
						label={m.docker_max_upload_size_label()}
						description={m.docker_max_upload_size_description()}
						error={formInputs.maxImageUploadSize.error}
						mixed={mixed('maxImageUploadSize')}
						lock={lock('maxImageUploadSize')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="max-upload-size"
								type="number"
								bind:value={formInputs.maxImageUploadSize.value}
								aria-invalid={!!formInputs.maxImageUploadSize.error}
								placeholder={mixed('maxImageUploadSize') ? m.mixed() : undefined}
								disabled={!!lock('maxImageUploadSize')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
			</SettingsSection>
			<SettingsSection title={m.repository_import_limits()}>
				{#if settings.values.gitSyncMaxFiles !== undefined}
					<SettingsRow
						for="git-sync-max-files"
						label={m.repository_import_max_files_label()}
						description={m.repository_import_max_files_help()}
						error={formInputs.gitSyncMaxFiles.error}
						mixed={mixed('gitSyncMaxFiles')}
						lock={lock('gitSyncMaxFiles')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="git-sync-max-files"
								type="number"
								bind:value={formInputs.gitSyncMaxFiles.value}
								aria-invalid={!!formInputs.gitSyncMaxFiles.error}
								placeholder={mixed('gitSyncMaxFiles') ? m.mixed() : undefined}
								disabled={!!lock('gitSyncMaxFiles')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
				{#if settings.values.gitSyncMaxTotalSizeMb !== undefined}
					<SettingsRow
						for="git-sync-max-total-size"
						label={m.git_sync_max_total_size_label()}
						description={m.repository_import_max_total_size_help()}
						error={formInputs.gitSyncMaxTotalSizeMb.error}
						mixed={mixed('gitSyncMaxTotalSizeMb')}
						lock={lock('gitSyncMaxTotalSizeMb')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="git-sync-max-total-size"
								type="number"
								bind:value={formInputs.gitSyncMaxTotalSizeMb.value}
								aria-invalid={!!formInputs.gitSyncMaxTotalSizeMb.error}
								placeholder={mixed('gitSyncMaxTotalSizeMb') ? m.mixed() : undefined}
								disabled={!!lock('gitSyncMaxTotalSizeMb')}
								aria-describedby={describedBy}
								aria-errormessage={errorId}
							/>
						{/snippet}
					</SettingsRow>
				{/if}
				{#if settings.values.gitSyncMaxBinarySizeMb !== undefined}
					<SettingsRow
						for="git-sync-max-binary-size"
						label={m.git_sync_max_binary_size_label()}
						description={m.repository_import_max_binary_size_help()}
						error={formInputs.gitSyncMaxBinarySizeMb.error}
						mixed={mixed('gitSyncMaxBinarySizeMb')}
						lock={lock('gitSyncMaxBinarySizeMb')}
					>
						{#snippet children({ describedBy, errorId })}
							<Input
								id="git-sync-max-binary-size"
								type="number"
								bind:value={formInputs.gitSyncMaxBinarySizeMb.value}
								aria-invalid={!!formInputs.gitSyncMaxBinarySizeMb.error}
								placeholder={mixed('gitSyncMaxBinarySizeMb') ? m.mixed() : undefined}
								disabled={!!lock('gitSyncMaxBinarySizeMb')}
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
