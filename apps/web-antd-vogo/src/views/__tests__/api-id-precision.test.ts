import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

function readSource(relativePath: string) {
  return readFileSync(resolve(__dirname, relativePath), "utf8");
}

describe("admin api id precision", () => {
  it("keeps backend snowflake ids as strings in frontend contracts", () => {
    const apiFiles = [
      "../../api/cms/cms.ts",
      "../../api/data-integration/data-integration.ts",
      "../../api/member/member.ts",
      "../../api/strategy/strategy.ts",
      "../../api/strategy/security.ts",
      "../../api/monitor/online.ts",
      "../../api/platform/audit.ts",
      "../../api/platform/commerce.ts",
      "../../api/system/app.ts",
      "../../api/system/attachment.ts",
      "../../api/system/config.ts",
      "../../api/system/cron.ts",
      "../../api/system/dept.ts",
      "../../api/system/dict-data.ts",
      "../../api/system/dict-type.ts",
      "../../api/system/login-log.ts",
      "../../api/system/menu.ts",
      "../../api/system/notice.ts",
      "../../api/system/oper-log.ts",
      "../../api/system/post.ts",
      "../../api/system/role.ts",
      "../../api/system/status.ts",
      "../../api/system/user.ts",
      "../../api/tenant/tenant.ts",
      "../../../../portal/src/api.ts",
    ];

    const forbidden = [
      /\bid\??: number\b/,
      /\b[a-zA-Z]*Id\??: number\b/,
      /\bids: number\[\]/,
      /\b[a-zA-Z]*Ids\??: number\[\]/,
      /\(id: number\b/,
      /\(ids: number\[\]/,
      /\([a-zA-Z]*Id: number\b/,
    ];

    for (const file of apiFiles) {
      const source = readSource(file);
      for (const pattern of forbidden) {
        expect(source, `${file} contains ${pattern}`).not.toMatch(pattern);
      }
    }
  });
});
