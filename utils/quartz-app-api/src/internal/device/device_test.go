package device

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

type fake struct {
	uci   map[string]string
	files map[string]string
	globs map[string][]string
}

func (f *fake) reader() *Reader {
	return &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name != "uci" || len(args) < 3 {
				return nil, fmt.Errorf("unexpected run: %s %v", name, args)
			}
			cfg := args[2]
			out, ok := f.uci[cfg]
			if !ok {
				return nil, fmt.Errorf("uci: config not found: %s", cfg)
			}
			return []byte(out), nil
		},
		readFile: func(p string) ([]byte, error) {
			v, ok := f.files[p]
			if !ok {
				return nil, fmt.Errorf("file not found: %s", p)
			}
			return []byte(v), nil
		},
		glob: func(p string) ([]string, error) {
			return f.globs[p], nil
		},
	}
}

const screenUCI = `quartz-screen.main=screen
quartz-screen.main.enabled='1'
quartz-screen.main.brightness='80'
quartz-screen.main.theme='dark'
quartz-screen.main.rotate='180'
quartz-screen.main.interval='8'
quartz-screen.main.pages='overview' 'network' 'cellular' 'system'
quartz-screen.main.status_file='/var/run/quartz/status.json'
quartz-screen.night=night
quartz-screen.night.enabled='1'
quartz-screen.night.start='23:00'
quartz-screen.night.end='07:00'
`

const fanUCI = `fancontrol.settings=fancontrol
fancontrol.settings.enabled='1'
fancontrol.settings.start_temp='25'
fancontrol.settings.full_speed_temp='40'
fancontrol.settings.hysteresis='3'
fancontrol.settings.start_speed='64'
fancontrol.settings.max_speed='255'
fancontrol.settings.interval='5'
fancontrol.settings.temp_div='1000'
`

const cpufreqUCI = `cpufreq.cpufreq=settings
cpufreq.cpufreq.governor0='schedutil'
cpufreq.cpufreq.minfreq0='816000'
cpufreq.cpufreq.maxfreq0='1992000'
`

func allHardware() *fake {
	return &fake{
		uci: map[string]string{
			"quartz-screen": screenUCI,
			"fancontrol":    fanUCI,
			"cpufreq":       cpufreqUCI,
		},
		files: map[string]string{
			"/sys/devices/platform/pwm-fan/hwmon/hwmon2/pwm1":                  "135",
			"/sys/class/thermal/thermal_zone0/temp":                            "33125",
			"/sys/class/thermal/thermal_zone1/temp":                            "29444",
			"/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor":            "schedutil",
			"/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq":            "1800000",
			"/sys/devices/system/cpu/cpu0/cpufreq/scaling_available_governors": "ondemand powersave performance schedutil",
		},
		globs: map[string][]string{
			"/sys/devices/platform/pwm-fan/hwmon/hwmon*/pwm1": {"/sys/devices/platform/pwm-fan/hwmon/hwmon2/pwm1"},
			"/sys/class/thermal/thermal_zone*/temp": {
				"/sys/class/thermal/thermal_zone0/temp",
				"/sys/class/thermal/thermal_zone1/temp",
			},
		},
	}
}

func TestCapsAllSupported(t *testing.T) {
	c := allHardware().reader().Caps(context.Background())
	if !c.Screen.Supported || !c.Fan.Supported || !c.Cpufreq.Supported {
		t.Fatalf("caps = %+v, want all supported", c)
	}
}

func TestCapsNoHardware(t *testing.T) {
	c := (&fake{}).reader().Caps(context.Background())
	if c.Screen.Supported || c.Fan.Supported || c.Cpufreq.Supported {
		t.Fatalf("caps = %+v, want none", c)
	}
}

func TestScreen(t *testing.T) {
	s := allHardware().reader().Screen(context.Background())
	if !s.Supported || !s.Enabled || s.Brightness != 80 || s.Theme != "dark" || s.Rotate != 180 {
		t.Fatalf("screen = %+v", s)
	}
	if strings.Join(s.Pages, ",") != "overview,network,cellular,system" {
		t.Fatalf("pages = %v", s.Pages)
	}
	if !s.Night.Enabled || s.Night.Start != "23:00" || s.Night.End != "07:00" {
		t.Fatalf("night = %+v", s.Night)
	}
}

func TestFan(t *testing.T) {
	f := allHardware().reader().Fan(context.Background())
	if !f.Supported || !f.Enabled || f.PWM != 135 || f.PWMMax != 255 {
		t.Fatalf("fan = %+v", f)
	}
	if f.TempC != 33.125 {
		t.Fatalf("temp = %v, want 33.125", f.TempC)
	}
	if f.StartTemp != 25 || f.FullSpeedTemp != 40 || f.StartSpeed != 64 {
		t.Fatalf("curve = %+v", f)
	}
}

func TestCpufreq(t *testing.T) {
	c := allHardware().reader().Cpufreq(context.Background())
	if !c.Supported || c.Governor != "schedutil" || c.CurKHz != 1800000 {
		t.Fatalf("cpufreq = %+v", c)
	}
	// scaling_min/max 未提供时回退 UCI 配置。
	if c.MinKHz != 816000 || c.MaxKHz != 1992000 || c.ConfiguredBy != "cpufreq" {
		t.Fatalf("cpufreq config = %+v", c)
	}
	if len(c.Available) != 4 || c.Available[3] != "schedutil" {
		t.Fatalf("available = %v", c.Available)
	}
}

func TestParseUCI(t *testing.T) {
	m := parseUCI("cfg.sec=type\ncfg.sec.opt='a b'\n")
	if m["sec"]["__type"] != "type" || m["sec"]["opt"] != "a b" {
		t.Fatalf("parse = %+v", m)
	}
	if listOf("'a' 'b'") == nil || strings.Join(listOf("'a' 'b'"), ",") != "a,b" {
		t.Fatalf("listOf failed")
	}
}

func TestSetScreenBrightness(t *testing.T) {
	var calls [][]string
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if name == "uci" {
				return []byte(screenUCI), nil
			}
			return nil, nil
		},
		readFile: func(string) ([]byte, error) { return nil, fmt.Errorf("no file") },
		glob:     func(string) ([]string, error) { return nil, nil },
	}
	if _, err := r.SetScreenBrightness(context.Background(), 9); err == nil {
		t.Fatal("brightness 9 should fail")
	}
	s, err := r.SetScreenBrightness(context.Background(), 81)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Supported {
		t.Fatalf("screen not supported: %+v", s)
	}
	if len(calls) != 4 || calls[0][2] != "set" || calls[1][2] != "commit" || calls[2][0] != "/etc/init.d/quartz-screen" {
		t.Fatalf("calls = %v", calls)
	}
}

func TestSetScreenThemeRotate(t *testing.T) {
	var calls [][]string
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if name == "uci" && len(args) > 1 && args[1] == "show" {
				return []byte(screenUCI), nil
			}
			return nil, nil
		},
		readFile: func(string) ([]byte, error) { return nil, fmt.Errorf("no file") },
		glob:     func(string) ([]string, error) { return nil, nil },
	}
	theme, rotate := "light", 90
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Theme: &theme, Rotate: &rotate}); err != nil {
		t.Fatal(err)
	}
	joined := fmt.Sprint(calls)
	if !strings.Contains(joined, "quartz-screen.main.theme=light") ||
		!strings.Contains(joined, "quartz-screen.main.rotate=90") {
		t.Fatalf("calls = %v", calls)
	}

	badTheme, badRotate := "neon", 45
	calls = nil
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Theme: &badTheme}); err == nil {
		t.Fatal("bad theme should fail")
	}
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Rotate: &badRotate}); err == nil {
		t.Fatal("bad rotate should fail")
	}
	if len(calls) != 0 {
		t.Fatalf("validation must happen before run: %v", calls)
	}
}

func TestSetScreenPages(t *testing.T) {
	var calls [][]string
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if name == "uci" && len(args) > 1 && args[1] == "show" {
				return []byte(screenUCI), nil
			}
			return nil, nil
		},
		readFile: func(string) ([]byte, error) { return nil, fmt.Errorf("no file") },
		glob:     func(string) ([]string, error) { return nil, nil },
	}
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Pages: []string{"overview", "network"}}); err != nil {
		t.Fatal(err)
	}
	joined := fmt.Sprint(calls)
	if !strings.Contains(joined, "delete quartz-screen.main.pages") ||
		!strings.Contains(joined, "add_list quartz-screen.main.pages=overview") ||
		!strings.Contains(joined, "add_list quartz-screen.main.pages=network") {
		t.Fatalf("calls = %v", calls)
	}
	calls = nil
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Pages: []string{}}); err == nil {
		t.Fatal("empty pages should fail")
	}
	if _, err := r.SetScreen(context.Background(), ScreenPatch{Pages: []string{"overview", "bad"}}); err == nil {
		t.Fatal("bad page should fail")
	}
	if len(calls) != 0 {
		t.Fatalf("validation must happen before run: %v", calls)
	}
}

func TestSetFan(t *testing.T) {
	var calls [][]string
	var writes []string
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if name == "uci" && len(args) > 1 && args[1] == "show" {
				return []byte(fanUCI), nil
			}
			return nil, nil
		},
		readFile: func(p string) ([]byte, error) {
			switch p {
			case "/sys/devices/platform/pwm-fan/hwmon/hwmon2/pwm1":
				return []byte("135"), nil
			case "/sys/class/thermal/thermal_zone0/temp":
				return []byte("33125"), nil
			}
			return nil, fmt.Errorf("no file")
		},
		writeFile: func(p string, b []byte, _ os.FileMode) error {
			writes = append(writes, p+"="+string(b))
			return nil
		},
		glob: func(p string) ([]string, error) {
			if strings.Contains(p, "pwm1") {
				return []string{"/sys/devices/platform/pwm-fan/hwmon/hwmon2/pwm1"}, nil
			}
			return []string{"/sys/class/thermal/thermal_zone0/temp"}, nil
		},
	}
	start, max := 26, 200
	if _, err := r.SetFan(context.Background(), FanPatch{StartTemp: &start, MaxSpeed: &max}); err != nil {
		t.Fatal(err)
	}
	joined := fmt.Sprint(calls)
	if !strings.Contains(joined, "fancontrol.settings.start_temp=26") ||
		!strings.Contains(joined, "fancontrol.settings.max_speed=200") ||
		!strings.Contains(joined, "fancontrol restart") {
		t.Fatalf("calls = %v", calls)
	}
	bad := 20
	if _, err := r.SetFan(context.Background(), FanPatch{StartTemp: &bad, FullSpeedTemp: &bad}); err == nil {
		t.Fatal("full<=start should fail")
	}
}

func TestSetFanFailsafeOnRestartFailure(t *testing.T) {
	var writes []string
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "/etc/init.d/fancontrol" {
				return nil, fmt.Errorf("boom")
			}
			return nil, nil
		},
		readFile: func(string) ([]byte, error) { return nil, fmt.Errorf("no file") },
		writeFile: func(p string, b []byte, _ os.FileMode) error {
			writes = append(writes, p+"="+string(b))
			return nil
		},
		glob: func(p string) ([]string, error) {
			if strings.Contains(p, "pwm1") {
				return []string{"/pwm1"}, nil
			}
			return nil, nil
		},
	}
	max := 100
	if _, err := r.SetFan(context.Background(), FanPatch{MaxSpeed: &max}); err == nil {
		t.Fatal("restart failure should error")
	}
	if len(writes) != 1 || writes[0] != "/pwm1=255" {
		t.Fatalf("failsafe writes = %v", writes)
	}
}

func TestSetCpufreq(t *testing.T) {
	var calls [][]string
	var writes []string
	files := map[string]string{
		cpufreqBase + "/scaling_governor":            "schedutil",
		cpufreqBase + "/scaling_min_freq":            "816000",
		cpufreqBase + "/scaling_max_freq":            "1992000",
		cpufreqBase + "/scaling_available_governors": "ondemand powersave performance schedutil",
		cpufreqBase + "/cpuinfo_min_freq":            "408000",
		cpufreqBase + "/cpuinfo_max_freq":            "1992000",
	}
	r := &Reader{
		run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if name == "uci" && len(args) > 1 && args[1] == "show" {
				return []byte(cpufreqUCI), nil
			}
			return nil, nil
		},
		readFile: func(p string) ([]byte, error) {
			v, ok := files[p]
			if !ok {
				return nil, fmt.Errorf("no file")
			}
			return []byte(v), nil
		},
		writeFile: func(p string, b []byte, _ os.FileMode) error {
			writes = append(writes, p+"="+string(b))
			files[p] = string(b)
			return nil
		},
		glob: func(string) ([]string, error) { return nil, nil },
	}
	gov := "ondemand"
	if _, err := r.SetCpufreq(context.Background(), CpufreqPatch{Governor: &gov}); err != nil {
		t.Fatal(err)
	}
	joined := fmt.Sprint(calls)
	if !strings.Contains(joined, "cpufreq.cpufreq.governor0=ondemand") {
		t.Fatalf("calls = %v", calls)
	}
	if len(writes) != 1 || !strings.Contains(writes[0], "scaling_governor=ondemand") {
		t.Fatalf("writes = %v", writes)
	}
	bad := "turbo"
	if _, err := r.SetCpufreq(context.Background(), CpufreqPatch{Governor: &bad}); err == nil {
		t.Fatal("bad governor should fail")
	}
}
