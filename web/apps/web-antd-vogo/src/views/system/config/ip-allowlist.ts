/**
 * 后台登录 IP 白名单的逐条编辑。配置值是多行文本，每行「IP 或网段 # 备注」；
 * 这里的拆分、校验与服务端 ipallowlist.Parse 一致，页面上能先把错误标出来。
 */

/** 与服务端 ipallowlist.MaxEntries、MaxNoteLength 一致。 */
export const MAX_ALLOWLIST_ENTRIES = 200;
export const MAX_ALLOWLIST_NOTE_LENGTH = 50;

export interface AllowlistEntry {
  address: string;
  note: string;
}

export interface AllowlistEntryError {
  code: 'duplicate' | 'invalidAddress' | 'missingAddress' | 'noteTooLong';
  /** duplicate 时，与之重复的那一条的序号（从 1 数）。 */
  line?: number;
}

interface Prefix {
  version: 4 | 6;
  /** 去掉主机位后的网络地址。 */
  network: bigint;
  length: number;
}

const IPV4_PATTERN =
  /^(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;
const IPV6_CHARACTERS = /^[\da-f:.]+$/i;
const PREFIX_LENGTH_PATTERN = /^\d{1,3}$/;
// ::ffff:0:0/96 是 IPv4 映射的 IPv6 地址，服务端按 IPv4 比较。
// 这里的前缀是 16 位全 1（::ffff），IPv4 部分是低 32 位。
const IPV4_MAPPED_PREFIX = (1n << 16n) - 1n;
const IPV4_BITS_MASK = (1n << 32n) - 1n;

/** 按 Unicode 码点计数（一个 emoji 或汉字算一个字符）。 */
function codePointLength(text: string): number {
  return text.match(/./gsu)?.length ?? 0;
}

function isBlank(entry: AllowlistEntry) {
  return !entry.address.trim() && !entry.note.trim();
}

/** 配置值拆成逐条：每行在第一个 # 处分成地址和备注，空行跳过。 */
export function parseAllowlist(text: string): AllowlistEntry[] {
  return text
    .split('\n')
    .map((line) => {
      const index = line.indexOf('#');
      return index === -1
        ? { address: line.trim(), note: '' }
        : { address: line.slice(0, index).trim(), note: line.slice(index + 1).trim() };
    })
    .filter((entry) => !isBlank(entry));
}

/** 逐条拼回配置值；地址和备注都没填的行不保存。 */
export function serializeAllowlist(entries: AllowlistEntry[]): string {
  return entries
    .filter((entry) => !isBlank(entry))
    .map((entry) => {
      const address = entry.address.trim();
      const note = entry.note.trim();
      return note ? `${address} # ${note}` : address;
    })
    .join('\n');
}

function parseIPv4(text: string): bigint | undefined {
  if (!IPV4_PATTERN.test(text)) return undefined;
  return text.split('.').reduce((value, part) => (value << 8n) | BigInt(part), 0n);
}

/** IPv6 地址交给浏览器的 URL 解析器校验并规范成十六进制写法，再展开成 128 位。 */
function parseIPv6(text: string): bigint | undefined {
  if (!text.includes(':') || !IPV6_CHARACTERS.test(text)) return undefined;
  let hostname: string;
  try {
    hostname = new URL(`http://[${text}]/`).hostname.slice(1, -1);
  } catch {
    return undefined;
  }
  const [head = '', tail] = hostname.split('::');
  const headGroups = head ? head.split(':') : [];
  const tailGroups = tail ? tail.split(':') : [];
  const groups =
    tail === undefined
      ? headGroups
      : [
          ...headGroups,
          ...Array.from({ length: 8 - headGroups.length - tailGroups.length }, () => '0'),
          ...tailGroups,
        ];
  return groups.reduce((value, group) => (value << 16n) | BigInt(`0x${group}`), 0n);
}

function mask(value: bigint, length: number, total: number): bigint {
  const keep = ((1n << BigInt(length)) - 1n) << BigInt(total - length);
  return value & keep;
}

/** 解析一条 IP 或网段；单个地址按 /32 或 /128 处理，IPv4 映射的 IPv6 按 IPv4 处理，与服务端一致。 */
function parsePrefix(text: string): Prefix | undefined {
  const [addressText = '', lengthText, extra] = text.trim().split('/');
  if (extra !== undefined) return undefined;
  if (lengthText !== undefined && !PREFIX_LENGTH_PATTERN.test(lengthText)) return undefined;
  const ipv4 = parseIPv4(addressText);
  if (ipv4 !== undefined) {
    const length = lengthText === undefined ? 32 : Number(lengthText);
    return length > 32 ? undefined : { length, network: mask(ipv4, length, 32), version: 4 };
  }
  const ipv6 = parseIPv6(addressText);
  if (ipv6 === undefined) return undefined;
  const length = lengthText === undefined ? 128 : Number(lengthText);
  if (length > 128) return undefined;
  if (ipv6 >> 32n === IPV4_MAPPED_PREFIX && length >= 96) {
    const ipv4Length = length - 96;
    return { length: ipv4Length, network: mask(ipv6 & IPV4_BITS_MASK, ipv4Length, 32), version: 4 };
  }
  return { length, network: mask(ipv6, length, 128), version: 6 };
}

/** 每一条的问题；没有问题或整行没填时为 undefined。重复按去掉主机位后的网段比较。 */
export function entryErrors(entries: AllowlistEntry[]): (AllowlistEntryError | undefined)[] {
  const seen = new Map<string, number>();
  return entries.map((entry, index) => {
    if (isBlank(entry)) return undefined;
    if (!entry.address.trim()) return { code: 'missingAddress' };
    if (codePointLength(entry.note.trim()) > MAX_ALLOWLIST_NOTE_LENGTH)
      return { code: 'noteTooLong' };
    const prefix = parsePrefix(entry.address);
    if (!prefix) return { code: 'invalidAddress' };
    const key = `${prefix.version}:${prefix.network}/${prefix.length}`;
    const first = seen.get(key);
    if (first !== undefined) return { code: 'duplicate', line: first };
    seen.set(key, index + 1);
    return undefined;
  });
}

/** 名单里是否有一条（格式正确的）IP 或网段包含这个地址。 */
export function allowlistIncludes(entries: AllowlistEntry[], ip: string): boolean {
  const address = parsePrefix(ip);
  if (!address || address.length !== (address.version === 4 ? 32 : 128)) return false;
  return entries.some((entry) => {
    const prefix = parsePrefix(entry.address);
    if (!prefix || prefix.version !== address.version) return false;
    const total = prefix.version === 4 ? 32 : 128;
    return mask(address.network, prefix.length, total) === prefix.network;
  });
}
