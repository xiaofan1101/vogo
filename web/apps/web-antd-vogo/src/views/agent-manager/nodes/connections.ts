import type { AgentManagerApi } from '#/api/agent-manager';

/** 每个 Agent 固定建立的 WebSocket 通道；掉了的通道也要列出来，不能只数连着的。 */
const AGENT_CHANNELS: readonly AgentManagerApi.ChannelType[] = [
  'control',
  'task',
  'report',
  'log',
  'config',
  'diagnostic',
];

export interface AgentChannelRow extends AgentManagerApi.ChannelConnection {
  /** 行标识：同一条通道可能同时出现在两个 Server 节点上。 */
  key: string;
  serverNode?: string;
}

/** 一个 Agent 在全部 Server 节点上的连接情况。 */
export interface AgentConnectionSummary {
  certificateFingerprint?: string;
  /** 每条通道至少一行，没连上的也有；同一条通道在两个节点上各有一条（旧连接还没超时）时两行都在，新的在前。 */
  channels: AgentChannelRow[];
  /** 连着的通道数，同一条通道只算一次。 */
  connected: number;
  protocolVersion: string;
  serverNodes: string[];
  total: number;
}

function connectedTime(channel: AgentManagerApi.ChannelConnection): number {
  return channel.connectedAt ? Date.parse(channel.connectedAt) : 0;
}

function summarize(rows: AgentManagerApi.AgentConnection[]): AgentConnectionSummary {
  const live = rows.flatMap((row) =>
    row.channels.map((channel) => ({
      ...channel,
      key: `${channel.channel}:${row.serverNode}`,
      serverNode: row.serverNode,
    })),
  );
  const channels = AGENT_CHANNELS.flatMap((channel): AgentChannelRow[] => {
    const found = live
      .filter((item) => item.channel === channel)
      .toSorted((a, b) => connectedTime(b) - connectedTime(a));
    return found.length > 0 ? found : [{ channel, connected: false, key: channel }];
  });
  return {
    certificateFingerprint: rows[0]?.certificateFingerprint,
    channels,
    connected: new Set(channels.filter((item) => item.connected).map((item) => item.channel)).size,
    protocolVersion: rows[0]?.protocolVersion ?? '',
    serverNodes: [...new Set(rows.map((row) => row.serverNode).filter(Boolean))],
    total: AGENT_CHANNELS.length,
  };
}

/**
 * 按 Agent 节点编号合并连接清单。后端每个「Agent + Server 节点」一行：多个 Server 节点时，
 * 一个 Agent 的几条通道常常分在不同节点上，只取其中一行会漏掉其他节点上的通道。
 */
export function summarizeConnections(
  items: AgentManagerApi.AgentConnection[],
): Map<string, AgentConnectionSummary> {
  const grouped = new Map<string, AgentManagerApi.AgentConnection[]>();
  for (const item of items) {
    grouped.set(item.nodeId, [...(grouped.get(item.nodeId) ?? []), item]);
  }
  return new Map([...grouped].map(([nodeId, rows]) => [nodeId, summarize(rows)]));
}
