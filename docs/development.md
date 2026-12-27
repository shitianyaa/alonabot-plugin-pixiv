# 开发与验证

## 准备环境

需要 Go（版本见 `go.mod`）。脚本使用 `sh`，Windows 上可以在 Git Bash 中运行。

```sh
sh scripts/setup.sh
```

它会下载依赖，并把与 SDK 同版本的 `alonabot` 放到 `.tools/`。加上 `--hooks` 还会启用提交前检查，需要先安装 [pre-commit](https://pre-commit.com)。

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `sh scripts/dev.sh` | 在终端里和插件对话，改动代码后自动重新加载 |
| `sh scripts/check.sh` | 提交前的全部检查，含发布时执行的插件检查 |
| `sh scripts/test.sh -race` | 运行测试并检查并发问题 |
| `sh scripts/build.sh` | 构建当前平台的插件，放在 `bin/` |
| `sh scripts/package.sh` | 打包当前平台的安装包 |
| `sh scripts/alonabot.sh test .` | 离线加载插件，列出登记的指令和服务 |

调试收费时可以同时运行钱包：`sh scripts/dev.sh ../alonabot-plugin-wallet`。

## 测试

测试、代理测试和 OneBot WebSocket 模拟都使用本地数据，不访问真实图源。`internal/testutil` 提供模拟图源：`Random` 每次随机返回一批，`Paged` 使用游标分页。

依赖内嵌 Core 的 `plugintest` 用例在非 Windows 上默认启用。Windows 上确认 Core 能正常初始化 SQLite 后，使用 `go test -tags alonabot_integration ./...`。

Lolicon 对连续请求有频率限制，手动调试时短时间内多次取图会返回“图源请求失败”。

## 发布

1. 更新 `plugin.yaml` 的 `version`。
2. 把 `CHANGELOG.md` 顶部的 `## Unreleased` 改为 `## v版本号`。
3. 合并到 `main` 后，推送同名标签，例如 `v0.2.0`。

发布工作流会重新运行检查，核对标签与版本，打包 Windows amd64、Linux 和 macOS 的 amd64 与 arm64 版本并创建 GitHub Release。AlonaBot 从 GitHub 安装插件时使用最新的正式 Release。
