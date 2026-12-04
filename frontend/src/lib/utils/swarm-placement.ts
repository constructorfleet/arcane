export type SwarmPlacement = {
	constraints?: string[];
	max_replicas_per_node?: number;
};

function record(value: unknown): Record<string, unknown> {
	return value !== null && typeof value === 'object' && !Array.isArray(value) ? (value as Record<string, unknown>) : {};
}

export function readSwarmPlacement(spec: unknown): SwarmPlacement {
	const taskTemplate = record(record(spec)['TaskTemplate']);
	const placement = record(taskTemplate['Placement']);
	const constraints: unknown = placement['Constraints'];
	const maxReplicas = placement['MaxReplicas'];
	return {
		constraints:
			Array.isArray(constraints) && constraints.length > 0
				? constraints.filter((value): value is string => typeof value === 'string')
				: undefined,
		max_replicas_per_node: typeof maxReplicas === 'number' && maxReplicas > 0 ? maxReplicas : undefined
	};
}
