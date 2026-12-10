import { error } from '@sveltejs/kit';

import type { ComposeResourceScope } from '#lib/components/code-editor/analysis/types.js';
import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
import { m } from '#lib/paraglide/messages.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';
import { extractApiErrorStatus, throwPageLoadError } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { destinationEnvironmentId, resolveDetailEnvironmentId } from '#lib/utils/environments.js';
import {
	missingStackSecretPaths,
	onboardStackConfigFiles,
	stageObservedStackSecrets,
	stageStackSecretReplacement
} from '#lib/utils/stack-resource-source.js';
import { loadTemplateAuthoringData, loadTemplateContent } from '#lib/utils/template-load.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load = (async ({ parent, url }) => {
	const [{ queryClient, user }] = await Promise.all([parent(), environmentStore.ready]);
	const templateId = url.searchParams.get('templateId');
	const fromStack = url.searchParams.get('fromStack');
	const adoptedStackName = url.searchParams.get('adoptStack');
	const adoptedServiceId = url.searchParams.get('fromService') ?? undefined;
	const serviceSource =
		url.pathname.endsWith('/swarm/services/source') || url.searchParams.get('serviceSource') === '1' || !!adoptedServiceId;
	const sourceStackName = fromStack ? decodeURIComponent(fromStack) : null;
	const isEditMode = sourceStackName !== null;
	if (adoptedStackName && (isEditMode || (serviceSource && !adoptedServiceId))) {
		error(400, m.swarm_stack_observed_load_failed());
	}
	const replacementSecret = url.searchParams.get('replaceSecret');
	const onboardConfigs = isEditMode && url.searchParams.get('onboardConfigs') === '1';

	let envId: string;
	if (isEditMode || adoptedStackName) {
		envId = await resolveDetailEnvironmentId(url);
	} else {
		const environments = (await queryClient.query(swarmEnvironmentsQueryOptions('swarm-stacks:create'))).managers;
		envId = destinationEnvironmentId(url.searchParams.get('env') ?? '', 'swarm-stacks:create', environments);
	}

	const sourceStackPromise = sourceStackName
		? tryCatch(swarmService.getStackSource(sourceStackName, envId, serviceSource || undefined)).then((result) => {
				if (result.error === null) return result.data;
				if (extractApiErrorStatus(result.error) === 404) throw error(404, m.saved_source_not_found());
				throwPageLoadError(result.error, m.failed_to_load_saved_stack_source());
			})
		: Promise.resolve(null);

	const observedName = onboardConfigs ? sourceStackName : adoptedStackName;
	const observedStackPromise = observedName
		? tryCatch(
				swarmService.getObservedStackCompose(observedName, envId, {
					serviceId: adoptedServiceId,
					serviceSource: serviceSource || undefined,
					recoverConfigs: !!adoptedStackName && hasPermission('swarm-configs:read', envId) ? true : undefined,
					adoptConfigs: !adoptedServiceId && hasPermission('swarm-configs:read', envId) ? true : undefined
				})
			).then((result) => {
				if (result.error === null) return result.data;
				const status = extractApiErrorStatus(result.error);
				if (onboardConfigs && status === 404) return null;
				throwPageLoadError(result.error, m.swarm_stack_observed_load_failed());
			})
		: Promise.resolve(null);

	const [{ defaultTemplates, globalVariables, permissions, loadErrors }, sourceStack, observedStack] = await Promise.all([
		loadTemplateAuthoringData(parent),
		sourceStackPromise,
		observedStackPromise
	]);

	const selectedTemplate = templateId
		? await loadTemplateContent(
				queryClient as Parameters<typeof loadTemplateContent>[0],
				templateId,
				permissions.canReadTemplates
			)
		: null;

	if (adoptedStackName && !observedStack) error(404, m.swarm_stack_observed_load_failed());

	const template = selectedTemplate?.content?.template;
	if (templateId && (serviceSource || (template && template.kind !== 'stack'))) {
		error(400, m.templates_incompatible_kind());
	}

	const stagedConfigs =
		onboardConfigs && sourceStack && observedStack?.ownedConfigs
			? onboardStackConfigFiles(sourceStack, observedStack.ownedConfigs)
			: undefined;
	const observedConfigFiles = !isEditMode ? Object.values(observedStack?.ownedConfigs ?? {}) : [];
	const originalFiles =
		stagedConfigs?.files ?? sourceStack?.files ?? (adoptedStackName ? observedConfigFiles : (template?.bundle?.files ?? []));
	const originalCompose = isEditMode
		? (stagedConfigs?.composeContent ?? sourceStack?.composeContent ?? '')
		: adoptedStackName
			? (observedStack?.composeContent ?? '')
			: (selectedTemplate?.content?.content ?? defaultTemplates.swarmStackTemplate);
	const originalOverride =
		stagedConfigs?.overrideContent ??
		sourceStack?.overrideContent ??
		(!adoptedStackName ? template?.bundle?.overrideContent : undefined) ??
		'';
	const composePath =
		sourceStack?.composePath ??
		(!adoptedStackName ? template?.bundle?.composePath : undefined) ??
		(isEditMode ? 'compose.yaml' : 'compose/compose.yml');
	const stagedSecret = replacementSecret
		? stageStackSecretReplacement(
				{
					name: sourceStackName ?? adoptedStackName ?? '',
					composePath,
					composeContent: originalCompose,
					overrideContent: originalOverride,
					files: originalFiles
				},
				replacementSecret
			)
		: undefined;
	if (replacementSecret && (!sourceStack || !stagedSecret || !hasPermission('swarm-secrets:update', envId))) {
		error(400, m.swarm_secret_replacement_unavailable());
	}
	const composeContent =
		stagedSecret?.composeContent ??
		(adoptedStackName
			? stageObservedStackSecrets({ name: adoptedStackName, composePath, composeContent: originalCompose, files: originalFiles })
					.composeContent
			: originalCompose);
	const overrideContent = stagedSecret?.overrideContent ?? originalOverride;
	const savedFiles = stagedSecret?.files ?? originalFiles;
	const missingSecretPaths = missingStackSecretPaths({ composePath, composeContent, overrideContent, files: savedFiles });
	const sourceFiles = [
		...savedFiles,
		...missingSecretPaths.map((relativePath) => ({ relativePath, content: '', needsSopsKey: false }))
	];
	const viewOnly = isEditMode && url.searchParams.get('viewOnly') === '1';
	const draftKey =
		user?.id && !adoptedStackName && !viewOnly
			? JSON.stringify([
					'hivemind.swarm-compose-draft.v1',
					user.id,
					envId,
					sourceStackName ?? adoptedStackName,
					templateId,
					...(onboardConfigs ? ['configs'] : []),
					...(replacementSecret ? ['secret', replacementSecret] : [])
				])
			: undefined;
	const draftBaseline =
		draftKey && globalThis.crypto?.subtle
			? Array.from(
					new Uint8Array(
						await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify([composeContent, overrideContent])))
					)
				)
					.map((byte) => byte.toString(16).padStart(2, '0'))
					.join('')
			: undefined;

	const resourceKind = url.searchParams.get('kind');
	const resourceKey = url.searchParams.get('resource');
	let composeResource: ComposeResourceScope | undefined;
	if (
		isEditMode &&
		resourceKey &&
		(resourceKind === 'networks' || resourceKind === 'volumes' || resourceKind === 'secrets' || resourceKind === 'configs')
	) {
		composeResource = { kind: resourceKind, key: resourceKey };
	}

	const requestedWorkspaceFile = url.searchParams.get('workspaceFile');
	const workspaceFile =
		stagedSecret?.relativePath ??
		sourceFiles.find((file) => file.relativePath === requestedWorkspaceFile)?.relativePath ??
		stagedConfigs?.imported[0];

	return {
		envId,
		serviceSource,
		adoptedStackName,
		adoptedServiceId,
		viewOnly,
		usesObservedCompose: !isEditMode && !!observedStack,
		onboardConfigs,
		onboardedConfigCount: stagedConfigs?.imported.length ?? observedConfigFiles.length,
		savedSource: onboardConfigs || stagedSecret ? sourceStack : undefined,
		composePath,
		replacementSecretFile: stagedSecret?.relativePath,
		missingSecretPaths,
		observedComposeContent: adoptedStackName ? originalCompose : undefined,
		envTemplate: isEditMode
			? (sourceStack?.envContent ?? '')
			: adoptedStackName
				? ''
				: (selectedTemplate?.content?.envContent ?? defaultTemplates.swarmStackEnvTemplate),
		defaultTemplate: composeContent,
		overrideTemplate: overrideContent,
		draftKey,
		draftBaseline,
		sourceFiles,
		isEditMode,
		selectedTemplate: selectedTemplate?.content?.template || null,
		canUseTemplates: permissions.canListTemplates && permissions.canReadTemplates,
		selectedTemplateError: selectedTemplate?.error ?? null,
		selectedTemplateForbidden: selectedTemplate?.forbidden ?? false,
		templateLoadErrors: loadErrors,
		sourceStackName: sourceStack?.name || sourceStackName || null,
		composeResource,
		workspaceFile,
		editorTitle: url.searchParams.get('title') ?? undefined,
		editorTitleKind: url.searchParams.get('titleKind') ?? undefined,
		composeService: isEditMode ? (url.searchParams.get('service') ?? undefined) : undefined,
		composeFile:
			isEditMode && url.searchParams.get('file') === 'override' && sourceStack?.overrideContent ? 'override' : 'compose',
		globalVariables
	};
}) satisfies PageLoad;
