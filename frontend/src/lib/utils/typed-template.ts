import { resolve } from '$app/paths';
import { isMap, parseDocument, type Document } from 'yaml';

import { m } from '#lib/paraglide/messages.js';
import type { Template, TemplateBundle, TemplateKind } from '#lib/types/template.js';
import type { WorkspaceFileDraft } from '#lib/types/ui/workspace.js';
import { workspaceFileBasename, workspaceFileParentPath } from '#lib/utils/workspace-files.js';

export function templateKindFromQuery(kind: string | null, fallback: TemplateKind): TemplateKind {
	return kind === 'compose' || kind === 'stack' ? kind : fallback;
}

export function templateKindLabel(kind: TemplateKind = 'compose'): string {
	switch (kind) {
		case 'stack':
			return m.templates_kind_stack();
		default:
			return m.project();
	}
}

export function templateCreatePermission(kind: TemplateKind = 'compose'): 'projects:create' | 'swarm-stacks:create' {
	return kind === 'compose' ? 'projects:create' : 'swarm-stacks:create';
}

export function templateAuthoringHref(template: Pick<Template, 'id' | 'kind'>, environmentId?: string): string {
	const search = new URLSearchParams({ templateId: template.id });
	if (environmentId) search.set('env', environmentId);
	return template.kind === 'stack' ? resolve(`/(app)/swarm/stacks/new?${search}`) : resolve(`/(app)/projects/new?${search}`);
}

function reusableComposeDocument(source: string): Document {
	const document = parseDocument(source, { merge: true });
	if (document.errors.length) throw new Error(m.templates_validation_error());
	document.delete('name');
	const metadata = document.get('x-hivemind', true);
	if (isMap(metadata)) {
		metadata.delete('adopted-service');
		metadata.delete('adopted-containers');
		if (!metadata.items.length) document.delete('x-hivemind');
	}
	return document;
}

export function reusableComposeSource(source: string): string {
	return source.trim() ? reusableComposeDocument(source).toString() : source;
}

export function decodeTemplateFile(content: string): Uint8Array<ArrayBuffer> {
	return Uint8Array.from(atob(content), (character) => character.charCodeAt(0));
}

export function encodeTemplateFile(bytes: Uint8Array): string {
	let encoded = '';
	for (const byte of bytes) encoded += String.fromCharCode(byte);
	return btoa(encoded);
}

export function decodeTemplateWorkspace(bundle?: TemplateBundle) {
	const initialFiles: WorkspaceFileDraft[] = [];
	const initialContents: Record<string, string> = {};
	const initialBinaryFiles: Record<string, boolean> = {};
	const folders = new Set<string>();
	for (const file of bundle?.files ?? []) {
		const { relativePath } = file;
		const bytes = decodeTemplateFile(file.content);
		for (let parent = workspaceFileParentPath(relativePath); parent; parent = workspaceFileParentPath(parent)) {
			folders.add(parent);
		}
		try {
			const content = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
			initialContents[relativePath] = content;
			initialFiles.push({ relativePath, content });
		} catch {
			initialBinaryFiles[relativePath] = true;
			initialFiles.push({ relativePath, file: new File([bytes], workspaceFileBasename(relativePath)) });
		}
	}
	return {
		initialFiles: [...[...folders].sort().map((relativePath) => ({ relativePath, isDirectory: true })), ...initialFiles],
		initialContents,
		initialBinaryFiles
	};
}

export function composeTemplateFilePaths(contents: string[]): string[] {
	const paths = new Set<string>();
	function addFile(raw: unknown) {
		if (typeof raw !== 'string' || !raw) return;
		const parts = raw.split('/');
		if (raw.startsWith('/') || raw.includes('$') || parts.includes('..')) return;
		const path = parts.filter((part) => part && part !== '.').join('/');
		if (path) paths.add(path);
	}
	for (const content of contents) {
		if (!content.trim()) continue;
		const compose = parseDocument(content).toJS() ?? {};
		for (const resource of [...Object.values(compose.configs ?? {}), ...Object.values(compose.secrets ?? {})]) {
			if (resource && typeof resource === 'object' && 'file' in resource) addFile(resource.file);
		}
		const includes: Array<string | { path: string | string[] }> = Array.isArray(compose.include) ? compose.include : [];
		for (const include of includes) {
			const path = typeof include === 'string' ? include : include?.path;
			for (const item of [path].flat()) addFile(item);
		}
		for (const service of Object.values(compose.services ?? {})) {
			if (!service || typeof service !== 'object' || !('env_file' in service)) continue;
			for (const file of [service.env_file].flat()) {
				addFile(typeof file === 'object' && file && 'path' in file ? file.path : file);
			}
		}
	}
	return [...paths];
}
