import { describe, expect, it, vi } from 'vitest';

import { storageDriverLabel } from '#/utils/code-labels';

import { STORAGE_DRIVERS, storageDriverGuide } from '../storage-drivers';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

describe('storage drivers', () => {
  it('offers Tencent Cloud COS and UCloud US3 after the existing drivers', () => {
    expect(STORAGE_DRIVERS).toEqual(['local', 's3', 'minio', 'oss', 'cos', 'us3']);
  });

  // 云厂商的对象存储带厂商名，便于辨认；其余显示编码大写。
  it('labels cloud vendor storage with the vendor name', () => {
    expect(storageDriverLabel('cos')).toBe('system.texts.storageDriverCos');
    expect(storageDriverLabel('us3')).toBe('system.texts.storageDriverUs3');
    expect(storageDriverLabel('oss')).toBe('system.texts.storageDriverOss');
    expect(storageDriverLabel('minio')).toBe('MINIO');
    expect(storageDriverLabel('local')).toBe('LOCAL');
  });

  // COS、OSS 必须填地域（签名要用桶所在的地域）；S3、US3 给出地址的示例；MinIO 沿用通用占位。
  it('guides how to fill in each object storage', () => {
    expect(storageDriverGuide('cos')).toMatchObject({
      bucketHint: 'system.texts.cosBucketHint',
      endpointPlaceholder: 'https://cos.ap-guangzhou.myqcloud.com',
      regionPlaceholder: 'ap-guangzhou',
      regionRequired: true,
    });
    expect(storageDriverGuide('us3')).toMatchObject({
      endpointHint: 'system.texts.us3EndpointHint',
      endpointPlaceholder: 'https://s3-cn-bj.ufileos.com',
      regionRequired: false,
    });
    // OSS 的 SDK 用 V4 签名，必须填地域。
    expect(storageDriverGuide('oss')).toMatchObject({
      regionHint: 'system.texts.ossRegionHint',
      regionPlaceholder: 'cn-hangzhou',
      regionRequired: true,
    });
    expect(storageDriverGuide('s3')).toMatchObject({
      endpointHint: 'system.texts.s3EndpointHint',
      regionRequired: false,
    });
    expect(storageDriverGuide('minio')).toEqual({
      endpointPlaceholder: 'https://',
      regionPlaceholder: 'us-east-1',
      regionRequired: false,
    });
  });
});
