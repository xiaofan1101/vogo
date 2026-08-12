function parseJsonConfigValue(value: string) {
  if (!value.trim()) {
    throw new SyntaxError('JSON 内容不能为空');
  }
  return JSON.parse(value) as unknown;
}

export function formatJsonConfigValue(value: string) {
  return JSON.stringify(parseJsonConfigValue(value), null, 2);
}

export function validateJsonConfigValue(value: string) {
  if (!value.trim()) {
    return 'JSON 内容不能为空';
  }

  try {
    parseJsonConfigValue(value);
    return undefined;
  } catch (error) {
    const detail = error instanceof Error ? error.message : '无法解析 JSON 内容';
    return `JSON 格式错误：${detail}`;
  }
}
