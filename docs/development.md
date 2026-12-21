# 开发说明

## 代码结构

根目录的 `plugin.go` 负责加载资源、创建图源和下载器，并在插件停止时关闭空闲连接。其余代码放在 `internal/` 下。

| 目录 | 职责 |
| --- | --- |
| `command/` | 注册指令、解析参数、限制调用频率，发送结束后清理临时文件 |
| `config/` | 启动时读取全局配置，每次请求叠加当前会话的 Profile |
| `service/` | `source.go` 选择图源，`selection.go` 决定随机顺序和分页，`service.go` 过滤候选并收集图片 |
| `provider/` | 图源接口和错误定义，`lolicon/`、`pixiv/` 各自处理上游协议 |
| `model/`、`filter/` | 公共查询与作品结构、分级和屏蔽规则 |
| `network/`、`download/` | 前者负责 HTTP 出口和响应解析，后者负责图片反代、格式校验与临时文件 |
| `delivery/` | 媒体上传、作品说明、合并转发和发送回执 |
| `testutil/` | 仅供测试使用的模拟图源、HTTP 响应和图片样本 |

`service.Collect` 只依赖标准上下文和取图参数，不依赖 AlonaBot SDK。调用方负责在使用完每张图片后调用 `Picture.Remove()`。新增图源时，先实现 `provider.Provider`，再检查入口组装、图源选择、分页策略和图片主机白名单。

## 本地开发

使用 Go 1.27.1 或兼容版本和 AlonaBot CLI v0.6.1。在项目目录执行以下命令。

```sh
go test ./...
go vet ./...
alonabot check
alonabot build
```

日常开发无需打包。准备本地安装包或发布 Release 时运行 `alonabot pack --target windows/amd64 --target linux/amd64`，默认产物位于 `bin/`。AlonaBot v0.6.1 从 GitHub 仓库安装时会查找[最新正式 Release](https://github.com/AlonaBot/AlonaBot/blob/v0.6.1/internal/core/manage/github_release.go) 中的平台包。

单元测试、代理测试和 OneBot WebSocket 模拟使用本地数据。依赖内嵌 Core 的 `plugintest` 用例在非 Windows 上默认启用。Windows 需在 Core 能正常初始化 SQLite 时使用 `go test -tags alonabot_integration ./...`。

Pixiv 客户端遵循 [PixivPy 的移动端认证流程](https://github.com/upbit/pixivpy/blob/master/pixivpy3/api.py)。上游接口变化可能影响认证及结果。
