import { requestClient } from '#/api/request';

export namespace AgentManagerApi {
  export type ChannelType = 'control' | 'log' | 'report' | 'task';

  export interface ChannelConnection {
    channel: ChannelType;
    connected: boolean;
    connectedAt?: string;
    lastSeenAt?: string;
    remoteAddress?: string;
  }

  export interface AgentConnection {
    agentId: string;
    agentType: string;
    certificateFingerprint?: string;
    channels: ChannelConnection[];
    executorGroup?: string;
    protocolVersion: string;
    serverNode: string;
  }

  export interface ConnectionListResult {
    items: AgentConnection[];
  }
}

export async function getAgentConnectionsApi() {
  return requestClient.get<AgentManagerApi.ConnectionListResult>(
    '/admin/agent-manager/connections',
  );
}
