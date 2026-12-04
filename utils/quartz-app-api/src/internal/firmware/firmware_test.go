package firmware

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStatusAt(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "quartz-release"), []byte("QUARTZ_DESCRIPTION='QuartzWrt test (ImmortalWrt 25.12)'\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "openwrt_release"), []byte(`DISTRIB_ID='ImmortalWrt'
DISTRIB_RELEASE='25.12-SNAPSHOT'
DISTRIB_REVISION='r0+38284'
DISTRIB_TARGET='rockchip/armv8'
`), 0o644)
	os.WriteFile(filepath.Join(dir, "quartz-ota.url"), []byte("https://sources.quartzwrt.org/quartz-feed\n"), 0o644)
	i := StatusAt(dir)
	if i.Description != "QuartzWrt test (ImmortalWrt 25.12)" ||
		i.Distribution != "ImmortalWrt" ||
		i.Release != "25.12-SNAPSHOT" ||
		i.Revision != "r0+38284" ||
		i.Target != "rockchip/armv8" ||
		i.OTAURL != "https://sources.quartzwrt.org/quartz-feed" {
		t.Fatalf("info = %+v", i)
	}
	if StatusAt(t.TempDir()).Description != "" {
		t.Fatal("missing files should be empty")
	}
}
