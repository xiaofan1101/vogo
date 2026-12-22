/**
 * plugins 是浏览器包（tsconfig 无 node 类型），服务端清洗样例测试只用到下面几项，
 * 只声明这个最小子集，不为测试给整个包引入 @types/node。
 */
declare module 'node:fs' {
  export function readFileSync(path: string, encoding: 'utf8'): string;
  export function writeFileSync(path: string, data: string): void;
}

declare const process: { env: Record<string, string | undefined> };

interface ImportMeta {
  /** 测试运行时由 vitest 提供的真实文件系统目录（node 20.11+）。 */
  dirname: string;
}
