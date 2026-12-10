// openapi.yaml から TypeScript の型を作る（docs/adr/0004-api-spec.md）。作り直すときは `npm run gen:api`。
import { defineConfig } from "@hey-api/openapi-ts";

export default defineConfig({
  input: "../openapi.yaml",
  output: "lib/api",
  plugins: ["@hey-api/typescript"],
});
