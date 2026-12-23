import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace LogForwardApi {
  /** 外发目标类型 */
  export type Kind = 'elasticsearch' | 'http' | 'kafka' | 'splunk';
  /** 日志种类；runtime（服务运行日志）只限平台目标 */
  export type LogType =
    | 'admin_login'
    | 'cron'
    | 'job'
    | 'member_login'
    | 'operation'
    | 'runtime'
    | 'sms';
  /** 租户范围：租户目标固定为 own；平台目标为 platform、all、include、exclude */
  export type TenantScope = 'all' | 'exclude' | 'include' | 'own' | 'platform';
  export type SaslMechanism = '' | 'PLAIN' | 'SCRAM-SHA-256' | 'SCRAM-SHA-512';
  export type AuthMode = '' | 'apikey' | 'basic' | 'none';
  /** 给租户管理员发通知的事件：开始外发、停用、删除 */
  export type NoticeKind = 'deleted' | 'disabled' | 'started';

  /** 连接设置（不含密钥），各类型只用到其中一部分 */
  export interface Settings {
    brokers: string[];
    topic: string;
    saslMechanism: SaslMechanism;
    tls: boolean;
    username: string;
    url: string;
    index: string;
    authMode: AuthMode;
    sourceType: string;
    headerName: string;
  }

  /** 外发目标；时间均为 UTC RFC3339，空字符串表示没有 */
  export interface Target {
    id: string;
    name: string;
    kind: Kind;
    enabled: boolean;
    logTypes: LogType[];
    tenantScope: TenantScope;
    scopeTenantIds: string[];
    includeBodies: boolean;
    settings: Settings;
    /** 已保存密钥（密码、令牌等），不返回明文 */
    secretSet: boolean;
    revision: number;
    effectiveFrom: string;
    lastSuccessAt: string;
    /** 最近一次失败原因，已按界面语言翻译 */
    lastError: string;
    lastErrorAt: string;
    /** 各节点无法补发而丢弃的服务运行日志行数 */
    runtimeDropped: number;
    createdAt: string;
    updatedAt: string;
  }

  export interface SaveParams {
    id?: string;
    name: string;
    kind: Kind;
    enabled: boolean;
    logTypes: LogType[];
    tenantScope: TenantScope;
    scopeTenantIds: string[];
    includeBodies: boolean;
    settings: Settings;
    secret: string;
    /** 修改时密钥留空并沿用已保存的密钥 */
    keepSecret: boolean;
  }

  export interface ResendParams {
    id: string;
    /** 开始时间，RFC3339（带时区偏移），不能晚于现在 */
    from: string;
    /** 为空表示该目标的全部日志种类 */
    logTypes: LogType[];
  }

  export interface BacklogItem {
    tenantId: string;
    logType: LogType;
    count: number;
    /** 超过统计上限，实际条数更多 */
    capped: boolean;
  }

  export interface NoticeItem {
    tenantId: string;
    username: string;
    kind: NoticeKind;
    sentAt: string;
  }
}

/** 外发目标列表：平台租户看到平台目标，其他租户看到本租户的目标 */
export async function getLogForwardListApi() {
  return requestClient.get<{ items: LogForwardApi.Target[] }>('/admin/log-forward/list');
}

/** 新增外发目标 */
export async function createLogForwardApi(data: CreatePayload<LogForwardApi.SaveParams>) {
  return requestClient.post<{ id: string }>('/admin/log-forward/create', data);
}

/** 修改外发目标 */
export async function updateLogForwardApi(data: UpdatePayload<LogForwardApi.SaveParams>) {
  return requestClient.post<{ id: string }>('/admin/log-forward/update', data);
}

/** 启用或停用外发目标 */
export async function setLogForwardStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post('/admin/log-forward/status', { enabled, ids });
}

/** 删除外发目标 */
export async function deleteLogForwardApi(id: string) {
  return requestClient.post('/admin/log-forward/delete', { id });
}

/** 用保存的配置发一条测试日志 */
export async function testLogForwardApi(id: string) {
  return requestClient.post(
    '/admin/log-forward/test',
    { id },
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

/** 从指定时间重新发送 */
export async function resendLogForwardApi(data: LogForwardApi.ResendParams) {
  return requestClient.post('/admin/log-forward/resend', data);
}

/** 外发目标还没发出的日志条数 */
export async function getLogForwardBacklogApi(id: string) {
  return requestClient.get<{ items: LogForwardApi.BacklogItem[] }>('/admin/log-forward/backlog', {
    params: { id },
  });
}

/** 平台目标给各租户管理员发过的通知 */
export async function getLogForwardNoticesApi(id: string) {
  return requestClient.get<{ items: LogForwardApi.NoticeItem[] }>('/admin/log-forward/notices', {
    params: { id },
  });
}
