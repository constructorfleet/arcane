import { resolve } from '$app/paths';
import { queryOptions } from '@tanstack/svelte-query';

import { SecretsIcon, ConfigsIcon, type IconType } from '#lib/icons/index.js';
import { m } from '#lib/paraglide/messages.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { swarmService } from '#lib/services/swarm-service.js';
import type { SwarmStackSource } from '#lib/types/swarm.js';
import type { SwarmKvKind, SwarmKvSummary } from '#lib/types/ui/swarm.js';
import { extractApiErrorStatus } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { missingStackSecretPaths, stackResourceSource, stageStackSecretReplacement } from '#lib/utils/stack-resource-source.js';
import { tryCatch } from '#lib/utils/try-catch.js';

export type SwarmKvResource = {
	kind: SwarmKvKind;
	persistKey: string;
	permissions: Record<'list' | 'read' | 'create' | 'update' | 'delete', string>;
	icon: IconType;
	resource: () => string;
	title: () => string;
	subtitle: () => string;
	createLabel: () => string;
	namePlaceholder: () => string;
	nameRequired: () => string;
	createSuccess: (name: string) => string;
	createFailed: () => string;
	deleteConfirm: (name: string) => string;
	deleteSuccess: (name: string) => string;
	deleteFailed: (name: string) => string;
};

export const swarmKvResources: Record<SwarmKvKind, SwarmKvResource> = {
	secrets: {
		kind: 'secrets',
		persistKey: 'arcane-swarm-secrets-table',
		permissions: {
			list: 'swarm-secrets:list',
			read: 'swarm-secrets:read',
			create: 'swarm-secrets:create',
			update: 'swarm-secrets:update',
			delete: 'swarm-secrets:delete'
		},
		icon: SecretsIcon,
		resource: m.swarm_secret,
		title: m.swarm_secrets_title,
		subtitle: m.swarm_secrets_subtitle,
		createLabel: m.create_secret,
		namePlaceholder: m.swarm_secrets_name_placeholder,
		nameRequired: m.swarm_secrets_name_required,
		createSuccess: (name) => m.swarm_secrets_create_success({ name }),
		createFailed: m.swarm_secrets_create_failed,
		deleteConfirm: (name) => m.swarm_secrets_delete_confirm({ name }),
		deleteSuccess: (name) => m.swarm_secrets_delete_success({ name }),
		deleteFailed: (name) => m.swarm_secrets_delete_failed({ name })
	},
	configs: {
		kind: 'configs',
		persistKey: 'arcane-swarm-configs-table',
		permissions: {
			list: 'swarm-configs:list',
			read: 'swarm-configs:read',
			create: 'swarm-configs:create',
			update: 'swarm-configs:update',
			delete: 'swarm-configs:delete'
		},
		icon: ConfigsIcon,
		resource: m.swarm_config,
		title: m.swarm_configs_title,
		subtitle: m.swarm_configs_subtitle,
		createLabel: m.create_config,
		namePlaceholder: m.swarm_configs_name_placeholder,
		nameRequired: m.swarm_configs_name_required,
		createSuccess: (name) => m.swarm_configs_create_success({ name }),
		createFailed: m.swarm_configs_create_failed,
		deleteConfirm: (name) => m.swarm_configs_delete_confirm({ name }),
		deleteSuccess: (name) => m.swarm_configs_delete_success({ name }),
		deleteFailed: (name) => m.swarm_configs_delete_failed({ name })
	}
};

export function decodeBase64ToText(base64Value: string): string {
	try {
		const binary = atob(base64Value);
		const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
		return new TextDecoder().decode(bytes);
	} catch {
		return '';
	}
}

export function encodeTextToBase64(value: string): string {
	const bytes = new TextEncoder().encode(value);
	let binary = '';
	for (const byte of bytes) {
		binary += String.fromCharCode(byte);
	}
	return btoa(binary);
}

export function swarmKvSourceFile(source: SwarmStackSource, kind: SwarmKvKind, item: SwarmKvSummary) {
	const name = item.spec.Labels?.['app.getarcane.swarm.resource.name'] ?? item.spec.Name;
	const file = stackResourceSource(source, kind, name)?.resourceFile;
	return kind === 'secrets' && !file?.relativePath.startsWith('secrets/') ? undefined : file;
}

export function swarmKvWorkspaceHref(
	stack: string,
	environmentId: string,
	relativePath: string,
	kind: SwarmKvKind,
	name: string,
	serviceSource = false
) {
	const query = new URLSearchParams({
		env: environmentId,
		fromStack: stack,
		workspaceFile: relativePath,
		titleKind: kind,
		title: name
	});
	return `${resolve(serviceSource ? '/(app)/swarm/services/source' : '/(app)/swarm/stacks/new')}?${query}`;
}

export function swarmKvSourceActionQuery(kind: SwarmKvKind, item: SwarmKvSummary, environmentId: string) {
	return queryOptions({
		queryKey: [...queryKeys.swarm.kvSourceActions(environmentId), kind, item.id],
		queryFn: () => swarmKvSourceAction(kind, item, environmentId),
		enabled: hasPermission(swarmKvResources[kind].permissions.read, environmentId),
		retry: false
	});
}

async function swarmKvSourceAction(
	kind: SwarmKvKind,
	item: SwarmKvSummary,
	environmentId: string
): Promise<{ href: string; label: string } | null> {
	if (!hasPermission('swarm-stacks:read', environmentId)) return null;
	const serviceOwner = item.spec.Labels?.['app.getarcane.swarm.service-source'];
	let stack = item.spec.Labels?.['com.docker.stack.namespace'] ?? serviceOwner;
	let standaloneService: string | undefined;
	if (!stack && kind === 'secrets' && hasPermission('swarm-services:list', environmentId)) {
		const result = await tryCatch(
			swarmService.getServices({ pagination: { page: 1, limit: 100 }, filters: { secretId: item.id } }, environmentId)
		);
		if (result.error !== null || result.data.pagination.totalItems > result.data.data.length) return null;
		const consumers = result.data.data.filter((service) => service.secrets?.some((secret) => secret.id === item.id));
		const owners = new Set(
			consumers.map((service) => (service.stackName ? `stack:${service.stackName}` : `service:${service.id}`))
		);
		if (owners.size !== 1) return null;
		const first = consumers[0];
		if (!first) return null;
		stack = first.stackName || first.name;
		standaloneService = first.stackName ? undefined : first.id;
	}
	if (!stack) return null;

	const independent = !!(serviceOwner || standaloneService);
	const source = await tryCatch(swarmService.getStackSource(stack, environmentId, independent || undefined));
	const path = resolve(independent ? '/(app)/swarm/services/source' : '/(app)/swarm/stacks/new');
	const query = new URLSearchParams({ env: environmentId });
	if (source.error !== null) {
		if (
			extractApiErrorStatus(source.error) !== 404 ||
			!hasPermission('swarm-stacks:create', environmentId) ||
			(independent &&
				(!standaloneService ||
					!hasPermission('swarm-services:create', environmentId) ||
					!hasPermission('swarm-services:update', environmentId)))
		)
			return null;
		query.set('adoptStack', stack);
		if (standaloneService) query.set('fromService', standaloneService);
		return { href: `${path}?${query}`, label: independent ? m.onboard_service() : m.onboard_stack() };
	}
	if (
		!hasPermission('swarm-stacks:update', environmentId) ||
		!hasPermission(swarmKvResources[kind].permissions.update, environmentId)
	)
		return null;
	const name = item.spec.Labels?.['app.getarcane.swarm.resource.name'] ?? item.spec.Name;
	const match = stackResourceSource(source.data, kind, name);
	const relativePath = match?.relativePath;
	if (
		relativePath &&
		(kind === 'secrets'
			? relativePath.startsWith('secrets/') &&
				(!!match?.resourceFile || missingStackSecretPaths(source.data).includes(relativePath))
			: !!match?.resourceFile)
	) {
		return {
			href: swarmKvWorkspaceHref(stack, environmentId, relativePath, kind, item.spec.Name, independent),
			label: m.common_edit()
		};
	}
	if (kind !== 'secrets' || !stageStackSecretReplacement(source.data, item.spec.Name)) return null;
	query.set('fromStack', stack);
	query.set('replaceSecret', item.spec.Name);
	query.set('titleKind', kind);
	query.set('title', item.spec.Name);
	return { href: `${path}?${query}`, label: m.common_edit() };
}
