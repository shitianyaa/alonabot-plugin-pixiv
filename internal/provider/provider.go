// Package provider 定义图源的接口。每个图源放在自己的子包中，只处理对应上游的协议。
package provider

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/model"
)

// ID 是图源的标识，与 preferred_image_source 选项的小写形式一致。
// 它会随作品信息保存在其他插件中，发布后不要改名。
type ID string

// Traits 描述图源的固定特点。取图流程据此选择图源、翻页和下载，不需要认识具体的图源。
type Traits struct {
	ID            ID
	Modes         []model.Mode // 支持的取图方式，图源当前不可用时为空。
	MaxTerms      int          // 一次最多支持的关键词数量，0 表示不限。
	SearchOptions bool         // 是否支持 search_target、sort、start_date、end_date 等扩展搜索条件。
	// Paged 表示结果有固定顺序，需要用 Batch.Next 取下一批，搜索时由取图流程打乱。
	// false 表示每次请求都随机返回一批。
	Paged      bool
	ImageHosts []string // 允许下载图片的主机，其他主机的地址会被拒绝。
	Mirrored   bool     // 图片可以经过管理员配置的反代下载。
	Referer    string   // 下载图片时使用的来源页。
}

// Supports 报告图源能否处理这个查询。
func (t Traits) Supports(q model.Query) bool {
	if !slices.Contains(t.Modes, q.Mode) {
		return false
	}
	if q.Mode == model.Search {
		if t.MaxTerms > 0 && len(strings.Fields(q.Tag)) > t.MaxTerms {
			return false
		}
		if q.HasSearchOptions() && !t.SearchOptions {
			return false
		}
	}
	return true
}

// Provider 是一个图源，可以并发使用。接入新图源可参考 internal/provider/lolicon 并在 plugin.go 与 scripts/layers.txt 登记。
type Provider interface {
	Traits() Traits
	// Fetch 返回一批候选作品。cursor 为空时取第一批，否则是上一批的 Batch.Next。
	//
	// 实现只负责请求和转换，分级、屏蔽和去重由调用方处理。上游没有提供分级时 Work.Rating 填 -1。
	// 错误文字会展示给用户，应使用本包的错误，不要包含上游响应或凭据。
	Fetch(ctx context.Context, q model.Query, cursor string) (model.Batch, error)
}

// UserSearcher 是可选接口，供支持查询画师公开信息的图源实现。
type UserSearcher interface {
	SearchUsers(ctx context.Context, word, cursor string) ([]model.User, string, error)
	GetUser(ctx context.Context, userID string) (model.User, error)
}

// StatsFetcher 是可选接口，供支持补查作品公开热度统计的图源实现。
type StatsFetcher interface {
	// NeedsStats 判断图源能否补全缺失的统计。传入 nil 表示尚无统计。
	NeedsStats(*model.Stats) bool
	FetchStats(ctx context.Context, pid string) (model.Stats, error)
}

// 图源共用的错误，文字可以直接展示给用户。
var (
	ErrAPI          = errors.New("图源请求失败")
	ErrPage         = errors.New("指定页不存在或不可用")
	ErrAuth         = errors.New("Pixiv 认证失败，请检查 Token")
	ErrAuthRequired = errors.New("此功能需要配置 Pixiv Token。")
)
