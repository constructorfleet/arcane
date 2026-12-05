import { ClockIcon, RefreshIcon, SuccessIcon } from '#lib/icons/index.js';
import type { SettingsStatCard } from '#lib/layouts/types.js';
import { m } from '#lib/paraglide/messages.js';

export function backupHeaderStats(total = 0, active = 0, successful = 0): SettingsStatCard[] {
	return [
		{ title: m.common_total(), value: total, icon: RefreshIcon, iconColor: 'text-info' },
		{ title: m.common_active(), value: active, icon: ClockIcon, iconColor: 'text-purple' },
		{ title: m.common_successful(), value: successful, icon: SuccessIcon, iconColor: 'text-success' }
	];
}
