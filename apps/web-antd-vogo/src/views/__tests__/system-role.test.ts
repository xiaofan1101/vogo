import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), "utf8");
}

describe("system role data scope", () => {
  it("exposes department data scope in role edit form", () => {
    const apiSource = readSource("../../api/system/role.ts");
    const editSource = readSource("../system/role/edit.vue");

    expect(apiSource).toContain("dataScope?: number");
    expect(editSource).toContain("dataScope");
    expect(editSource).toContain("数据范围");
    expect(editSource).toContain("本部门及子部门");
    expect(editSource).toContain("仅本人");
    expect(editSource).toContain("可见部门");
    expect(editSource).toContain("可额外查看所选部门及其子部门的数据");
    expect(apiSource).toContain("deptIds?: string[]");
  });

  it("exposes extra department grants in user edit form", () => {
    const apiSource = readSource("../../api/system/user.ts");
    const editSource = readSource("../system/user/edit.vue");

    expect(apiSource).toContain("deptScopeIds?: string[]");
    expect(editSource).toContain("deptScopeIds");
    expect(editSource).toContain("可见部门");
    expect(editSource).toContain("可额外查看所选部门及其子部门的数据");
  });
});
