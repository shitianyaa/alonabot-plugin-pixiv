# 参与开发

代码分层、一次取图流程和不变量见[架构说明](docs/architecture.md)。

## 准备环境与常用命令

需要 Go（版本见 `go.mod`）。脚本使用 `sh`，Windows 上可在 Git Bash 中运行。

```sh
sh scripts/setup.sh
```

它会下载依赖并把与 SDK 同版本的 `alonabot` 放到 `.tools/`。加上 `--hooks` 会启用提交前检查（需先安装 [pre-commit](https://pre-commit.com)）。

| 命令 | 用途 |
| --- | --- |
| `sh scripts/dev.sh` | 在终端里和插件对话，改动代码后自动重载 |
| `sh scripts/check.sh` | 提交前全量检查（格式、依赖分层、`go vet`、单测与插件检查） |
| `sh scripts/test.sh -race` | 运行并发竞态测试（依赖 CGO 与 C 编译器） |
| `sh scripts/build.sh` | 构建当前平台的插件，输出到 `bin/` |
| `sh scripts/package.sh` | 打包当前平台的安装包 |
| `sh scripts/alonabot.sh test .` | 离线加载插件，列出登记的指令和服务 |

测试全部使用本地模拟数据（`internal/testutil`），不访问真实上游。依赖内嵌 Core 的 `plugintest` 用例在非 Windows 上默认启用；Windows 确认 SQLite 可初始化后可用 `go test -tags alonabot_integration ./...`。

## 修改与提交

1. 从最新的 `main` 新建分支（如 `feat/主题`、`fix/主题`、`refactor/主题`），一个 PR 只解决一件事。
2. 按[架构说明](docs/architecture.md)放置代码，新增图源可参考 `internal/provider/lolicon/` 并在 `plugin.go` 和 `scripts/layers.txt` 登记。
3. 用户可感知的改动记录到 `CHANGELOG.md` 对应版本，指令或配置变动同步更新 `README.md` 与 [docs/usage.md](docs/usage.md)。
4. 运行 `sh scripts/check.sh`，通过后提交。新增第三方依赖前先说明原因。

提交标题和 PR 标题须遵循 `type(scope): 摘要`（如 `feat(provider): 新增图源`）：
- `type`：`feat`、`fix`、`refactor`、`perf`、`docs`、`test`、`build`、`ci`、`chore`
- `scope`：改动所在模块，如 `provider`、`gallery`、`agent`、`release`、`repo`
- 不兼容改动在冒号前加 `!`，并在正文说明影响与升级方式

## 发布流程

仓库采用双工作流：
- **CI（PR 门禁）**：面向 `main` 的 PR 自动执行全量检查、`-race` 测试，并校验 `plugin.yaml` 版本号与 `CHANGELOG.md` 对应 `## v<version>` 章节。
- **Release（构建发版）**：
  1. 升级 `plugin.yaml` 的 `version` 并补充 `CHANGELOG.md` 同名章节，走 PR 通过 CI 后合并到 `main`。
  2. 合并到 `main` 后自动检查同名 Release 是否存在；未发布时自动构建验证五平台归档并发布正式 Release（已发布则直接跳过）。
  3. 需要按平台单独构建测试包或预发布时，可在 GitHub Actions 手动触发 `Release` 工作流（支持 `artifact` / `prerelease` / `release`）。
