import { describe, expect, it } from "vitest";

import { resolveResponseErrorMessage } from "./request";

describe("resolveResponseErrorMessage", () => {
  it("does not show success for a 404 response body", () => {
    const message = resolveResponseErrorMessage("Request failed with status code 404", {
      response: {
        data: {
          code: 0,
          data: null,
          message: "success",
        },
        status: 404,
        statusText: "Not Found",
      },
    });

    expect(message).toBe("接口不存在或请求方法错误");
  });

  it("keeps business error messages for non-404 responses", () => {
    const message = resolveResponseErrorMessage("Request failed", {
      response: {
        data: {
          code: 30_003,
          message: "密码错误",
        },
        status: 400,
        statusText: "Bad Request",
      },
    });

    expect(message).toBe("密码错误");
  });

  it("keeps message from plain backend error body", () => {
    const message = resolveResponseErrorMessage("内部服务器错误，请稍后再试。", {
      code: 10_002,
      data: null,
      message: "Token 已过期或无效",
    });

    expect(message).toBe("Token 已过期或无效");
  });
});
