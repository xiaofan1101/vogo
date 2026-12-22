import { afterEach, describe, expect, it, vi } from 'vitest';

import { saveStoredFileDownload } from '../stored-file-download';

const downloadFileFromBlob = vi.hoisted(() => vi.fn());
vi.mock('@vben/utils', () => ({ downloadFileFromBlob }));

afterEach(() => {
  vi.restoreAllMocks();
  downloadFileFromBlob.mockReset();
});

describe('stored file download', () => {
  it('saves a local file returned as a blob', async () => {
    const blob = new Blob(['zip'], { type: 'application/zip' });

    await saveStoredFileDownload(blob, 'export.zip');

    expect(downloadFileFromBlob).toHaveBeenCalledWith({ fileName: 'export.zip', source: blob });
  });

  // 对象存储里的文件：接口返回临时签名地址，在浏览器里直接打开下载，不用 XHR 跨域取文件（不需要存储桶配置 CORS）。
  it('opens the signed URL of a file kept in object storage', async () => {
    const clicked: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      clicked.push(this.href);
    });
    const body = {
      code: 0,
      data: { fileName: 'export.zip', url: 'https://oss.example.com/a.zip?sig=1' },
    };

    await saveStoredFileDownload(
      new Blob([JSON.stringify(body)], { type: 'application/json; charset=utf-8' }),
      'export.zip',
    );

    expect(clicked).toEqual(['https://oss.example.com/a.zip?sig=1']);
    expect(downloadFileFromBlob).not.toHaveBeenCalled();
  });

  it('rejects a JSON response without a download address', async () => {
    await expect(
      saveStoredFileDownload(
        new Blob([JSON.stringify({ code: 0, data: {} })], { type: 'application/json' }),
        'export.zip',
      ),
    ).rejects.toThrow('download address is missing');
    expect(downloadFileFromBlob).not.toHaveBeenCalled();
  });
});
