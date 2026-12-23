# 开发说明

## 代码结构

根目录的 `plugin.go` 负责加载资源、创建图源和下载器，并在插件停止时关闭空闲连接。其余代码放在 `internal/` 下。

| 目录 | 职责 |
| --- | --- |
| `command/` | 注册指令、Agent 工具和素材接口，解析参数、限制调用频率、按用户排队，发送结束后清理临时文件 |
| `billing/` | 查询钱包余额，按确认送达的张数扣款 |
| `config/` | 启动时读取全局配置，每次请求叠加当前会话的 Profile |
| `service/` | `source.go` 选择图源，`selection.go` 决定随机顺序和分页，`recent.go` 避免会话内短时间重复，`service.go` 过滤候选并收集图片 |
| `provider/` | 图源接口和错误定义，`lolicon/`、`pixiv/` 各自处理上游协议 |
| `model/`、`filter/` | 公共查询与作品结构、分级和屏蔽规则 |
| `network/`、`download/` | 前者负责 HTTP 出口和响应解析，后者负责图片反代、格式校验与临时文件 |
| `delivery/` | 媒体上传、作品说明、合并转发和发送回执 |
| `testutil/` | 仅供测试使用的模拟图源、HTTP 响应和图片样本 |

根目录下的 `artwork/` 是供其他插件引用的公开接口，返回一张全年龄竖图和只有调用方能读取的媒体引用。作品按调用方所在会话的规则过滤，不收费。

```go
import "github.com/shitianyaa/alonabot-plugin-pixiv/artwork"

got, err := artwork.Get.Call(c, artwork.Request{Tags: "風景"})
```

需要再次使用同一张图时，保存 `got.Artwork` 并放进 `Request.Previous`，插件会按当前会话的规则重新核对后再下载。

`service.Collect` 只依赖标准上下文和取图参数，不依赖 AlonaBot SDK。调用方负责在使用完每张图片后调用 `Picture.Remove()`。新增图源时，先实现 `provider.Provider`，再检查入口组装、图源选择、分页策略和图片主机白名单。

## 本地开发

使用 Go 1.27.1 或兼容版本和 AlonaBot CLI v0.7.0。在项目目录执行以下命令。

```sh
go test ./...
go vet ./...
alonabot check
alonabot build
```

日常开发无需打包。准备本地安装包或发布 Release 时运行 `alonabot pack --target windows/amd64 --target linux/amd64`，默认产物位于 `bin/`。AlonaBot 从 GitHub 仓库安装时会查找最新正式 Release 中的平台包。

单元测试、代理测试和 OneBot WebSocket 模拟使用本地数据。依赖内嵌 Core 的 `plugintest` 用例在非 Windows 上默认启用。Windows 需在 Core 能正常初始化 SQLite 时使用 `go test -tags alonabot_integration ./...`。

Pixiv 客户端遵循 [PixivPy 的移动端认证流程](https://github.com/upbit/pixivpy/blob/master/pixivpy3/api.py)。上游接口变化可能影响认证及结果。

## 发布新版本

推送到 `main` 或向它提 PR 时只运行 CI。准备发版时，先更新 `plugin.yaml` 的版本号（如 `0.1.0`），在 [更新日志](../CHANGELOG.md) 顶部写好对应的 `## v0.1.0` 和中文说明，提交并推送。

确认要正式发布后，再为该提交创建并推送同名标签（如 `v0.1.0`）。工作流会重新运行 CI，核对版本和日志，打包 Windows amd64、Linux 和 macOS 的 amd64 与 arm64 版本。全部上传成功后，GitHub 会将该版本标为最新正式版。
