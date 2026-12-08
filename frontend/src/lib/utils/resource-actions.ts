import { goto } from '$app/navigation';
import { resolve } from '$app/paths';

import type { ActionButton } from '#lib/components/action-button-group/types.js';
import { m } from '#lib/paraglide/messages.js';

import { repositoryImportHref, resourceDetailHref } from './resource-navigation.js';

type ComposeResourceKind = Parameters<typeof repositoryImportHref>[0] | 'service';

export function composeResourceLabel(kind: ComposeResourceKind): string {
	return { stack: m.swarm_stack, service: m.swarm_service, compose: m.project }[kind]();
}

export function createComposeResourceAction(kind: ComposeResourceKind, canImport = false, env?: string): ActionButton {
	const resource = composeResourceLabel(kind);
	const editor = {
		stack: '/(app)/swarm/stacks/new',
		service: '/(app)/swarm/services/source',
		compose: '/(app)/projects/new'
	} as const;
	return {
		id: 'create',
		action: 'create',
		placement: 'primary',
		label: m.new_resource({ resource }),
		menuItems: [
			{
				id: 'scratch',
				label: m.create_from_scratch(),
				onclick: () => goto(resourceDetailHref(resolve(editor[kind])))
			},
			...(canImport && kind !== 'service'
				? [
						{
							id: 'import',
							label: m.import_from_repository(),
							onclick: () => goto(repositoryImportHref(kind, env))
						}
					]
				: [])
		]
	};
}

type CreateRefreshActionOptions = {
	create?: {
		allowed: boolean;
		label: string;
		onclick: () => void;
	};
	refreshLabel: string;
	onRefresh: () => void | Promise<void>;
	refreshing: boolean;
};

export function createRefreshActionButtons({
	create,
	refreshLabel,
	onRefresh,
	refreshing
}: CreateRefreshActionOptions): ActionButton[] {
	const buttons: ActionButton[] = [];
	if (create?.allowed) {
		buttons.push({
			id: 'create',
			action: 'create',
			placement: 'primary',
			label: create.label,
			onclick: create.onclick
		});
	}
	buttons.push({
		id: 'refresh',
		action: 'refresh',
		placement: 'secondary',
		iconOnly: true,
		label: refreshLabel,
		onclick: onRefresh,
		loading: refreshing,
		disabled: refreshing
	});
	return buttons;
}
