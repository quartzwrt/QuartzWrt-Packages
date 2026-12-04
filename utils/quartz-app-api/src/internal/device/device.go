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
	run       func(ctx context.Context, name string, args ...string) ([]byte, error)
	readFile  func(string) ([]byte, error)
	writeFile func(string, []byte, os.FileMode) error
	glob      func(string) ([]string, error)
}

func New() *Reader {
	return &Reader{
		run:       execRun,
		readFile:  os.ReadFile,
		writeFile: os.WriteFile,
		glob:      filepath.Glob,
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

type FanPatch struct {
	Enabled       *bool
	StartTemp     *int
	FullSpeedTemp *int
	StartSpeed    *int
	MaxSpeed      *int
	Hysteresis    *int
	Interval      *int
}

// SetFan 写 fancontrol 曲线并重启服务；失败时把 PWM 置 255 兜底。
func (r *Reader) SetFan(ctx context.Context, p FanPatch) (Fan, error) {
	var sets []string
	check := func(name string, v *int, min, max int) error {
		if v == nil {
			return nil
		}
		if *v < min || *v > max {
			return fmt.Errorf("%s out of range: %d", name, *v)
		}
		sets = append(sets, fmt.Sprintf("fancontrol.settings.%s=%d", name, *v))
		return nil
	}
	if err := check("start_temp", p.StartTemp, 0, 100); err != nil {
		return Fan{}, err
	}
	if err := check("full_speed_temp", p.FullSpeedTemp, 1, 120); err != nil {
		return Fan{}, err
	}
	if err := check("start_speed", p.StartSpeed, 0, 255); err != nil {
		return Fan{}, err
	}
	if err := check("max_speed", p.MaxSpeed, 0, 255); err != nil {
		return Fan{}, err
	}
	if err := check("hysteresis", p.Hysteresis, 0, 20); err != nil {
		return Fan{}, err
	}
	if err := check("interval", p.Interval, 1, 60); err != nil {
		return Fan{}, err
	}
	if p.Enabled != nil {
		v := 0
		if *p.Enabled {
			v = 1
		}
		sets = append(sets, fmt.Sprintf("fancontrol.settings.enabled=%d", v))
	}
	if p.StartTemp != nil && p.FullSpeedTemp != nil && *p.FullSpeedTemp <= *p.StartTemp {
		return Fan{}, fmt.Errorf("full_speed_temp must exceed start_temp")
	}
	if p.StartSpeed != nil && p.MaxSpeed != nil && *p.StartSpeed > *p.MaxSpeed {
		return Fan{}, fmt.Errorf("start_speed must not exceed max_speed")
	}
	if len(sets) == 0 {
		return r.Fan(ctx), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	fail := func(err error) (Fan, error) {
		// 兜底：直接写最大 PWM，避免曲线写坏后风扇停转。
		if paths, _ := r.glob("/sys/devices/platform/pwm-fan/hwmon/hwmon*/pwm1"); len(paths) > 0 {
			_ = r.writeFile(paths[0], []byte("255"), 0o644)
		}
		return Fan{}, err
	}
	for _, kv := range sets {
		if _, err := r.run(ctx, "uci", "-q", "set", kv); err != nil {
			return fail(fmt.Errorf("uci set failed: %w", err))
		}
	}
	if _, err := r.run(ctx, "uci", "-q", "commit", "fancontrol"); err != nil {
		return fail(fmt.Errorf("uci commit failed: %w", err))
	}
	if _, err := r.run(ctx, "/etc/init.d/fancontrol", "restart"); err != nil {
		return fail(fmt.Errorf("fancontrol restart failed: %w", err))
	}
	return r.Fan(ctx), nil
}

type CpufreqPatch struct {
	Governor *string
	MinKHz   *int
	MaxKHz   *int
}

// SetCpufreq 写 governor/min/max：先 UCI 持久化，再写 sysfs 立即生效；
// sysfs 失败时回滚到旧值。不重启服务。
func (r *Reader) SetCpufreq(ctx context.Context, p CpufreqPatch) (Cpufreq, error) {
	if p.Governor == nil && p.MinKHz == nil && p.MaxKHz == nil {
		return r.Cpufreq(ctx), nil
	}
	available := listOf(r.read(cpufreqBase + "/scaling_available_governors"))
	if p.Governor != nil {
		ok := false
		for _, g := range available {
			if g == *p.Governor {
				ok = true
				break
			}
		}
		if !ok {
			return Cpufreq{}, fmt.Errorf("governor not available: %s", *p.Governor)
		}
	}
	cpuMin := intOf(r.read(cpufreqBase+"/cpuinfo_min_freq"), 0)
	cpuMax := intOf(r.read(cpufreqBase+"/cpuinfo_max_freq"), 0)
	if p.MinKHz != nil && (cpuMin == 0 || *p.MinKHz < cpuMin || *p.MinKHz > cpuMax) {
		return Cpufreq{}, fmt.Errorf("min frequency out of range: %d", *p.MinKHz)
	}
	if p.MaxKHz != nil && (cpuMax == 0 || *p.MaxKHz < cpuMin || *p.MaxKHz > cpuMax) {
		return Cpufreq{}, fmt.Errorf("max frequency out of range: %d", *p.MaxKHz)
	}
	if p.MinKHz != nil && p.MaxKHz != nil && *p.MinKHz > *p.MaxKHz {
		return Cpufreq{}, fmt.Errorf("min frequency exceeds max")
	}
	oldGov := r.read(cpufreqBase + "/scaling_governor")
	oldMin := r.read(cpufreqBase + "/scaling_min_freq")
	oldMax := r.read(cpufreqBase + "/scaling_max_freq")
	// 节名随固件版本而异（NL68K 为 cpufreq.cpufreq，旧模板为 settings）。
	secName := "settings"
	if m, err := r.uci(ctx, "cpufreq"); err == nil {
		if _, ok := m["cpufreq"]; ok {
			secName = "cpufreq"
		} else {
			for name, sec := range m {
				if sec["__type"] == "settings" {
					secName = name
					break
				}
			}
		}
	}
	prefix := "cpufreq." + secName + "."
	var sets []string
	if p.Governor != nil {
		sets = append(sets, prefix+"governor0="+*p.Governor)
	}
	if p.MinKHz != nil {
		sets = append(sets, fmt.Sprintf("%sminfreq0=%d", prefix, *p.MinKHz))
	}
	if p.MaxKHz != nil {
		sets = append(sets, fmt.Sprintf("%smaxfreq0=%d", prefix, *p.MaxKHz))
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, kv := range sets {
		if _, err := r.run(ctx, "uci", "-q", "set", kv); err != nil {
			return Cpufreq{}, fmt.Errorf("uci set failed: %w", err)
		}
	}
	if _, err := r.run(ctx, "uci", "-q", "commit", "cpufreq"); err != nil {
		return Cpufreq{}, fmt.Errorf("uci commit failed: %w", err)
	}
	restore := func() {
		if oldMin != "" {
			_ = r.writeFile(cpufreqBase+"/scaling_min_freq", []byte(oldMin), 0o644)
		}
		if oldMax != "" {
			_ = r.writeFile(cpufreqBase+"/scaling_max_freq", []byte(oldMax), 0o644)
		}
		if oldGov != "" {
			_ = r.writeFile(cpufreqBase+"/scaling_governor", []byte(oldGov), 0o644)
		}
	}
	if p.MinKHz != nil {
		if err := r.writeFile(cpufreqBase+"/scaling_min_freq", []byte(fmt.Sprint(*p.MinKHz)), 0o644); err != nil {
			restore()
			return Cpufreq{}, fmt.Errorf("write min freq failed: %w", err)
		}
	}
	if p.MaxKHz != nil {
		if err := r.writeFile(cpufreqBase+"/scaling_max_freq", []byte(fmt.Sprint(*p.MaxKHz)), 0o644); err != nil {
			restore()
			return Cpufreq{}, fmt.Errorf("write max freq failed: %w", err)
		}
	}
	if p.Governor != nil {
		if err := r.writeFile(cpufreqBase+"/scaling_governor", []byte(*p.Governor), 0o644); err != nil {
			restore()
			return Cpufreq{}, fmt.Errorf("write governor failed: %w", err)
		}
	}
	return r.Cpufreq(ctx), nil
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
