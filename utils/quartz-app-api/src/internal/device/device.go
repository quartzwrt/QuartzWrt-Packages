// Package device 提供 Phase 2 的设备只读状态：屏幕、风扇、CPU 频率。
//
// 数据源全部是路由器本地的 UCI + sysfs，不经过 LuCI/ubus；app-api 以 root
// 运行，读面只返回已声明字段，写面后续单独加。NL68K 实测：
//   - /etc/config/quartz-screen（main/night）
//   - /etc/config/fancontrol + /sys/devices/platform/pwm-fan/hwmon/hwmon*/pwm1
//   - /etc/config/cpufreq + /sys/devices/system/cpu/cpu0/cpufreq/*
package device

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Caps 设备能力（App 据此显示设置 · 设备分组）。
type Caps struct {
	Screen  Cap `json:"screen"`
	Fan     Cap `json:"fan"`
	Cpufreq Cap `json:"cpufreq"`
}

type Cap struct {
	Supported bool `json:"supported"`
}

type Night struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start,omitempty"`
	End     string `json:"end,omitempty"`
}

type Screen struct {
	Supported  bool     `json:"supported"`
	Enabled    bool     `json:"enabled"`
	Brightness int      `json:"brightness"`
	Theme      string   `json:"theme"`
	Rotate     int      `json:"rotate"`
	Interval   int      `json:"interval"`
	Pages      []string `json:"pages"`
	StatusFile string   `json:"status_file,omitempty"`
	Night      Night    `json:"night"`
}

type Fan struct {
	Supported     bool    `json:"supported"`
	Enabled       bool    `json:"enabled"`
	TempC         float64 `json:"temp_c,omitempty"`
	PWM           int     `json:"pwm"`
	PWMMax        int     `json:"pwm_max"`
	StartTemp     int     `json:"start_temp"`
	FullSpeedTemp int     `json:"full_speed_temp"`
	Hysteresis    int     `json:"hysteresis"`
	StartSpeed    int     `json:"start_speed"`
	MaxSpeed      int     `json:"max_speed"`
	Interval      int     `json:"interval"`
}

type Cpufreq struct {
	Supported    bool     `json:"supported"`
	Governor     string   `json:"governor"`
	MinKHz       int      `json:"min_khz"`
	MaxKHz       int      `json:"max_khz"`
	CurKHz       int      `json:"cur_khz"`
	Available    []string `json:"available_governors"`
	ConfiguredBy string   `json:"configured_by,omitempty"`
}

// Reader 可注入的本地读取器（测试用 fake；生产走 New）。
type Reader struct {
	run      func(ctx context.Context, name string, args ...string) ([]byte, error)
	readFile func(string) ([]byte, error)
	glob     func(string) ([]string, error)
}

func New() *Reader {
	return &Reader{
		run:      execRun,
		readFile: os.ReadFile,
		glob:     filepath.Glob,
	}
}

func execRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return nil, fmt.Errorf("executable not found: %s", name)
	}
	return exec.CommandContext(ctx, p, args...).CombinedOutput()
}

func (r *Reader) uci(ctx context.Context, config string) (map[string]map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := r.run(ctx, "uci", "-q", "show", config)
	if err != nil {
		return nil, err
	}
	return parseUCI(string(out)), nil
}

func (r *Reader) read(path string) string {
	b, err := r.readFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Caps 探测三个能力；任一数据源缺失即 supported=false。
func (r *Reader) Caps(ctx context.Context) Caps {
	var c Caps
	if m, err := r.uci(ctx, "quartz-screen"); err == nil && len(m) > 0 {
		c.Screen.Supported = true
	}
	if m, err := r.uci(ctx, "fancontrol"); err == nil && len(m) > 0 {
		if paths, _ := r.glob("/sys/devices/platform/pwm-fan/hwmon/hwmon*/pwm1"); len(paths) > 0 {
			c.Fan.Supported = true
		}
	}
	if r.read(cpufreqBase+"/scaling_governor") != "" {
		c.Cpufreq.Supported = true
	}
	return c
}

func (r *Reader) Screen(ctx context.Context) Screen {
	m, err := r.uci(ctx, "quartz-screen")
	if err != nil || len(m) == 0 {
		return Screen{}
	}
	main := section(m, "main", "screen")
	if main == nil {
		return Screen{}
	}
	s := Screen{
		Supported:  true,
		Enabled:    boolOf(main["enabled"], false),
		Brightness: intOf(main["brightness"], 80),
		Theme:      main["theme"],
		Rotate:     intOf(main["rotate"], 0),
		Interval:   intOf(main["interval"], 8),
		Pages:      listOf(main["pages"]),
		StatusFile: main["status_file"],
	}
	if n := section(m, "night", ""); n != nil {
		s.Night = Night{
			Enabled: boolOf(n["enabled"], false),
			Start:   n["start"],
			End:     n["end"],
		}
	}
	return s
}

func (r *Reader) Fan(ctx context.Context) Fan {
	m, err := r.uci(ctx, "fancontrol")
	if err != nil {
		return Fan{}
	}
	sec := section(m, "settings", "fancontrol")
	if sec == nil {
		return Fan{}
	}
	paths, _ := r.glob("/sys/devices/platform/pwm-fan/hwmon/hwmon*/pwm1")
	if len(paths) == 0 {
		return Fan{}
	}
	pwm := intOf(r.read(paths[0]), 0)
	f := Fan{
		Supported:     true,
		Enabled:       boolOf(sec["enabled"], false),
		PWM:           pwm,
		PWMMax:        intOf(sec["max_speed"], 255),
		StartTemp:     intOf(sec["start_temp"], 0),
		FullSpeedTemp: intOf(sec["full_speed_temp"], 0),
		Hysteresis:    intOf(sec["hysteresis"], 0),
		StartSpeed:    intOf(sec["start_speed"], 0),
		MaxSpeed:      intOf(sec["max_speed"], 255),
		Interval:      intOf(sec["interval"], 5),
	}
	// thermal_zone* 取最高温；temp_div 默认 1000（毫摄氏度）。
	div := intOf(sec["temp_div"], 1000)
	zones, _ := r.glob("/sys/class/thermal/thermal_zone*/temp")
	maxRaw := 0
	for _, z := range zones {
		if v := intOf(r.read(z), -1); v > maxRaw {
			maxRaw = v
		}
	}
	if maxRaw > 0 && div > 0 {
		f.TempC = float64(maxRaw) / float64(div)
	}
	return f
}

func (r *Reader) Cpufreq(ctx context.Context) Cpufreq {
	gov := r.read(cpufreqBase + "/scaling_governor")
	if gov == "" {
		return Cpufreq{}
	}
	c := Cpufreq{
		Supported: true,
		Governor:  gov,
		CurKHz:    intOf(r.read(cpufreqBase+"/scaling_cur_freq"), 0),
		MinKHz:    intOf(r.read(cpufreqBase+"/scaling_min_freq"), 0),
		MaxKHz:    intOf(r.read(cpufreqBase+"/scaling_max_freq"), 0),
		Available: listOf(r.read(cpufreqBase + "/scaling_available_governors")),
	}
	if m, err := r.uci(ctx, "cpufreq"); err == nil {
		if sec := section(m, "cpufreq", "settings"); sec != nil {
			c.ConfiguredBy = "cpufreq"
			if c.MinKHz == 0 {
				c.MinKHz = intOf(sec["minfreq0"], 0)
			}
			if c.MaxKHz == 0 {
				c.MaxKHz = intOf(sec["maxfreq0"], 0)
			}
			if c.Governor == "" {
				c.Governor = sec["governor0"]
			}
		}
	}
	return c
}

const cpufreqBase = "/sys/devices/system/cpu/cpu0/cpufreq"

func section(m map[string]map[string]string, name, typ string) map[string]string {
	if s, ok := m[name]; ok {
		return s
	}
	if typ == "" {
		return nil
	}
	for _, s := range m {
		if s["__type"] == typ {
			return s
		}
	}
	return nil
}

func parseUCI(out string) map[string]map[string]string {
	m := map[string]map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := line[:eq]
		val := strings.TrimSpace(line[eq+1:])
		parts := strings.Split(key, ".")
		if len(parts) < 2 {
			continue
		}
		sec := parts[1]
		if m[sec] == nil {
			m[sec] = map[string]string{}
		}
		if len(parts) == 2 {
			m[sec]["__type"] = unquote(val)
			continue
		}
		m[sec][strings.Join(parts[2:], ".")] = unquote(val)
	}
	return m
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && ((v[0] == '\'' && v[len(v)-1] == '\'') || (v[0] == '"' && v[len(v)-1] == '"')) {
		v = v[1 : len(v)-1]
	}
	return v
}

func listOf(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	// uci show 的 list 形如 'overview' 'network'；去掉引号后按空白拆。
	v = strings.NewReplacer("'", " ", "\"", " ").Replace(v)
	return strings.Fields(v)
}

func boolOf(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func intOf(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// ScreenPatch 屏幕写参数（nil = 不改）。
type ScreenPatch struct {
	Brightness *int
	Theme      *string
	Rotate     *int
	Pages      []string
}

var screenThemes = map[string]bool{"auto": true, "light": true, "dark": true}

var screenPages = map[string]bool{
	"overview": true, "network": true, "cellular": true, "system": true,
}

// SetScreen 写 quartz-screen 的亮度/主题/旋转并 reload。
// 固定 argv，不拼 shell；全部校验在写入前完成。
func (r *Reader) SetScreen(ctx context.Context, p ScreenPatch) (Screen, error) {
	var scalar []string
	if p.Brightness != nil {
		b := *p.Brightness
		if b < 10 || b > 100 {
			return Screen{}, fmt.Errorf("brightness out of range: %d", b)
		}
		scalar = append(scalar, fmt.Sprintf("quartz-screen.main.brightness=%d", b))
	}
	if p.Theme != nil {
		if !screenThemes[*p.Theme] {
			return Screen{}, fmt.Errorf("theme not allowed: %s", *p.Theme)
		}
		scalar = append(scalar, "quartz-screen.main.theme="+*p.Theme)
	}
	if p.Rotate != nil {
		switch *p.Rotate {
		case 0, 90, 180, 270:
		default:
			return Screen{}, fmt.Errorf("rotate not allowed: %d", *p.Rotate)
		}
		scalar = append(scalar, fmt.Sprintf("quartz-screen.main.rotate=%d", *p.Rotate))
	}
	if p.Pages != nil {
		if len(p.Pages) == 0 {
			return Screen{}, fmt.Errorf("pages must not be empty")
		}
		seen := map[string]bool{}
		for _, page := range p.Pages {
			if !screenPages[page] {
				return Screen{}, fmt.Errorf("page not allowed: %s", page)
			}
			if seen[page] {
				return Screen{}, fmt.Errorf("duplicate page: %s", page)
			}
			seen[page] = true
		}
	}
	if len(scalar) == 0 && p.Pages == nil {
		return r.Screen(ctx), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, kv := range scalar {
		if _, err := r.run(ctx, "uci", "-q", "set", kv); err != nil {
			return Screen{}, fmt.Errorf("uci set failed: %w", err)
		}
	}
	if p.Pages != nil {
		if _, err := r.run(ctx, "uci", "-q", "delete", "quartz-screen.main.pages"); err != nil {
			return Screen{}, fmt.Errorf("uci delete pages failed: %w", err)
		}
		for _, page := range p.Pages {
			if _, err := r.run(ctx, "uci", "-q", "add_list", "quartz-screen.main.pages="+page); err != nil {
				return Screen{}, fmt.Errorf("uci add_list page failed: %w", err)
			}
		}
	}
	steps := [][]string{
		{"uci", "-q", "commit", "quartz-screen"},
		{"/etc/init.d/quartz-screen", "reload"},
	}
	for _, step := range steps {
		if _, err := r.run(ctx, step[0], step[1:]...); err != nil {
			return Screen{}, fmt.Errorf("%s failed: %w", step[0], err)
		}
	}
	return r.Screen(ctx), nil
}

// SetScreenBrightness 兼容单字段调用。
func (r *Reader) SetScreenBrightness(ctx context.Context, brightness int) (Screen, error) {
	return r.SetScreen(ctx, ScreenPatch{Brightness: &brightness})
}
