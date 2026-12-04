// Package firmware 提供只读固件状态（/etc/quartz-release、openwrt_release、OTA URL）。
//
// 不含备份/刷机：那些是独立高危流程。
package firmware

import (
	"os"
	"path/filepath"
	"strings"
)

type Info struct {
	Description  string `json:"description,omitempty"`
	Distribution string `json:"distribution,omitempty"`
	Release      string `json:"release,omitempty"`
	Revision     string `json:"revision,omitempty"`
	Target       string `json:"target,omitempty"`
	OTAURL       string `json:"ota_url,omitempty"`
}

func Status() Info { return StatusAt("/etc") }

func StatusAt(dir string) Info {
	var info Info
	quartz := read(filepath.Join(dir, "quartz-release"))
	for _, line := range strings.Split(quartz, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "QUARTZ_DESCRIPTION=") {
			info.Description = unquote(strings.TrimPrefix(line, "QUARTZ_DESCRIPTION="))
		}
	}
	rel := read(filepath.Join(dir, "openwrt_release"))
	for _, line := range strings.Split(rel, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "DISTRIB_ID="):
			info.Distribution = unquote(strings.TrimPrefix(line, "DISTRIB_ID="))
		case strings.HasPrefix(line, "DISTRIB_RELEASE="):
			info.Release = unquote(strings.TrimPrefix(line, "DISTRIB_RELEASE="))
		case strings.HasPrefix(line, "DISTRIB_REVISION="):
			info.Revision = unquote(strings.TrimPrefix(line, "DISTRIB_REVISION="))
		case strings.HasPrefix(line, "DISTRIB_TARGET="):
			info.Target = unquote(strings.TrimPrefix(line, "DISTRIB_TARGET="))
		}
	}
	info.OTAURL = strings.TrimSpace(read(filepath.Join(dir, "quartz-ota.url")))
	return info
}

func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && ((v[0] == '\'' && v[len(v)-1] == '\'') || (v[0] == '"' && v[len(v)-1] == '"')) {
		return v[1 : len(v)-1]
	}
	return v
}
