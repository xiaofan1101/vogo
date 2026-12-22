import { downloadFileFromBlob } from '@vben/utils';

interface SignedDownloadBody {
  data?: { url?: string };
}

/**
 * 保存租户备份、数据导出这类文件的下载结果。本地文件由接口直接返回文件内容；存在对象存储里的文件，
 * 接口返回临时签名地址（JSON），在浏览器里直接打开下载：不用 XHR 跨域取文件，存储桶不需要配置 CORS。
 */
export async function saveStoredFileDownload(blob: Blob, fileName: string): Promise<void> {
  if (!blob.type.includes('application/json')) {
    downloadFileFromBlob({ fileName, source: blob });
    return;
  }
  const body = JSON.parse(await blob.text()) as SignedDownloadBody;
  const url = body.data?.url;
  if (!url) {
    throw new Error('download address is missing');
  }
  // 签名地址要求对象存储按附件下载，当前页面不会被替换。
  const link = document.createElement('a');
  link.href = url;
  link.rel = 'noopener';
  document.body.append(link);
  link.click();
  link.remove();
}
