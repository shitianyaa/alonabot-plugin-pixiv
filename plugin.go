// Package plugin 组装画境拾珍插件：启动时创建图源和下载器，停止时关闭空闲连接，
// 并登记聊天指令、Agent 工具和对其他插件开放的素材接口。
package plugin

import (
	"context"
	"embed"
	"errors"
	"net/url"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/component"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/agent"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/command"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/gallery"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/lolicon"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/pixiv"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/share"
)

//go:embed plugin.yaml plugin_config_schema.json
var files embed.FS

// New 创建独立的画境拾珍插件实例。
func New() *sdk.Plugin { return buildPlugin(newService) }

// buildPlugin 在插件启动时调用 start 创建取图服务，停止时调用它返回的关闭函数。
func buildPlugin(start func(config.Connection) (*service.Service, func(), error)) *sdk.Plugin {
	p := sdk.NewPlugin(component.FromFS(files))
	g := &gallery.Gallery{}
	var closeClients func()
	p.OnStart(func(context.Context) error {
		cfg := p.Config()
		global, err := config.ReadGlobal(cfg)
		if err != nil {
			return err
		}
		g.Config = global
		g.Service, closeClients, err = start(config.ReadConnection(cfg))
		return err
	})
	p.OnStop(func(context.Context) error {
		if closeClients != nil {
			closeClients()
		}
		return nil
	})

	command.Register(p, g)
	agent.Register(p, g)
	share.Register(p, g)
	return p
}

// newService 按连接配置创建全部图源和下载器。新增图源时在 Sources 中加入一项。
func newService(cfg config.Connection) (*service.Service, func(), error) {
	var proxy *url.URL
	if cfg.ProxyEnabled {
		if strings.TrimSpace(cfg.Proxy) == "" {
			return nil, nil, errors.New("已启用出站代理，请填写有效的代理地址")
		}
		var err error
		proxy, err = network.ProxyURL(cfg.Proxy)
		if err != nil {
			return nil, nil, err
		}
	}
	mirrors, err := download.Origins(cfg.Mirrors)
	if err != nil {
		return nil, nil, err
	}
	upstream := network.Client(proxy)
	meta := upstream
	if cfg.DirectLoliconAPI {
		meta = network.Client(nil)
	}
	s := &service.Service{
		// 没有指定首选图源时，按这里的顺序尝试。
		Sources: []provider.Provider{
			lolicon.Client{HTTP: meta},
			&pixiv.Client{HTTP: upstream, Refresh: cfg.PixivToken},
		},
		Downloader: download.Downloader{HTTP: upstream, Mirrors: mirrors},
	}
	return s, func() {
		upstream.CloseIdleConnections()
		if meta != upstream {
			meta.CloseIdleConnections()
		}
	}, nil
}
