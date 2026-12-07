import type { StorageConfigApi } from '#/api/system/storage-config';

import { $t } from '#/locales';

/** 平台支持的存储驱动，按存储配置页的顺序排列；附件按存储方式筛选也用它。 */
export const STORAGE_DRIVERS: StorageConfigApi.Driver[] = [
  'local',
  's3',
  'minio',
  'oss',
  'cos',
  'us3',
];

/** 云厂商的对象存储显示时带上厂商名，其余显示驱动编码的大写。 */
const VENDOR_LABEL_KEYS: Partial<Record<string, string>> = {
  cos: 'system.texts.storageDriverCos',
  oss: 'system.texts.storageDriverOss',
  us3: 'system.texts.storageDriverUs3',
};

export function storageDriverLabel(driver: string): string {
  const key = VENDOR_LABEL_KEYS[driver];
  return key ? $t(key) : driver.toUpperCase();
}

/** 对象存储表单的填写示例（Endpoint、Region 的占位）和提示；没有的驱动用通用占位。 */
export interface StorageDriverGuide {
  bucketHint?: string;
  endpointHint?: string;
  endpointPlaceholder: string;
  regionHint?: string;
  regionPlaceholder: string;
  /** 签名用的地域必须与存储桶所在地域一致，不能用默认值。 */
  regionRequired: boolean;
}

export function storageDriverGuide(driver: StorageConfigApi.Driver): StorageDriverGuide {
  switch (driver) {
    case 'cos': {
      return {
        bucketHint: $t('system.texts.cosBucketHint'),
        endpointHint: $t('system.texts.cosEndpointHint'),
        endpointPlaceholder: 'https://cos.ap-guangzhou.myqcloud.com',
        regionPlaceholder: 'ap-guangzhou',
        regionRequired: true,
      };
    }
    case 'oss': {
      return {
        endpointPlaceholder: 'https://oss-cn-hangzhou.aliyuncs.com',
        regionHint: $t('system.texts.ossRegionHint'),
        regionPlaceholder: 'cn-hangzhou',
        regionRequired: true,
      };
    }
    case 's3': {
      return {
        endpointHint: $t('system.texts.s3EndpointHint'),
        endpointPlaceholder: 'https://s3.us-east-1.amazonaws.com',
        regionPlaceholder: 'us-east-1',
        regionRequired: false,
      };
    }
    case 'us3': {
      return {
        endpointHint: $t('system.texts.us3EndpointHint'),
        endpointPlaceholder: 'https://s3-cn-bj.ufileos.com',
        regionPlaceholder: 'cn-bj',
        regionRequired: false,
      };
    }
    default: {
      return {
        endpointPlaceholder: 'https://',
        regionPlaceholder: 'us-east-1',
        regionRequired: false,
      };
    }
  }
}
