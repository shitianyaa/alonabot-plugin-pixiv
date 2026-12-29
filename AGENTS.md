# 画境拾珍插件开发入口

AlonaBot 取图插件，支持多个图源、聊天指令、Agent 工具和供其他插件使用的素材接口。使用者说明见 [README](README.md) 和[指令与配置](docs/usage.md)。

## 按任务查阅

| 任务 | 先读 | 修改位置 |
| --- | --- | --- |
| 了解代码如何分工 | [架构](docs/architecture.md) | |
| 新增图源 | [架构](docs/architecture.md)、参考 `internal/provider/lolicon/` | `internal/provider/<图源>/`、`plugin.go`、`scripts/layers.txt` |
| 新增取图指令 | [架构](docs/architecture.md) | `internal/command/parser.go` |
| 新增取图方式 | [架构](docs/architecture.md) | `internal/model/`、支持它的图源 |
| 新增过滤规则或配置 | [架构](docs/architecture.md) | `internal/filter/`、`internal/config/`、`plugin_config_schema.json` |
| 修改排队和发送 | [架构](docs/architecture.md#一次取图的过程) | `internal/gallery/`、`internal/delivery/` |
| 修改素材接口 | [架构](docs/architecture.md#必须保持的约定) | `artwork/`、`internal/gallery/artwork.go`、`internal/share/` |
| 准备环境、调试、提交与发布 | [参与开发](CONTRIBUTING.md) | `scripts/`、`.github/workflows/` |

编写插件时可配合 `alonabot-plugin` 和 `alonabot-engineering` 技能；没有技能时按本仓库文档执行。

## 规则

1. 图源之间的差别写在 `provider.Traits` 中。`service` 和 `download` 不判断具体是哪个图源。
2. 新入口通过 `gallery` 取图，不要自己排队或发送，避免绕过过滤和去重。
3. `artwork` 包是其他插件引用的公开接口，已发布的字段和图源 ID 不能修改。
4. 令牌、代理地址和上游响应不能写入日志或展示给用户。
5. 图片只从图源声明的主机下载，不跟随重定向。
6. 每个包有包注释，导出的类型、函数和含义不明显的字段都要有注释，写清单位、零值和失败后的状态。
7. 注释、文档和回复用简体中文，日志用英文。只提供中文，不添加 `i18n` 目录。
8. 接口、抽象和配置在真正出现第二种情况时再加。不写兜底分支、重试或上限来应对没有发生过的问题。

## 验证

改完运行 `sh scripts/check.sh`，它包含格式、依赖方向、静态检查、测试和插件检查。涉及并发时再运行 `sh scripts/test.sh -race`。测试使用模拟图源，不访问真实上游。只改文档时检查链接即可。

提交、推送、开 PR 和发布需要仓库所有者明确同意。
