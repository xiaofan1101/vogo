import type { DictTypeApi } from '#/api/system/dict-type';

import dayjs from 'dayjs';

import { $t } from '#/locales';

/** 读取字典导入文件；只检查是否为导出格式，字段规则由后端按编辑表单校验。 */
export function parseDictTransfer(text: string): DictTypeApi.Transfer {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error($t('system.texts.dictImportInvalidFile'));
  }
  const dictionaries = (data as null | Partial<DictTypeApi.Transfer>)?.dictionaries;
  if (!Array.isArray(dictionaries) || dictionaries.length === 0) {
    throw new Error($t('system.texts.dictImportInvalidFile'));
  }
  return {
    dictionaries: dictionaries.map((item) => ({
      ...item,
      items: Array.isArray(item?.items) ? item.items : [],
    })),
  };
}

export function dictTransferFileName(now = new Date()) {
  return `dictionaries-${dayjs(now).format('YYYYMMDD-HHmmss')}.json`;
}

export function downloadJson(fileName: string, data: unknown) {
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' }),
  );
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  link.click();
  URL.revokeObjectURL(url);
}
