import { describe, expect, it } from 'vitest';

import { officialKmsEndpoints } from '../options';

describe('official KMS endpoints', () => {
  it('builds the regional addresses of each provider', () => {
    expect(officialKmsEndpoints('alibaba', 'cn-hangzhou', '')).toEqual([
      'https://kms.cn-hangzhou.aliyuncs.com',
      'https://kms-vpc.cn-hangzhou.aliyuncs.com',
    ]);
    expect(officialKmsEndpoints('huawei', 'cn-north-4', '')).toEqual([
      'https://kms.cn-north-4.myhuaweicloud.com',
    ]);
    expect(officialKmsEndpoints('tencent', 'ap-guangzhou', '')).toEqual([
      'https://kms.tencentcloudapi.com',
      'https://kms.ap-guangzhou.tencentcloudapi.com',
      'https://kms.internal.tencentcloudapi.com',
    ]);
  });

  it('takes the AWS region from the ARN and adds FIPS only where AWS offers it', () => {
    expect(officialKmsEndpoints('aws', '', 'arn:aws:kms:us-east-1:123456789012:key/k1')).toEqual([
      'https://kms.us-east-1.amazonaws.com',
      'https://kms-fips.us-east-1.amazonaws.com',
    ]);
    expect(officialKmsEndpoints('aws', 'eu-west-1', 'alias/vogo')).toEqual([
      'https://kms.eu-west-1.amazonaws.com',
    ]);
    expect(officialKmsEndpoints('aws', 'cn-north-1', 'alias/vogo')).toEqual([
      'https://kms.cn-north-1.amazonaws.com.cn',
    ]);
  });

  it('takes the Google Cloud location from the key resource name', () => {
    expect(
      officialKmsEndpoints('gcp', '', 'projects/p/locations/us-east1/keyRings/r/cryptoKeys/k'),
    ).toEqual(['https://cloudkms.googleapis.com', 'https://us-east1-cloudkms.googleapis.com']);
    expect(
      officialKmsEndpoints('gcp', '', 'projects/p/locations/global/keyRings/r/cryptoKeys/k'),
    ).toEqual(['https://cloudkms.googleapis.com']);
  });

  it('lists nothing for Azure or before a region is filled in', () => {
    expect(officialKmsEndpoints('azure', 'https://vogo.vault.azure.net', 'k')).toEqual([]);
    expect(officialKmsEndpoints('alibaba', '', '')).toEqual([]);
  });
});
