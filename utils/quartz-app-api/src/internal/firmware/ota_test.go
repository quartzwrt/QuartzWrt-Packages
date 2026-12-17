package firmware

import (
	"context"
	"strings"
	"testing"
)

const otaCurrentOut = `==> OTA 源：https://sources.quartzwrt.org/quartz-feed/ota/rockchip/armv8/nlnet_xiguapi-v3.json
    设备：nlnet_xiguapi-v3
    OK：清单签名有效
    本机 build id：v0.2.7
    远端 build id：v0.2.7（r0+38284-3682a14dd5e）
==> 已是最新版本（--force 可强制重装）
`

const otaAvailableOut = `==> OTA 源：https://sources.quartzwrt.org/quartz-feed/ota/rockchip/armv8/nlnet_xiguapi-v3.json
    设备：nlnet_xiguapi-v3
    OK：清单签名有效
    本机 build id：v0.2.7
    远端 build id：v0.2.8（r0+38300-abcdef123456）
==> 可用镜像：immortalwrt-rockchip-armv8-nlnet_xiguapi-v3-squashfs-sysupgrade.img.gz（69318276 字节）
==> 有新版本可用（--apply 执行升级）
`

func TestParseOTAOutputCurrent(t *testing.T) {
	st := ParseOTAOutput(otaCurrentOut, 0)
	if st.State != "current" || !st.SignatureOK || !st.Configured {
		t.Fatalf("state = %+v", st)
	}
	if st.LocalBuildID != "v0.2.7" || st.LatestBuildID != "v0.2.7" || st.Revision != "r0+38284-3682a14dd5e" {
		t.Fatalf("versions = %+v", st)
	}
	if st.Device != "nlnet_xiguapi-v3" || !strings.HasSuffix(st.ManifestURL, "nlnet_xiguapi-v3.json") {
		t.Fatalf("source = %+v", st)
	}
	if st.ImageName != "" || st.ImageSize != 0 {
		t.Fatalf("current should not report image: %+v", st)
	}
}

func TestParseOTAOutputAvailable(t *testing.T) {
	st := ParseOTAOutput(otaAvailableOut, 10)
	if st.State != "available" || !st.SignatureOK {
		t.Fatalf("state = %+v", st)
	}
	if st.LatestBuildID != "v0.2.8" || st.Revision != "r0+38300-abcdef123456" {
		t.Fatalf("latest = %+v", st)
	}
	if st.ImageName != "immortalwrt-rockchip-armv8-nlnet_xiguapi-v3-squashfs-sysupgrade.img.gz" || st.ImageSize != 69318276 {
		t.Fatalf("image = %+v", st)
	}
}

func TestParseOTAOutputErrorsAndSignatureGuard(t *testing.T) {
	st := ParseOTAOutput("错误：OTA 清单签名校验失败（拒绝升级）\n", 1)
	if st.State != "error" || st.SignatureOK {
		t.Fatalf("sig failure = %+v", st)
	}
	// 退出码 0 但缺少验签行：不能当作已最新（保守失败）
	st = ParseOTAOutput("本机 build id：v0.2.7\n远端 build id：v0.2.7（r1）\n", 0)
	if st.State != "error" || st.SignatureOK {
		t.Fatalf("missing signature must be error: %+v", st)
	}
	st = ParseOTAOutput("错误：清单下载失败（https://x）\n", 1)
	if st.State != "error" || st.Configured {
		t.Fatalf("download failure = %+v", st)
	}
}

func TestOTACheckUsesHelperOutput(t *testing.T) {
	oldPath, oldRun := otaHelperPath, otaRun
	defer func() { otaHelperPath, otaRun = oldPath, oldRun }()
	otaHelperPath = "/bin/sh" // 存在即可，不真正执行
	var gotArgs []string
	otaRun = func(_ context.Context, name string, args ...string) (string, int, error) {
		gotArgs = append([]string{name}, args...)
		return otaAvailableOut, 10, nil
	}
	st := OTACheck(context.Background())
	if st.State != "available" || st.LatestBuildID != "v0.2.8" {
		t.Fatalf("check = %+v", st)
	}
	if len(gotArgs) != 2 || gotArgs[1] != "--check" {
		t.Fatalf("args = %v", gotArgs)
	}
	otaHelperPath = "/nonexistent/quartz-ota-update"
	st = OTACheck(context.Background())
	if st.State != "error" || st.Rc != 127 {
		t.Fatalf("missing helper = %+v", st)
	}
}
