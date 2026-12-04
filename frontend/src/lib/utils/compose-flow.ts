import { parseDocument } from 'yaml';
import { z } from 'zod/v4';

import { arcaneButtonVariants, actionConfigs } from '#lib/components/arcane-button/variants.js';
import { m } from '#lib/paraglide/messages.js';
import userStore from '#lib/stores/user-store.svelte.js';
import type { ProjectEditorLayout } from '#lib/types/user.js';
import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
import { tryCatch } from '#lib/utils/try-catch.js';

export type ConvertedDockerRun = {
	dockerCompose: string;
	envVars: string;
	serviceName: string;
};

export const templateBtnClass = arcaneButtonVariants({
	tone: actionConfigs.template?.tone ?? 'outline-primary',
	size: 'default',
	hoverEffect: 'none'
});

export const composeTreeSplitProps = {
	variant: 'gap',
	handleSize: 12,
	firstClass: 'flex min-h-0 flex-col',
	secondClass: 'flex min-h-0 flex-col',
	minSize: 200,
	maxSize: 480,
	minSecondSize: 360,
	defaultRatio: 0.22,
	stackBelow: 1024,
	fitFirst: true
} as const;

export type ProjectEditorLayoutMode = Exclude<ProjectEditorLayout, 'auto'>;

export function projectEditorLayoutPreference(): ProjectEditorLayout {
	const value = userStore.current?.preferences?.defaultProjectEditorLayout;
	return value === 'classic' || value === 'tree' ? value : 'auto';
}

export function resolveProjectEditorLayout(autoLayout: ProjectEditorLayoutMode): ProjectEditorLayoutMode {
	const preference = projectEditorLayoutPreference();
	return preference === 'auto' ? autoLayout : preference;
}

export function templateNameSlug(name: string): string {
	return name.toLowerCase().replace(/[^a-z0-9-_]/g, '-');
}

// Returns the normalized top-level `name:` from compose YAML content, or null
// when the key is absent or unusable. Interpolated names (containing `${`)
// and unparseable content are treated as absent, mirroring the backend's
// ComposeContentProjectName so the name lock engages identically on both sides.
export function extractComposeYamlName(content: string): string | null {
	if (!content?.trim()) return null;
	try {
		const doc = parseDocument(content);
		if (doc.errors.length > 0) return null;
		const raw = doc.get('name', false);
		if (typeof raw !== 'string' || raw.includes('${')) return null;
		const normalized = raw
			.trim()
			.toLowerCase()
			.replace(/[^a-z0-9_-]/g, '')
			.replace(/^[_-]+/, '');
		return normalized || null;
	} catch {
		return null;
	}
}

export function createComposeEditorSchema(nameRequiredMessage: string) {
	return z.object({
		name: z.string().min(1, nameRequiredMessage),
		composeContent: z.string().refine((value) => value.trim().length > 0, m.compose_content_is_required()),
		envContent: z.string().optional().default('')
	});
}

type ValidatedComposeTemplate = {
	name: string;
	composeContent: string;
	envContent?: string;
};

type SubmitComposeResourceOptions<TResult> = {
	validate: () => ValidatedComposeTemplate | undefined | false | null;
	setLoading: (value: boolean) => void;
	submit: (payload: ValidatedComposeTemplate) => Promise<TResult>;
	failureMessage: (name: string) => string;
	onSuccess: (result: TResult, payload: ValidatedComposeTemplate) => void | Promise<void>;
};

export async function submitComposeResourceForm<TResult>({
	validate,
	setLoading,
	submit,
	failureMessage,
	onSuccess
}: SubmitComposeResourceOptions<TResult>) {
	const validated = validate();
	if (!validated) return;

	setLoading(true);
	await handleApiResultWithCallbacks({
		result: await tryCatch((async () => await submit(validated))()),
		message: failureMessage(validated.name),
		setLoadingState: setLoading,
		onSuccess: async (result) => {
			await onSuccess(result, validated);
		}
	});
}
