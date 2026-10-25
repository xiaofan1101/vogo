import { requestClient } from '#/api/request';

export namespace StorageConfigApi {
  export type Driver = 'local' | 'minio' | 'oss' | 's3';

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
}

/** 获取存储配置列表 */
export async function getStorageConfigListApi() {
  return requestClient.get<{ items: StorageConfigApi.Item[] }>('/admin/storage-config/list');
}

/** 新建或修改存储配置 */
export async function editStorageConfigApi(data: StorageConfigApi.EditParams) {
  return requestClient.post<{ id: string }>('/admin/storage-config/edit', data);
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
  return requestClient.post('/admin/storage-config/test', { id });
}
