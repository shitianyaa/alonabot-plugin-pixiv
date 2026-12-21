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
	if len(addresses("https://i.pximg.net/test", provider.Pixiv, mirrors)) != 1 || len(addresses("https://i.pximg.net.example/test", provider.Lolicon, mirrors)) != 0 || len(addresses("https://i.pixiv.re/test", provider.Pixiv, mirrors)) != 0 {
		t.Fatal("host allowlist")
	}
}
