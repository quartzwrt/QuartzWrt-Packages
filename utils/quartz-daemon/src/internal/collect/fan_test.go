package collect

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testFanConfig = `config fancontrol 'settings'
	option enabled '1'
	option start_temp '40'
	option full_speed_temp '75'
	option hysteresis '3'
	option interval '5'
	option max_speed '255'
`

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCollectFanMissingConfig(t *testing.T) {
	dir := t.TempDir()
	if got := collectFanFrom(filepath.Join(dir, "missing"), filepath.Join(dir, "status.json"), time.Unix(1000, 0)); got != nil {
		t.Fatalf("missing config should omit fan section, got %+v", got)
	}
}

func TestCollectFanDisabled(t *testing.T) {
	dir := t.TempDir()
	cfg := writeTestFile(t, dir, "fancontrol", "config fancontrol 'settings'\n\toption enabled '0'\n\toption start_temp '42'\n\toption full_speed_temp '78'\n\toption hysteresis '4'\n")
	status := writeTestFile(t, dir, "status.json", `{"v":1,"ts":1000,"running":true,"status":"running","pwm":100}`)
	got := collectFanFrom(cfg, status, time.Unix(1000, 0))
	if got == nil || !got.Available || got.Enabled || got.Running || got.Status != "disabled" {
		t.Fatalf("disabled fan = %+v", got)
	}
	if got.Curve == nil || got.Curve.StartC != 42 || got.Curve.FullC != 78 || got.Curve.Hysteresis != 4 {
		t.Fatalf("curve = %+v", got.Curve)
	}
	if got.PWM != nil || got.TempC != nil {
		t.Fatalf("disabled fan must not expose runtime values: %+v", got)
	}
}

func TestCollectFanRunning(t *testing.T) {
	dir := t.TempDir()
	cfg := writeTestFile(t, dir, "fancontrol", testFanConfig)
	status := writeTestFile(t, dir, "status.json", `{
		"v":1,"ts":1000,"running":true,"status":"running","fan_active":true,
		"temperature_c":54.2,"temperature_mc":54200,"driving_source":"cpu",
		"pwm":140,"pwm_max":255,"pwm_pct":54.9,"rpm":1808,"error":"","fault":"",
		"sources":[
			{"id":"cpu","kind":"cpu","name":"CPU / SoC","selected":true,"available":true,"temp_c":54.2,"driving":true},
			{"id":"modem:modem1","kind":"modem","name":"modem1","selected":true,"available":false,"temp_c":null,"driving":false},
			{"id":"wifi:mt7915_phy0","kind":"wifi","name":"mt7915_phy0","selected":false,"available":true,"temp_c":51.6,"driving":false},
			{"id":"wifi:x1","kind":"wifi","name":"x1","available":true,"temp_c":50},
			{"id":"wifi:x2","kind":"wifi","name":"x2","available":true,"temp_c":50},
			{"id":"wifi:x3","kind":"wifi","name":"x3","available":true,"temp_c":50},
			{"id":"wifi:x4","kind":"wifi","name":"x4","available":true,"temp_c":50},
			{"id":"wifi:x5","kind":"wifi","name":"x5","available":true,"temp_c":50},
			{"id":"wifi:x6","kind":"wifi","name":"x6","available":true,"temp_c":50}
		],
		"curve":{"start_c":42,"full_c":80,"hysteresis":4}
	}`)
	now := time.Unix(1010, 0)
	got := collectFanFrom(cfg, status, now)
	if got == nil || !got.Available || !got.Enabled || !got.Running || got.Status != "running" {
		t.Fatalf("running fan = %+v", got)
	}
	if got.PWM == nil || *got.PWM != 140 || got.PWMMax != 255 || got.PWMPct == nil || *got.PWMPct != 54.9 {
		t.Fatalf("pwm fields = %+v", got)
	}
	if got.RPM == nil || *got.RPM != 1808 || got.TempC == nil || *got.TempC != 54.2 {
		t.Fatalf("rpm/temp = %+v", got)
	}
	if got.DrivingSource != "cpu" || got.Fault != "" {
		t.Fatalf("driving/fault = %+v", got)
	}
	if got.Curve == nil || got.Curve.StartC != 42 || got.Curve.FullC != 80 || got.Curve.Hysteresis != 4 {
		t.Fatalf("runtime curve = %+v", got.Curve)
	}
	if len(got.Sensors) != 8 {
		t.Fatalf("sensors = %d, want cap 8", len(got.Sensors))
	}
	if !got.Sensors[0].Driving || got.Sensors[1].Available || got.Sensors[2].Selected {
		t.Fatalf("sensor mapping = %+v", got.Sensors)
	}
}

func TestCollectFanStaleOrInvalidRuntimeIsNotRunning(t *testing.T) {
	dir := t.TempDir()
	cfg := writeTestFile(t, dir, "fancontrol", testFanConfig)
	cases := []struct {
		name   string
		status string
		now    time.Time
	}{
		{"missing status", "", time.Unix(1000, 0)},
		{"stale", `{"v":1,"ts":900,"running":true,"status":"running","pwm":100}`, time.Unix(1000, 0)},
		{"invalid json", `{not-json`, time.Unix(1000, 0)},
		{"probe object", `{"v":0,"ts":1000,"running":false,"status":"probe","sources":[]}`, time.Unix(1000, 0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := filepath.Join(dir, "status-"+tc.name+".json")
			if tc.status != "" {
				if err := os.WriteFile(status, []byte(tc.status), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := collectFanFrom(cfg, status, tc.now)
			if got == nil || !got.Available || !got.Enabled || got.Running || got.Status != "not-running" {
				t.Fatalf("fan = %+v", got)
			}
			if got.PWM != nil || got.TempC != nil || got.Sensors != nil {
				t.Fatalf("stale runtime leaked fields: %+v", got)
			}
		})
	}
}

func TestCollectFanFailsafe(t *testing.T) {
	dir := t.TempDir()
	cfg := writeTestFile(t, dir, "fancontrol", testFanConfig)
	status := writeTestFile(t, dir, "status.json", `{
		"v":1,"ts":1000,"running":true,"status":"failsafe","fan_active":true,
		"temperature_c":null,"driving_source":"","pwm":255,"pwm_max":255,"rpm":null,
		"fault":"no-temperature-source",
		"sources":[{"id":"cpu","kind":"cpu","name":"CPU / SoC","selected":true,"available":false,"temp_c":null}]
	}`)
	got := collectFanFrom(cfg, status, time.Unix(1000, 0))
	if got == nil || !got.Running || got.Status != "failsafe" || got.Fault != "no-temperature-source" {
		t.Fatalf("failsafe fan = %+v", got)
	}
	if got.TempC != nil || got.DrivingSource != "" || got.PWM == nil || *got.PWM != 255 {
		t.Fatalf("failsafe fields = %+v", got)
	}
	if got.PWMPct == nil || *got.PWMPct != 100 {
		t.Fatalf("pwm_pct fallback = %+v", got.PWMPct)
	}
	if len(got.Sensors) != 1 || got.Sensors[0].Available || !got.Sensors[0].Selected {
		t.Fatalf("failsafe sensors = %+v", got.Sensors)
	}
}

func TestCollectFanPWMPctFallback(t *testing.T) {
	dir := t.TempDir()
	cfg := writeTestFile(t, dir, "fancontrol", testFanConfig)
	status := writeTestFile(t, dir, "status.json", `{"v":1,"ts":1000,"running":true,"status":"standby","pwm":0,"pwm_max":255}`)
	got := collectFanFrom(cfg, status, time.Unix(1000, 0))
	if got == nil || got.PWMPct == nil || *got.PWMPct != 0 {
		t.Fatalf("pwm_pct = %+v", got)
	}
}
