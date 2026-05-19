import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), "utf8");
}

describe("member info", () => {
  it("shows member register time and register ip", () => {
    const apiSource = readSource("../../api/member/member.ts");
    const viewSource = readSource("../member/list/index.vue");

    expect(apiSource).toContain("registerAt: string");
    expect(apiSource).toContain("registerIp: string");
    expect(viewSource).toContain('dataIndex: "registerAt"');
    expect(viewSource).toContain('dataIndex: "registerIp"');
    expect(viewSource).toContain("注册时间");
    expect(viewSource).toContain("注册IP");
  });
});
