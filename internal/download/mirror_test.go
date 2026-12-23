package download

import (
	"testing"

	"github.com/shitianyaa/alonabot-plugin-pixiv/internal/provider"
)

func TestHostAllowlist(t *testing.T) {
	mirrors, err := Origins([]string{"https://mirror.example"})
	if err != nil {
		t.Fatal(err)
	}
	mirrored := provider.Traits{ImageHosts: []string{"i.pximg.net", "i.pixiv.re"}, Mirrored: true}
	plain := provider.Traits{ImageHosts: []string{"i.pximg.net"}}
	if len(addresses("https://i.pixiv.re/test", mirrored, mirrors)) != 2 || len(addresses("https://i.pximg.net/test", plain, mirrors)) != 1 || len(addresses("https://i.pximg.net.example/test", mirrored, mirrors)) != 0 || len(addresses("https://i.pixiv.re/test", plain, mirrors)) != 0 {
		t.Fatal("host allowlist")
	}
}
