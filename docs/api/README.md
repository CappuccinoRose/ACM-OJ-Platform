# API 文档

本目录只存放由 `packages/oj-common/proto/openapi.yaml` 生成的可读文档，不保存第二份 OpenAPI 规范。

生成方式（M1 接入 CI，当前可手工执行）：

```bash
npx @redocly/cli build-docs ../../packages/oj-common/proto/openapi.yaml -o openapi.html
```

契约唯一源始终是 `packages/oj-common/proto/openapi.yaml`。
