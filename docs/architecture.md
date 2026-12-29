# 架构

## 分工

| 位置 | 负责什么 |
| --- | --- |
| `plugin.go` | 启动时创建图源和下载器，停止时关闭连接，登记三个入口 |
| `internal/command/` | 聊天指令（`/p`、`/pd`、`/pa`），解析参数并限制频率 |
| `internal/agent/` | 4 个 Agent 工具（发图、只读查作品/最近发送、查画师、查上下文），注册与参数解析分文件维护 |
| `internal/share/` | 实现素材接口，通过 `gallery.FetchArtwork` 统一取图 |
| `artwork/` | 素材接口的公开声明，供其他插件引用 |
| `internal/gallery/` | 统一编排：排队、发图、素材取图、会话最近记录缓存与分类型游标表 |
| `internal/service/` | 按职责拆分为发图收集、只读浏览、画师种子排序与元信息查询，不依赖 AlonaBot SDK |
| `internal/provider/` | 图源接口和特点，`lolicon/`、`pixiv/` 各自处理上游协议 |
| `internal/model/` | 查询、作品和取图方式 |
| `internal/filter/` | 分级、屏蔽词等内容规则 |
| `internal/download/` | 图片反代、主机检查、格式校验和临时文件 |
| `internal/delivery/` | 上传媒体、作品说明、合并转发和发送回执 |
| `internal/config/` | 读取全局配置，叠加当前会话的 Profile |
| `internal/network/` | HTTP 客户端、代理地址和响应解析 |
| `internal/testutil/` | 只供测试使用的模拟图源和图片 |

依赖只能向一个方向走：

```text
command、agent、share ─→ gallery ─→ delivery
                                 └→ service ─→ provider、filter、download ─→ model
plugin.go ─→ provider/lolicon、provider/pixiv
```

`sh scripts/layers.sh` 按 [layers.txt](../scripts/layers.txt) 检查这些方向。新增包后把它允许引用的包写进去。

## 一次取图的过程

1. `command` 按 `imageCommands` 解析参数，得到 `model.Query`，再检查冷却。Agent 工具从模型参数得到同样的查询。
2. `gallery.Send` 叠加会话配置，等待同一用户之前的请求结束。
3. `service.Collect` 用 `Traits.Supports` 选出能处理查询的图源，首选图源排在最前。
4. 画师查询优先从种子详情取其他页，再按每批标签相似度排序。第一个有结果的图源会用到底。只有请求失败或没有结果时才换下一个。
5. 逐个候选检查内容规则和十分钟去重，通过后下载，直到张数足够。最多处理三批、尝试下载 20 次。
6. `delivery.Send` 合并转发或逐张发送，自动模式下合并转发被平台明确拒绝时回退逐张直发；区分确认、未知和未发出，由 `gallery` 结束占用并删除临时文件。最近记录最多保留 128 个会话，读取时重新检查当前内容规则。

图源的特点由 `provider.Traits` 描述，例如支持哪些取图方式、是否分页、允许哪些图片主机。因此增加图源不需要修改第 3 到第 6 步。

## 素材接口

`artwork` 包返回一张全年龄竖图和只有调用方能读取的媒体引用。作品按调用方所在会话的规则过滤，不计入十分钟去重。

```go
import "github.com/shitianyaa/alonabot-plugin-pixiv/artwork"

got, err := artwork.Get.Call(c, artwork.Request{Tags: "風景"})
```

需要再次使用同一张图时，保存 `got.Artwork` 并放进 `Request.Previous`，插件会按当前会话的规则重新核对后再下载。

## 必须保持的约定

- `Collect` 返回的每张图片由调用方删除，出错时不留下临时文件。
- 每张占用的图片都要调用 `Finish`。上传失败、平台拒绝和未尝试的图片立即释放，确认送达或状态未知的图片保留十分钟。
- 发送状态不明时不重发。
- 会话配置只能追加屏蔽内容，不能移除全局规则。
- `artwork.Reference` 会被其他插件长期保存，字段和图源 ID 发布后不能修改。

Pixiv 客户端遵循 [PixivPy 的移动端认证流程](https://github.com/upbit/pixivpy/blob/master/pixivpy3/api.py)，上游接口变化可能影响认证和结果。
