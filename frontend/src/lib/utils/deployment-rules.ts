import { resolve } from '$app/paths';
import type { ResolvedPathname } from '$app/types';

import { m } from '#lib/paraglide/messages.js';

export function deploymentInterval(minutes: number): string {
	if (minutes === 1) return m.deployment_rule_every_minute();
	if (minutes === 60) return m.deployment_rule_every_hour();
	if (minutes % 60 === 0) return m.deployment_rule_every_hours({ count: minutes / 60 });
	return m.deployment_rule_every_minutes({ count: minutes });
}

export function resolveImageLabel(policy: string): string {
	return policy === 'changed' ? m.deployment_rule_changed() : m.deployment_rule_always();
}

export function deploymentRulesHref(
	environmentId: string,
	options?: { action: 'add' | 'edit' | 'remove'; stack?: string; back?: string }
): ResolvedPathname {
	const parameters = new URLSearchParams({ env: environmentId });
	if (options) {
		parameters.set('action', options.action);
		if (options.stack) parameters.set('stack', options.stack);
		if (options.back) parameters.set('back', options.back);
	}
	return `${resolve('/(app)/swarm/continuous-deployment')}?${parameters}` as ResolvedPathname;
}
