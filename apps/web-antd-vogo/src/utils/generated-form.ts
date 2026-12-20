/** numeric(p,s) 的整数部分可能超过 JS 的安全整数，展示时只能补零，不能经 Number 转换。 */
export function decimalText(value: null | string | undefined, scale: number) {
  if (!value) return '';
  const [integer, fraction = ''] = value.split('.');
  return scale ? `${integer}.${fraction.padEnd(scale, '0')}` : integer;
}

// 按十进制有效数字和指数比较，允许 1.20、1.2e0 等等价表示。
function decimalParts(text: string) {
  const [mantissa = '', exp = '0'] = text.toLowerCase().split('e');
  const [integer = '', fraction = ''] = mantissa.replace(/^-/, '').split('.');
  const digits = (integer + fraction).replace(/^0+/, '');
  if (!digits) return '0';
  const significant = digits.replace(/0+$/, '');
  return `${significant}e${String(Number(exp) - fraction.length + digits.length - significant.length)}`;
}

export function parseJsonField(value?: string): unknown {
  if (value === undefined) return undefined;
  if (!value.trim()) return null;
  const parsed: unknown = JSON.parse(value);
  // 跳过带转义的字符串，只检查真正的数字字面量，防止 JSON.stringify 静默舍入或写入 null。
  for (const [token] of value.matchAll(/"(?:[^"\\]|\\.)*"|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g)) {
    if (token.startsWith('"')) continue;
    const n = Number(token);
    if (
      !Number.isFinite(n) ||
      (Number.isInteger(n) && !Number.isSafeInteger(n)) ||
      decimalParts(token) !== decimalParts(String(n))
    )
      throw new RangeError('JSON number cannot be represented exactly');
  }
  return parsed;
}

function isAddress(value: string) {
  if (value.includes(':')) {
    // URL 的 IPv6 解析也支持压缩写法和内嵌 IPv4 地址，仅接受裸地址。
    return /^[\da-f:.]+$/i.test(value) && URL.canParse(`http://[${value}]/`);
  }
  const parts = value.split('.');
  return (
    parts.length === 4 && parts.every((s) => /^(?:0|[1-9]\d{0,2})$/.test(s) && Number(s) <= 255)
  );
}

const formats = {
  amount: (value: string) => /^\d+(?:\.\d{1,2}0*)?$/.test(value),
  color: (value: string) => /^#[\da-f]{6}$/i.test(value),
  email: (value: string) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value),
  idCard: (value: string) => /^(?:\d{15}|\d{17}[\dx])$/i.test(value),
  ip: isAddress,
  json: (value: string) => {
    try {
      const serialized = JSON.stringify(parseJsonField(value));
      return new TextEncoder().encode(serialized).byteLength <= 100 * 1024;
    } catch {
      return false;
    }
  },
  num: (value: string) => /^[1-9]\d*$/.test(value),
  phone: (value: string) => /^1[3-9]\d{9}$/.test(value),
};

export function generatedFieldRule(role: keyof typeof formats, message: string) {
  return {
    async validator(_rule: unknown, value: unknown) {
      if (value === undefined || value === null || value === '') return;
      if ((typeof value !== 'string' && typeof value !== 'number') || !formats[role](String(value)))
        throw new Error(message);
    },
  };
}
/** 详情中的多附件签名数组和 ID 数组按下标对应，删除某张图后其余签名仍绑定原 ID。 */
export function attachmentPreviews(
  ids: string | string[] | undefined,
  urls: string | string[] | undefined,
) {
  const values = Array.isArray(urls) ? urls : [urls];
  const previews: Record<string, string> = {};
  for (const [i, id] of (Array.isArray(ids) ? ids : [ids]).entries()) {
    const url = values[i];
    if (id && url) previews[id] = url;
  }
  return previews;
}
