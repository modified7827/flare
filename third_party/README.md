# third_party — 收编的第三方源码

本目录存放从上游作者 soulteary 处收编进本仓库的库源码，用于解除对外部
module 的依赖。各目录保留原 LICENSE（均为 Apache License 2.0，与本仓
AGPL-3.0 兼容）。

| 目录 | 来源 | 版本 | 许可证 | 本地改动 |
|---|---|---|---|---|
| `clikit/` | [soulteary/cli-kit](https://github.com/soulteary/cli-kit) | v1.9.2 | Apache-2.0 | 仅保留 `configutil`/`flagutil`/`env`/`validator` 子包；内部 import 路径改写为本仓路径 |
| `i18nkit/` | [soulteary/i18n-kit](https://github.com/soulteary/i18n-kit) | v4.0.3 | Apache-2.0 | 仅保留核心包文件（不含 fiberadapter/httpadapter/yamlloader 子包与测试） |
| `versionkit/` | [soulteary/version-kit](https://github.com/soulteary/version-kit) | v4.0.2 | Apache-2.0 | 仅保留 `version.go`/`response.go`（不含适配器子包与测试）；注释中的 ldflags 示例路径同步改写 |

升级方式：从对应上游 tag 重新复制同名文件，比对本地改动后合入。
