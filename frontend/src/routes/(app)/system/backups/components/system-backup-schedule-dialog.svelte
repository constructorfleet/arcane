<script lang="ts">
	import { untrack } from 'svelte';

	import BackupPolicyDialog from '#lib/components/backup-policy-dialog.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { systemBackupService } from '#lib/services/system-backup-service.js';
	import type {
		UpdateBackupPolicy,
		S3Destination,
		SystemBackupPolicy,
		SystemVolumeBackupOption,
		SystemVolumeBackupPolicy,
		SystemVolumeSelectionMode,
		UpdateSystemVolumeBackupPolicy
	} from '#lib/types/backup.js';
	import { backupPolicyUpdateFromPolicy } from '#lib/utils/backups.js';

	import SystemVolumeScopeFields from './system-volume-scope-fields.svelte';

	type BackupType = 'system' | 'volume';

	let {
		open = $bindable(),
		initialType,
		policyId,
		systemPolicies,
		volumePolicies,
		recoveryKeyStored,
		executionSupported,
		destinations,
		volumeOptions,
		volumeOptionsLoading,
		onSystemSaved,
		onVolumeSaved
	}: {
		open: boolean;
		initialType: BackupType;
		policyId?: string;
		systemPolicies: SystemBackupPolicy[];
		volumePolicies: SystemVolumeBackupPolicy[];
		recoveryKeyStored: boolean;
		executionSupported?: boolean;
		destinations: S3Destination[];
		volumeOptions: SystemVolumeBackupOption[];
		volumeOptionsLoading: boolean;
		onSystemSaved: (policies: SystemBackupPolicy[]) => void;
		onVolumeSaved: (policies: SystemVolumeBackupPolicy[]) => void;
	} = $props();

	const initialVolumePolicy = untrack(() => volumePolicies.find((policy) => policy.id === policyId));
	let selectionMode = $state<SystemVolumeSelectionMode>(initialVolumePolicy?.selectionMode ?? 'all');
	let volumeNames = $state<string[]>([...(initialVolumePolicy?.volumeNames ?? [])]);
	let ignoreAnonymous = $state(initialVolumePolicy?.ignoreAnonymous ?? true);
	const systemEnabledError = $derived.by(() => {
		if (executionSupported === false) return m.system_backups_execution_unsupported();
		if (!recoveryKeyStored) return m.system_backups_recovery_key_schedule_required();
		return null;
	});

	function volumePayload(policy: SystemVolumeBackupPolicy): UpdateSystemVolumeBackupPolicy {
		return {
			...backupPolicyUpdateFromPolicy(policy, true),
			selectionMode: policy.selectionMode,
			volumeNames: policy.volumeNames,
			ignoreAnonymous: policy.ignoreAnonymous
		};
	}

	function extendVolumeUpdate(update: UpdateBackupPolicy): UpdateSystemVolumeBackupPolicy {
		return {
			...update,
			stopContainers: update.stopContainers ?? false,
			selectionMode,
			volumeNames,
			ignoreAnonymous
		};
	}

	async function updateSystemPolicies(policies: UpdateBackupPolicy[]) {
		return (await systemBackupService.updatePolicies(policies)).policies;
	}

	async function updateVolumePolicies(policies: UpdateSystemVolumeBackupPolicy[]) {
		return (await systemBackupService.updateSystemVolumeConfig(policies)).policies;
	}
</script>

{#snippet VolumeScope()}
	<SystemVolumeScopeFields
		idPrefix="system-volume-backup-schedule"
		{selectionMode}
		{volumeNames}
		{ignoreAnonymous}
		options={volumeOptions}
		loading={volumeOptionsLoading}
		onChange={(values) => {
			selectionMode = values.selectionMode ?? selectionMode;
			volumeNames = values.volumeNames ?? volumeNames;
			ignoreAnonymous = values.ignoreAnonymous ?? ignoreAnonymous;
		}}
	/>
{/snippet}

{#if initialType === 'system'}
	<BackupPolicyDialog
		bind:open
		idPrefix="system-backup-policy"
		policies={systemPolicies}
		{policyId}
		addTitle={m.system_backups_add_schedule()}
		description={m.system_backups_schedule_description()}
		enabledDescription={m.system_backups_enabled_description()}
		enabledError={systemEnabledError}
		defaultSchedule="0 3 * * *"
		defaultEnabled={recoveryKeyStored && executionSupported !== false}
		{destinations}
		updatePolicies={updateSystemPolicies}
		messages={{
			saved: m.system_backups_policy_saved(),
			saveFailed: m.system_backups_policy_failed(),
			removed: m.system_backups_schedule_removed()
		}}
		onSaved={onSystemSaved}
		contentClass="sm:max-w-190"
	/>
{:else}
	<BackupPolicyDialog
		bind:open
		idPrefix="system-volume-backup-policy"
		policies={volumePolicies}
		{policyId}
		addTitle={m.system_backups_add_schedule()}
		description={m.system_backups_schedule_description()}
		enabledDescription={m.system_volume_backups_enabled_description()}
		defaultSchedule="0 2 * * *"
		showStopContainers
		{destinations}
		afterFields={VolumeScope}
		policyPayload={volumePayload}
		extendUpdate={extendVolumeUpdate}
		updatePolicies={updateVolumePolicies}
		messages={{
			saved: m.system_volume_backups_saved(),
			saveFailed: m.system_volume_backups_save_failed(),
			removed: m.system_volume_backups_schedule_removed()
		}}
		onSaved={onVolumeSaved}
		contentClass="sm:max-w-190"
	/>
{/if}
