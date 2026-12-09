import type { Project } from '#lib/types/project.js';

export function projectContainerCounts(project: Project): { text: string; tone: string } | undefined {
	if (!project.runtimeServices) return undefined;
	const containers = project.runtimeServices.filter((service) => service.containerId);
	const running = containers.filter((service) => service.status.toLowerCase() === 'running').length;
	const tone = containers.length
		? running === containers.length
			? 'text-success'
			: 'text-destructive'
		: 'text-muted-foreground';
	return { text: `${running} / ${containers.length}`, tone };
}
