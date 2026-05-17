import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

const expectations = [
  {
    codes: [
      "tenant:package:edit",
      "tenant:package:delete",
      "tenant:package:status",
      "tenant:package:sync-preview",
      "tenant:package:sync",
    ],
    view: "../tenant/package/index.vue",
  },
  {
    codes: ["tenant:edit", "tenant:status", "tenant:renew"],
    view: "../tenant/list/index.vue",
  },
  {
    codes: ["tenant:edit", "tenant:status"],
    view: "../tenant/detail/index.vue",
  },
  {
    codes: [
      "tenant:commerce:order",
      "tenant:commerce:pay",
      "tenant:commerce:invoice",
      "tenant:commerce:contract",
    ],
    view: "../tenant/commerce/index.vue",
  },
  {
    codes: ["tenant:backup:export", "tenant:backup:download", "tenant:backup:restore"],
    view: "../tenant/backup/index.vue",
  },
  {
    codes: ["tenant:commerce:config"],
    view: "../tenant/payment-config/index.vue",
  },
  {
    codes: ["system:app:add", "system:app:edit", "system:app:delete", "system:app:status"],
    view: "../system/app/index.vue",
  },
];

function readView(view: string) {
  return readFileSync(fileURLToPath(new URL(view, import.meta.url)), "utf8");
}

describe("saas mutation button permissions", () => {
  for (const item of expectations) {
    it(`${item.view} declares required access codes`, () => {
      const source = readView(item.view);

      for (const code of item.codes) {
        expect(source).toContain(`v-access:code="'${code}'"`);
      }
    });
  }
});
