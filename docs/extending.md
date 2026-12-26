# 扩展指南

## 新增图源

以假想的 `example.org` 为例，新建 `internal/provider/example/client.go`：

```go
// Package example 通过 example.org 的公开接口随机取图。
package example

import (
	"context"
	"net/http"
	"net/url"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

// Client 访问 example.org，可以并发使用。
type Client struct{ HTTP *http.Client }

// Traits 声明只支持搜索，图片全部来自 img.example.org。
func (Client) Traits() provider.Traits {
	return provider.Traits{
		ID: "example", Modes: []model.Mode{model.Search},
		ImageHosts: []string{"img.example.org"}, Referer: "https://example.org/",
	}
}

// Fetch 每次随机返回一批作品。
func (c Client) Fetch(ctx context.Context, q model.Query, _ string) (model.Batch, error) {
	params := url.Values{"tags": {q.Tag}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.org/random.json?"+params.Encode(), nil)
	if err != nil {
		return model.Batch{}, provider.ErrAPI
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return model.Batch{}, provider.ErrAPI
	}
	var posts []struct {
		ID, Title, Author, URL string
		Safe                   bool
		Tags                   []string
	}
	if network.JSON(resp, &posts) != nil {
		return model.Batch{}, provider.ErrAPI
	}
	var batch model.Batch
	for _, p := range posts {
		rating := 1
		if p.Safe {
			rating = 0
		}
		batch.Works = append(batch.Works, model.Work{
			PID: p.ID, Page: 1, Title: p.Title, Author: p.Author, URL: p.URL, Tags: p.Tags, Rating: rating,
		})
	}
	return batch, nil
}
```

再完成三处登记：

1. 在 `plugin.go` 的 `newService` 中加入 `Sources`，顺序就是默认的尝试顺序。
2. 想让管理员选为首选图源时，在 `plugin_config_schema.json` 的 `preferred_image_source` 增加选项。选项的小写形式要与 `Traits.ID` 相同。
3. 在 `scripts/layers.txt` 写明它允许引用的包。

过滤、去重、下载、收费和发送都会自动支持新图源。需要注意：

- 上游没有提供分级时 `Rating` 填 `-1`，这样的作品不会发送。
- 结果有固定顺序、需要翻页时把 `Traits.Paged` 设为 `true`，并在 `Batch.Next` 返回下一页的游标，没有更多时留空。
- `PID` 只能是不以 0 开头的数字，过滤规则和去重都依赖它。不同图源的作品 ID 可能相同。
- 需要 Token 时，没有配置就让 `Traits.Modes` 为空（或仅保留可匿名访问的模式），参考 `internal/provider/pixiv/client.go`。
- 参考 `internal/provider/lolicon/client_test.go`，用 `testutil.Transport` 模拟响应来测试参数和转换。

## 新增取图指令

在 `internal/command/parser.go` 的 `imageCommands` 加一项，并写出参数解析函数。例如固定取一张风景图：

```go
{
	name:        "fj",
	description: "随机来一张风景",
	usage:       "/fj",
	parse:       parseScenery,
},
```

```go
func parseScenery(args []string) (parsedCommand, bool) {
	return parsedCommand{query: model.Query{Mode: model.Search, Tag: "風景", Count: 1, Page: 1}}, len(args) == 0
}
```

冷却、收费、去重和发送不需要另外处理。解析失败时会自动回复用法。同步更新 README 和 [指令与配置](usage.md)。

不通过查询取图的功能（例如收藏夹）放进自己的 `internal/<功能>/` 包，提供 `Register(p, g)`，再在 `plugin.go` 调用。

## 新增取图方式

需要新的条件，例如按作者取图时：

1. 在 `internal/model/model.go` 增加 `Mode` 常量和 `Query` 字段。
2. 在支持它的图源中，把常量加入 `Traits.Modes`，并在 `Fetch` 中处理。不支持的图源不用修改，也不会被选中。
3. 增加使用它的指令。想让 Agent 也能使用时，在 `internal/agent/agent.go` 的 `Input` 增加字段。

## 新增过滤规则或会话配置

1. 在 `plugin_config_schema.json` 添加字段，`description` 直接写中文。允许每个会话单独设置时加上 `"profile": true`。
2. 全局规则在 `config.ReadGlobal` 读取，会话规则在 `Global.Resolve` 读取。
3. 在 `filter.Policy` 增加字段，并在 `Allows` 中判断。图源没有提供所需信息时，先在 `model.Work` 增加字段并由图源填写。
4. 更新 [指令与配置](usage.md)。

## 新增素材接口

在 `artwork` 包声明新的请求、响应和 `rpc.JSON` 变量，在 `internal/share` 实现并登记。供其他插件调用的服务要显式声明 `.Permission(caller.Any)`。已有接口的字段不能改名或改变含义。
