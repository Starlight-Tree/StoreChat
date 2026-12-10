// 画面のサーバーが、大きすぎる本文をためこまないこと。
import http from "node:http";
import { expect, test } from "@playwright/test";

test("T-96: 大きすぎる本文は、送り終わるのを待たずに断る", async ({ baseURL }) => {
  const status = await new Promise<number | undefined>((resolve, reject) => {
    const request = http.request(new URL("/api/login", baseURL), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    request.setTimeout(5_000, () => request.destroy(new Error("本文の終わりを待っていて、返事がない")));
    request.on("response", (response) => {
      resolve(response.statusCode);
      request.destroy();
    });
    request.on("error", reject);
    request.write("x".repeat(64 * 1024)); // 終わり（end）は送らない
  });
  expect(status).toBe(400);
});
