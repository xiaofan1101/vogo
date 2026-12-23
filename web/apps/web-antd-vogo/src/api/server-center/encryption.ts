import type { ServerCenterApi } from '#/api/server-center';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace EncryptionApi {
  /** 主密钥来源：外部 KMS 或服务器上的本地主密钥文件 */
  export type Mode = 'kms' | 'local';
  /** KMS 服务商 */
  export type Provider = 'alibaba' | 'aws' | 'azure' | 'gcp' | 'huawei' | 'tencent';
  /** 重新加密任务状态 */
  export type RewrapState = 'failed' | 'finished' | 'running';

  /** 一把主密钥：本地模式只有指纹；KMS 是服务商、区域、密钥编号（访问凭据走云服务器角色，不在这里） */
  export interface MasterKey {
    mode: Mode;
    provider: string;
    /** 区域；Azure 是 Key Vault 地址 */
    region: string;
    keyId: string;
    /** 密钥版本，只有 Azure 用 */
    keyVersion: string;
    /** 专属或内网 KMS 地址，可为空 */
    endpoint: string;
    fingerprint: string;
    /** 这把主密钥在密文里的标识 */
    ref: string;
    /** 加入时间，UTC RFC3339，可能为空 */
    addedAt: string;
    /** 换下时间，UTC RFC3339；当前主密钥为空 */
    retiredAt: string;
  }

  /** 数据密钥复用和解密缓存的设置 */
  export interface Settings {
    reuseSeconds: number;
    maxUses: number;
    cacheInitialSeconds: number;
    cacheExtendSeconds: number;
    cacheMaxAgeSeconds: number;
    cacheMaxEntries: number;
  }

  /** 一把本地主密钥在在线 Server 节点上的持有情况；缺的在「Server中心 → Server节点」同步 */
  export interface LocalKeyHolding extends ServerCenterApi.MasterKey {
    /** 持有它的在线节点数 */
    held: number;
    /** 缺它的在线节点：节点名加节点号 */
    missingNodes: string[];
  }

  /** 最近一次重新加密任务 */
  export interface Rewrap {
    state: RewrapState;
    startedAt: string;
    /** 结束时间；运行中为空 */
    finishedAt: string;
    startedBy: string;
    /** 登记的加密字段总数 */
    fields: number;
    /** 已扫描完的字段数 */
    done: number;
    rows: number;
    rewrapped: number;
    failed: number;
    /** 最近一次出错原因；没有为空 */
    lastError: string;
    /** 各主密钥（按 ref）还剩的密文数 */
    remaining: Record<string, number>;
  }

  /** 处理本次请求的节点持有的一把本地主密钥 */
  export interface LocalKey {
    fingerprint: string;
    /** 生成时间，UTC RFC3339：取文件名里的生成时间和文件修改时间中较早的一个 */
    generatedAt: string;
  }

  /** 签名密钥状态：未配置主密钥、可用、解不开（原主密钥丢失或本节点缺少主密钥文件） */
  export type SigningKeyState = 'missing' | 'ok' | 'unreadable';

  export interface NodeProbe {
    name: string;
    nodeId: number;
    probedAt: string;
    probeCheck: '' | 'config' | 'signing' | 'unwrap' | 'wrap';
    probeReason:
      | ''
      | 'config_unreadable'
      | 'fingerprint_mismatch'
      | 'key_file_missing'
      | 'kms_denied'
      | 'kms_error'
      | 'kms_timeout'
      | 'signing_mismatch'
      | 'signing_unreadable';
    probeStatus: 'expired' | 'fail' | 'ok' | 'pending' | 'unconfigured';
  }

  export interface Status extends Settings {
    configured: boolean;
    signingKeyState: SigningKeyState;
    current: MasterKey | null;
    history: MasterKey[];
    /** 各在线节点最近一次上报的探测结果 */
    nodeProbes: NodeProbe[];
    /** 在线 Server 节点数 */
    onlineNodes: number;
    /** 当前、历史、后台生成过的和节点上有但没登记的本地主密钥的持有情况 */
    masterKeys: LocalKeyHolding[];
    /** 处理本次请求的节点持有的本地主密钥 */
    localKeys: LocalKey[];
    /** 处理本次请求的节点的本地主密钥目录（绝对路径） */
    localKeyDir: string;
    /** 没跑过为 null */
    rewrap: null | Rewrap;
  }

  /** 敏感操作的二次确认：当前账号密码，开启了二次验证时再填动态码 */
  export interface Verification {
    password: string;
    code: string;
  }

  export interface SaveParams extends Settings, Verification {
    /** 只在签名密钥解不开、确认原主密钥找不回来时为 true：生成新的签名密钥 */
    resetSigningKey: boolean;
    mode: Mode;
    provider: string;
    region: string;
    keyId: string;
    keyVersion: string;
    endpoint: string;
    fingerprint: string;
  }

  /** 生成的本地主密钥：已写进处理本次请求的 Server 节点的主密钥目录，主密钥内容不返回 */
  export interface GeneratedKey {
    fingerprint: string;
    /** 主密钥文件名：指纹加生成时间（UTC），例如 3125dc1777fc320b-20261207T002159Z.key */
    fileName: string;
    /** 处理本次请求的节点的本地主密钥目录（绝对路径） */
    dir: string;
  }

  export interface RemoveHistoryParams extends Verification {
    ref: string;
  }
}

/** 加密主密钥状态、各本地主密钥在 Server 节点上的持有情况和最近一次重新加密任务 */
export async function getEncryptionStatusApi() {
  return requestClient.get<EncryptionApi.Status>('/admin/server-center/encryption/status');
}

/** 保存加密主密钥和数值设置 */
export async function updateEncryptionApi(data: EncryptionApi.SaveParams) {
  return requestClient.post('/admin/server-center/encryption/update', data, {
    timeout: EXTERNAL_REQUEST_TIMEOUT,
  });
}

/** 生成一把本地主密钥：写进处理本次请求的 Server 节点，别的节点在「Server中心 → Server节点」同步 */
export async function generateLocalMasterKeyApi() {
  return requestClient.post<EncryptionApi.GeneratedKey>(
    '/admin/server-center/encryption/local-key',
  );
}

/** 启动重新加密：把全部密文改用当前主密钥，并统计各主密钥还剩多少密文 */
export async function startEncryptionRewrapApi() {
  return requestClient.post('/admin/server-center/encryption/rewrap');
}

/** 删除历史主密钥 */
export async function removeEncryptionHistoryApi(data: EncryptionApi.RemoveHistoryParams) {
  return requestClient.post('/admin/server-center/encryption/history-remove', data);
}
