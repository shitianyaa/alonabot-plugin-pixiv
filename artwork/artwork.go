// Package artwork 声明画境拾珍对其他插件开放的免费素材接口。
//
// 作品按调用方所在会话的内容规则过滤，不会向用户收费。
//
//	got, err := artwork.Get.Call(ctx, artwork.Request{Tags: "風景"})
//	if err != nil {
//		return err
//	}
//	f, err := media.Open(ctx, message.MediaSource{MediaRef: got.Media})
package artwork

import "github.com/AlonaBot/AlonaBot/sdk/rpc"

// PluginID 是画境拾珍插件的标识。
const PluginID = "alonabot-plugin-pixiv"

// Target 是服务目标，可在 rpc.Discover 的结果中查找它来判断插件是否可用。
const Target = PluginID + "/artwork"

// Get 返回一张全年龄竖图，没有符合条件的作品时返回 errcode.NotFound。
var Get = rpc.JSON[Request, Response](Target)

// Request 选择一张新作品。设置了 Previous 时改为重新取得那张作品。
type Request struct {
	Tags     string     `json:"tags"`     // 空格分隔的关键词，需要同时匹配，为空时随机。
	Exclude  []string   `json:"exclude"`  // 要跳过的作品 ID。
	Previous *Reference `json:"previous"` // 按当前规则重新核对后再下载。
}

// Reference 保存重新核对和下载一张作品所需的信息。
// 需要再次使用时原样保存，再放进 Request.Previous。
type Reference struct {
	PID    string   `json:"pid"`
	Page   int      `json:"page"`
	Title  string   `json:"title"`
	Author string   `json:"author"`
	URL    string   `json:"url"`
	Source string   `json:"source"`
	Tags   []string `json:"tags"`
	AI     bool     `json:"ai"`
	Manga  bool     `json:"manga"`
}

// Response 是选中的作品和图片。
type Response struct {
	Artwork Reference `json:"artwork"`
	Media   string    `json:"media"` // 只有调用方能读取的媒体引用。
}
