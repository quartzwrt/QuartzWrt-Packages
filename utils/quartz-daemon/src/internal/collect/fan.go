package collect

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-daemon/internal/snapshot"
)

// fancontrol 运行时文件在 /var/run（tmpfs），由 fancontrol 2.3+ 原子写入。
// 状态文件缺失/过期只表示服务未运行，不记入 errors（契约 §3.11）。
const (
	fanConfigPath = "/etc/config/fancontrol"
	fanStatusPath = "/var/run/fancontrol.status.json"
)

// collectFan 读取 fancontrol 的配置与最近一次运行态（纯文件读取，快车道）。
func collectFan(now time.Time) *snapshot.Fan {
	return collectFanFrom(fanConfigPath, fanStatusPath, now)
}

func collectFanFrom(configPath, statusPath string, now time.Time) *snapshot.Fan {
	configRaw, err := os.ReadFile(configPath)
	if err != nil {
		return nil // 未安装 fancontrol -> 整节省略，Dashboard 卡片隐藏
	}
	opts := parseFanUCI(string(configRaw))
	interval := fanIntOption(opts, "interval", 5)
	if interval < 1 || interval > 300 {
		interval = 5
	}
	curve := &snapshot.FanCurve{
		StartC:     fanIntOption(opts, "start_temp", 45),
		FullC:      fanIntOption(opts, "full_speed_temp", 85),
		Hysteresis: fanIntOption(opts, "hysteresis", 3),
	}
	fan := &snapshot.Fan{
		Available: true,
		Enabled:   fanBoolOption(opts, "enabled"),
		Curve:     curve,
	}
	if !fan.Enabled {
		fan.Status = "disabled"
		return fan
	}

	statusRaw, err := os.ReadFile(statusPath)
	if err != nil {
		fan.Status = "not-running"
		return fan
	}
	var rt fanRuntimeFile
	if err := json.Unmarshal(statusRaw, &rt); err != nil || rt.V < 1 || !rt.Running || rt.Ts <= 0 {
		fan.Status = "not-running"
		return fan
	}
	age := now.Unix() - rt.Ts
	// 与 rpcd 的 freshness 口径一致：3 个采样周期 + 10s；允许 30s 时钟回拨。
	maxAge := int64(interval*3 + 10)
	if age < -30 || age > maxAge {
		fan.Status = "not-running"
		return fan
	}

	fan.Running = true
	fan.Status = rt.Status
	if fan.Status == "" {
		fan.Status = "running"
	}
	fan.PWM = copyIntPtr(rt.PWM)
	fan.PWMMax = rt.PWMMax
	if fan.PWMMax <= 0 {
		fan.PWMMax = 255
	}
	fan.PWMPct = copyFloatPtr(rt.PWMPct)
	if fan.PWMPct == nil && fan.PWM != nil {
		pct := round1(float64(*fan.PWM) * 100 / float64(fan.PWMMax))
		fan.PWMPct = &pct
	}
	fan.RPM = copyIntPtr(rt.RPM)
	fan.TempC = copyFloatPtr(rt.TemperatureC)
	fan.DrivingSource = rt.DrivingSource
	fan.Fault = rt.Fault
	if rt.Curve != nil {
		fan.Curve = &snapshot.FanCurve{
			StartC:     rt.Curve.StartC,
			FullC:      rt.Curve.FullC,
			Hysteresis: rt.Curve.Hysteresis,
			StartPWM:   rt.Curve.StartPWM,
			MaxPWM:     rt.Curve.MaxPWM,
		}
	}
	for i, src := range rt.Sources {
		if i >= snapshot.MaxFanSensors {
			break
		}
		if src.ID == "" {
			continue
		}
		kind := src.Kind
		if kind == "" {
			kind = "unknown"
		}
		fan.Sensors = append(fan.Sensors, snapshot.FanSensor{
			ID:        src.ID,
			Kind:      kind,
			Name:      src.Name,
			TempC:     copyFloatPtr(src.TempC),
			Selected:  src.Selected,
			Available: src.Available,
			Driving:   src.Driving,
		})
	}
	return fan
}

type fanRuntimeFile struct {
	V             int                `json:"v"`
	Ts            int64              `json:"ts"`
	Running       bool               `json:"running"`
	Status        string             `json:"status"`
	TemperatureC  *float64           `json:"temperature_c"`
	PWM           *int               `json:"pwm"`
	PWMMax        int                `json:"pwm_max"`
	PWMPct        *float64           `json:"pwm_pct"`
	RPM           *int               `json:"rpm"`
	DrivingSource string             `json:"driving_source"`
	Fault         string             `json:"fault"`
	Sources       []fanRuntimeSource `json:"sources"`
	Curve         *fanRuntimeCurve   `json:"curve"`
}

type fanRuntimeSource struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	TempC     *float64 `json:"temp_c"`
	Selected  bool     `json:"selected"`
	Available bool     `json:"available"`
	Driving   bool     `json:"driving"`
}

type fanRuntimeCurve struct {
	StartC     int `json:"start_c"`
	FullC      int `json:"full_c"`
	Hysteresis int `json:"hysteresis"`
	StartPWM   int `json:"start_pwm"`
	MaxPWM     int `json:"max_pwm"`
}

// parseFanUCI 只解析本功能需要的 option 行；配置由 uci(1) 写出（option key 'value'）。
func parseFanUCI(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 || fields[0] != "option" {
			continue
		}
		out[fields[1]] = unquote(strings.Join(fields[2:], " "))
	}
	return out
}

func fanIntOption(opts map[string]string, key string, fallback int) int {
	raw, ok := opts[key]
	if !ok {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return v
}

func fanBoolOption(opts map[string]string, key string) bool {
	v := strings.ToLower(strings.TrimSpace(opts[key]))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func copyIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func copyFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	f := *v
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}
