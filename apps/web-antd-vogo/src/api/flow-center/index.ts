import { requestClient } from '#/api/request';
export interface FlowField {
  key: string;
  label: string;
  type: 'boolean' | 'datetime' | 'integer' | 'select' | 'text' | 'textarea';
  required: boolean;
  options?: string[];
}
export interface FlowStep {
  key: string;
  name: string;
  kind: 'approval' | 'cc';
  mode: 'all' | 'any';
  assigneeType: 'initiator' | 'roles' | 'users';
  userIds: string[];
  roleIds: string[];
  dueHours: number;
  condition?: { field: string; operator: string; value: string };
}
export interface FlowConfig {
  fields: FlowField[];
  steps: FlowStep[];
}
export interface FlowDefinition {
  id: string;
  code: string;
  name: string;
  category: string;
  description: string;
  enabled: boolean;
  revision: number;
  publishedVersionId: string;
  updatedAt: string;
  config: FlowConfig;
  roleIds: string[];
}
export interface FlowVersion {
  id: string;
  version: number;
  name: string;
  config: FlowConfig;
  createdAt: string;
}
export interface FlowInstance {
  id: string;
  definitionId: string;
  version: number;
  flowName: string;
  number: string;
  title: string;
  initiatorId: string;
  initiatorName: string;
  deptId: string;
  businessKey: string;
  priority: string;
  status: string;
  stepIndex: number;
  round: number;
  revision: number;
  createdAt: string;
  endedAt: string;
  overdue: boolean;
}
export interface FlowTask {
  id: string;
  stepIndex: number;
  stepName: string;
  round: number;
  assigneeId: string;
  assigneeName: string;
  originalUserId: string;
  kind: string;
  status: string;
  dueAt: string;
  completedAt: string;
}
export interface FlowEvent {
  id: string;
  actorName: string;
  action: string;
  comment: string;
  createdAt: string;
}
export interface FlowDetail {
  instance: FlowInstance;
  config: FlowConfig;
  formData: Record<string, any>;
  tasks: FlowTask[];
  events: FlowEvent[];
  pendingTasks: FlowTask[];
  taskTotal: number;
  eventTotal: number;
  canManage: boolean;
}
export interface FlowRuntime {
  enabled: boolean;
  maxActive: number;
  defaultDueHours: number;
  reminderMinutes: number;
  historyDays: number;
  timeoutEnabled: boolean;
  revision: number;
}
export interface FlowDelegation {
  delegateId: string;
  startsAt: string;
  endsAt: string;
  enabled: boolean;
  revision: number;
}
export interface FlowOption {
  id: string;
  name: string;
}
export interface FlowIssue {
  id: string;
  name: string;
  kind: string;
  message: string;
}
export type FlowQuery = Record<string, boolean | number | string | undefined>;
const base = '/admin/flow-center';
export const getFlowDefinitionsApi = (params: FlowQuery) =>
  requestClient.get<{ items: FlowDefinition[]; total: number }>(`${base}/definitions`, { params });
export const getFlowDefinitionApi = (id: string, launch = false) =>
  requestClient.get<{ definition: FlowDefinition; versions: FlowVersion[] }>(
    `${base}/definitions/detail`,
    { params: { id, launch } },
  );
export const saveFlowDefinitionApi = (data: Partial<FlowDefinition>) =>
  requestClient.post<{ id: string }>(`${base}/definitions/save`, data);
export const publishFlowDefinitionApi = (id: string, revision: number) =>
  requestClient.post(`${base}/definitions/publish`, { id, revision });
export const getFlowOptionsApi = (kind: string, keyword = '') =>
  requestClient.get<{ items: FlowOption[] }>(`${base}/options`, { params: { kind, keyword } });
export const getFlowInstancesApi = (params: FlowQuery) =>
  requestClient.get<{ items: FlowInstance[]; total: number }>(`${base}/instances`, { params });
export const getFlowDetailApi = (id: string, pages?: { eventPage: number; taskPage: number }) =>
  requestClient.get<FlowDetail>(`${base}/instances/detail`, { params: { id, ...pages } });
export const startFlowApi = (data: {
  businessKey: string;
  definitionId: string;
  formData: Record<string, any>;
  priority: string;
  requestKey: string;
  title: string;
}) => requestClient.post<{ id: string }>(`${base}/instances/start`, data);
export const actFlowApi = (data: {
  action: string;
  comment?: string;
  formData?: Record<string, any>;
  id: string;
  requestKey: string;
  revision: number;
  targetUserId?: string;
  taskId?: string;
}) => requestClient.post(`${base}/instances/action`, data);
export const getFlowRuntimeApi = () => requestClient.get<FlowRuntime>(`${base}/runtime`);
export const saveFlowRuntimeApi = (data: FlowRuntime) =>
  requestClient.post(`${base}/runtime/save`, data);
export const getFlowDelegationApi = () => requestClient.get<FlowDelegation>(`${base}/delegation`);
export const saveFlowDelegationApi = (data: FlowDelegation) =>
  requestClient.post(`${base}/delegation/save`, data);
export const getFlowHealthApi = (params: FlowQuery) =>
  requestClient.get<{ items: FlowIssue[]; total: number }>(`${base}/health`, { params });
