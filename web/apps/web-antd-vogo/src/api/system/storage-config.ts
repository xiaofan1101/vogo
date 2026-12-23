import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { EXTERNAL_REQUEST_TIMEOUT } from '#/api/external-request';
import { requestClient } from '#/api/request';

export namespace StorageConfigApi {
  export type Driver = 'cos' | 'local' | 'minio' | 'oss' | 's3' | 'us3';

  /** 平台存储配置；不返回 SecretKey，hasSecret 表示是否已保存。 */
  export interface Item {
    id: string;
    name: string;
    driver: Driver;
    localPath: string;
    endpoint: string;
    bucket: string;
    region: string;
    publicBaseUrl: string;
    accessKey: string;
    hasSecret: boolean;
    isDefault: boolean;
    status: number;
    /** 已有附件使用，只能停用，不能删除或修改存储位置。 */
    inUse: boolean;
    remark: string;
    updatedAt: string;
  }

  /** secretKey 留空时保留已保存的密钥。 */
  export interface EditParams {
    id?: string;
    name: string;
    driver: Driver;
    localPath: string;
    endpoint: string;
    bucket: string;
    region: string;
    publicBaseUrl: string;
    accessKey: string;
    secretKey: string;
    status: number;
    remark: string;
  }

  /** 一个配置在全部租户下保存的文件数与大小，含回收站里的文件。 */
  export interface Usage {
    configId: string;
    fileCount: number;
    totalSize: number;
  }

  /** 一次存储迁移的进度；源对象保留，lastError 是最近一个失败文件的原因。 */
  export interface Migration {
    id: string;
    sourceConfigId: string;
    targetConfigId: string;
    /** stopped：管理员停止或目标存储不可用而停止，lastError 说明原因 */
    status: 'done' | 'running' | 'stopped';
    totalCount: number;
    migratedCount: number;
    failedCount: number;
    lastError: string;
    createdAt: string;
    finishedAt: string;
  }
}

/** 获取存储配置列表 */
export async function getStorageConfigListApi() {
  return requestClient.get<{ items: StorageConfigApi.Item[] }>('/admin/storage-config/list');
}

/** 新增存储配置 */
export async function createStorageConfigApi(data: CreatePayload<StorageConfigApi.EditParams>) {
  return requestClient.post<{ id: string }>('/admin/storage-config/create', data);
}

/** 修改存储配置 */
export async function updateStorageConfigApi(data: UpdatePayload<StorageConfigApi.EditParams>) {
  return requestClient.post<{ id: string }>('/admin/storage-config/update', data);
}

/** 设为新上传使用的默认配置 */
export async function setDefaultStorageConfigApi(id: string) {
  return requestClient.post('/admin/storage-config/default', { id });
}

/** 删除从未被附件使用的配置 */
export async function deleteStorageConfigApi(id: string) {
  return requestClient.post('/admin/storage-config/delete', { id });
}

/** 写入并删除探测文件，检查存储是否可用 */
export async function testStorageConfigApi(id: string) {
  return requestClient.post(
    '/admin/storage-config/test',
    { id },
    { timeout: EXTERNAL_REQUEST_TIMEOUT },
  );
}

/** 按存储配置统计文件 */
export async function getStorageConfigUsageApi() {
  return requestClient.get<{ items: StorageConfigApi.Usage[] }>('/admin/storage-config/usage');
}

/** 把源配置下的全部文件迁到目标配置，由后台分批复制 */
export async function migrateStorageConfigApi(sourceId: string, targetId: string) {
  return requestClient.post<{ id: string }>('/admin/storage-config/migrate', {
    sourceId,
    targetId,
  });
}

/** 最近的存储迁移及进度 */
export async function getStorageMigrationsApi() {
  return requestClient.get<{ items: StorageConfigApi.Migration[] }>(
    '/admin/storage-config/migrations',
  );
}

/** 停止进行中的存储迁移；已迁移的文件保持在目标存储 */
export async function stopStorageMigrationApi(id: string) {
  return requestClient.post('/admin/storage-config/migrations/stop', { id });
}
