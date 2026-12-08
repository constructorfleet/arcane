import { swarmService } from '#lib/services/swarm-service.js';

import { listClusterResources } from './cluster-overview';

export function clusterNodesQuery(managerId: string | undefined, revision: number) {
	return {
		queryKey: ['swarm', managerId, 'cluster-overview-nodes', revision],
		queryFn: () => listClusterResources((request) => swarmService.getNodes(request, managerId!), 'hostname'),
		enabled: !!managerId
	};
}
