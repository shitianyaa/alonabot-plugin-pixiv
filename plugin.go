package plugin

import (
	"context"
	"embed"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/component"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/command"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/config"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/download"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/network"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/lolicon"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider/pixiv"
	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/service"
)

//go:embed plugin.yaml plugin_config_schema.json i18n
var files embed.FS

// New registers an independent instance of the illustration commands.
func New() *sdk.Plugin { return buildPlugin(newService) }

func buildPlugin(start func(config.Connection) (*service.Service, func(), error)) *sdk.Plugin {
	p := sdk.NewPlugin(component.FromFS(files))
	var handler command.Handler
	var closeClients func()
	p.OnStart(func(context.Context) error {
		v := p.Config()
		global, err := config.ReadGlobal(v)
		if err != nil {
			return err
		}
		handler.Config = global
		handler.Service, closeClients, err = start(config.ReadConnection(v))
		return err
	})
	p.OnStop(func(context.Context) error {
		if closeClients != nil {
			closeClients()
		}
		return nil
	})
	handler.Register(p)
	return p
}

func newService(cfg config.Connection) (*service.Service, func(), error) {
	proxy, err := network.ProxyURL(cfg.Proxy)
	if err != nil {
		return nil, nil, err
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
		Lolicon:    lolicon.Client{HTTP: meta},
		Downloader: download.Downloader{HTTP: upstream, Mirrors: mirrors},
	}
	if cfg.PixivToken != "" {
		s.Pixiv = &pixiv.Client{HTTP: upstream, Refresh: cfg.PixivToken}
	}
	return s, func() {
		upstream.CloseIdleConnections()
		if meta != upstream {
			meta.CloseIdleConnections()
		}
	}, nil
}
