import { resolve } from '$app/paths';
import { error, redirect } from '@sveltejs/kit';
import { parse } from 'yaml';

import { m } from '#lib/paraglide/messages.js';
import { containerService } from '#lib/services/container-service.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { contextualResourceHref, previousResourcePath } from '#lib/utils/resource-parent.js';
import { loadTemplateAuthoringData, loadTemplateContent } from '#lib/utils/template-load.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

async function generateFromContainers(ids: string[], environmentId: string) {
	const { data, error } = await tryCatch(containerService.generateCompose(ids, environmentId));
	if (error) throwPageLoadError(error, 'Failed to generate compose file from containers');

	const parsed = await tryCatch(Promise.resolve(data.composeContent).then(parse));
	return { composeContent: data.composeContent, name: parsed.data?.name || Object.keys(parsed.data?.services ?? {})[0] || '' };
}

export const load: PageLoad = async ({ url, parent }) => {
	const { queryClient } = await parent();

	const templateId = url.searchParams.get('templateId');
	const sourceEnvironmentId = url.searchParams.get('fromEnv') ?? '';
	const sourceContainerIds = sourceEnvironmentId
		? (url.searchParams.get('fromContainers')?.split(',').filter(Boolean) ?? [])
		: [];

	if (sourceContainerIds.length && !hasPermission('projects:create', sourceEnvironmentId)) error(403);

	if (sourceContainerIds.length === 1 && hasPermission('projects:read', sourceEnvironmentId)) {
		const result = await tryCatch(containerService.getContainerForEnvironment(sourceEnvironmentId, sourceContainerIds[0]!));
		const projectId = result.data?.adoptedSource?.projectId;
		if (projectId) {
			const previous = previousResourcePath(url.href, '');
			const href = resolve(`/(app)/projects/[projectId]?tab=compose&env=${encodeURIComponent(sourceEnvironmentId)}`, {
				projectId
			});
			redirect(302, previous ? contextualResourceHref(href, new URL(previous, url).href) : href);
		}
	}

	const [{ defaultTemplates, globalVariables, permissions, loadErrors }, generated] = await Promise.all([
		loadTemplateAuthoringData(parent),
		sourceContainerIds.length ? generateFromContainers(sourceContainerIds, sourceEnvironmentId) : null
	]);

	const selectedTemplate = templateId
		? await loadTemplateContent(
				queryClient as Parameters<typeof loadTemplateContent>[0],
				templateId,
				permissions.canReadTemplates
			)
		: null;

	const template = selectedTemplate?.content?.template;
	if (template && (template.kind ?? 'compose') !== 'compose') {
		error(400, m.templates_incompatible_kind());
	}

	return {
		envTemplate: generated ? '' : selectedTemplate?.content?.envContent || '',
		defaultTemplate: generated?.composeContent || selectedTemplate?.content?.content || defaultTemplates.composeTemplate,
		selectedTemplate: selectedTemplate?.content?.template || null,
		selectedTemplateError: selectedTemplate?.error ?? null,
		selectedTemplateForbidden: selectedTemplate?.forbidden ?? false,
		templatePermissions: permissions,
		templateLoadErrors: loadErrors,
		sourceContainerIds,
		sourceEnvironmentId,
		sourceContainerName: generated?.name ?? '',
		globalVariables
	};
};
