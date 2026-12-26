// quartz-app-api — QuartzWrt 专属 App API（rpcd exec 插件，WP-5）。
//
// 设计规范: docs/DESIGN.md v1.0（定案）
// 数据契约: luci-app-dashboard/docs/AGGREGATE-API.md（冻结 v1，本插件为代理透传）
//
// rpcd exec 插件协议（DESIGN §1.1）：
//
//	quartz-app-api list              → stdout 输出方法表 JSON（rpcd 启动时注册）
//	quartz-app-api call <method>     → stdin 读参数 JSON，stdout 输出单个 JSON 对象
//
// 注意：stdout 必须是纯 JSON（任何杂散输出会破坏解析）；stderr 被 rpcd 吞掉，
// 审计统一走 logd（internal/audit）。方法级错误一律 in-band（envelope）。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-app-api/internal/actions"
	"github.com/quartzwrt/quartz-app-api/internal/audit"
	"github.com/quartzwrt/quartz-app-api/internal/auth"
	"github.com/quartzwrt/quartz-app-api/internal/config"
	"github.com/quartzwrt/quartz-app-api/internal/cronfile"
	"github.com/quartzwrt/quartz-app-api/internal/daemonfwd"
	"github.com/quartzwrt/quartz-app-api/internal/device"
	"github.com/quartzwrt/quartz-app-api/internal/diagnostics"
	"github.com/quartzwrt/quartz-app-api/internal/envelope"
	"github.com/quartzwrt/quartz-app-api/internal/firmware"
	"github.com/quartzwrt/quartz-app-api/internal/hostinfo"
	"github.com/quartzwrt/quartz-app-api/internal/pkgs"
	"github.com/quartzwrt/quartz-app-api/internal/processes"
	"github.com/quartzwrt/quartz-app-api/internal/ratelimit"
	"github.com/quartzwrt/quartz-app-api/internal/store"
	"github.com/quartzwrt/quartz-app-api/internal/ubusfwd"
	"github.com/quartzwrt/quartz-app-api/internal/uciconf"
	"github.com/quartzwrt/quartz-app-api/internal/wifi"
)

// version/release 经 -ldflags -X 注入（Makefile GO_PKG_LDFLAGS_X；main 包符号名）。
var (
	version = "dev"
	release = "1"
)

// pluginTimeout 单次插件调用默认预算（远低于 rpcd exec 默认 120s，DESIGN §4.4）。
const pluginTimeout = 10 * time.Second

func main() {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Printf("quartz-app-api %s-%s\n", version, release)
			return
		case "list":
			emit(methodList())
			return
		case "call":
			if len(os.Args) < 3 {
				emit(envelope.Err(envelope.E(envelope.CodeBadRequest, "missing method")))
				return
			}
			emit(dispatch(os.Args[2], readArgs()))
			return
		}
	}
	fmt.Fprintln(os.Stderr, "usage: quartz-app-api list | call <method> | --version")
	os.Exit(1)
}

// methodList rpcd 注册用方法表（键=方法名，值=参数名→类型；类型仅作 ubus 签名展示）。
func methodList() map[string]any {
	return map[string]any{
		"info":     map[string]any{},
		"login":    map[string]any{"username": "string", "password": "string", "device_name": "string", "client_ip": "string"},
		"refresh":  map[string]any{"device_id": "string", "refresh_token": "string"},
		"logout":   map[string]any{"device_id": "string", "refresh_token": "string"},
		"status":   map[string]any{"access_token": "string"},
		"action":   map[string]any{"access_token": "string", "action": "string", "args": map[string]any{}},
		"devices":  map[string]any{"access_token": "string"},
		"revoke":   map[string]any{"access_token": "string", "device_id": "string"},
		"packages": map[string]any{"access_token": "string", "scope": "string", "query": "string", "page": "Integer", "per_page": "Integer"},
		// 配置面（W6.10；注册表按节完整声明，见 internal/uciconf）
		"config.read":     map[string]any{"access_token": "string", "config": "string", "section": "string", "option": "string"},
		"config.write":    map[string]any{"access_token": "string", "config": "string", "section": "string", "option": "string", "value": map[string]any{}},
		"config.changes":  map[string]any{"access_token": "string", "config": "string"},
		"config.revert":   map[string]any{"access_token": "string", "config": "string"},
		"config.apply":    map[string]any{"access_token": "string", "rollback": "Boolean", "timeout": "Integer"},
		"config.confirm":  map[string]any{"access_token": "string"},
		"config.rollback": map[string]any{"access_token": "string"},
		"config.add":      map[string]any{"access_token": "string", "config": "string", "section_type": "string", "values": map[string]any{}},
		"config.delete":   map[string]any{"access_token": "string", "config": "string", "section": "string"},
		"config.status":   map[string]any{"access_token": "string"},
		"config.reauth":   map[string]any{"access_token": "string", "password": "string"},
		// 计划任务（W6.11；非 UCI：固定 /etc/crontabs/root）
		"cron.read":  map[string]any{"access_token": "string"},
		"cron.write": map[string]any{"access_token": "string", "content": "string"},
		// 设备只读状态（Phase 2 M0；UCI + sysfs，不写）
		"device.caps":             map[string]any{"access_token": "string"},
		"device.screen.get":       map[string]any{"access_token": "string"},
		"device.fan.get":          map[string]any{"access_token": "string"},
		"device.cpufreq.get":      map[string]any{"access_token": "string"},
		"device.screen.set":       map[string]any{"access_token": "string", "brightness": "Integer", "theme": "string", "rotate": "Integer", "pages": "Array"},
		"device.fan.set":          map[string]any{"access_token": "string", "enabled": "Boolean", "start_temp": "Integer", "full_speed_temp": "Integer", "start_speed": "Integer", "max_speed": "Integer", "hysteresis": "Integer", "interval": "Integer", "temp_sources": "Array"},
		"device.cpufreq.set":      map[string]any{"access_token": "string", "governor": "string", "min_khz": "Integer", "max_khz": "Integer"},
		"diagnostics.ping":        map[string]any{"access_token": "string", "host": "string", "count": "Integer", "timeout": "Integer"},
		"diagnostics.traceroute":  map[string]any{"access_token": "string", "host": "string", "max_hops": "Integer"},
		"diagnostics.nslookup":    map[string]any{"access_token": "string", "host": "string", "server": "string"},
		"diagnostics.bufferbloat": map[string]any{"access_token": "string"},
		"wifi.scan":               map[string]any{"access_token": "string", "device": "string"},
		"wifi.status":             map[string]any{"access_token": "string"},
		"system.processes":        map[string]any{"access_token": "string"},
		"firmware.status":         map[string]any{"access_token": "string"},
		"firmware.ota_check":      map[string]any{"access_token": "string"},
	}
}

// readArgs 读 stdin 参数（rpcd 注入的 ubus_rpc_session 等未知键一律忽略）。
func readArgs() map[string]any {
	b, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	m := map[string]any{}
	if len(b) > 0 {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m
}

// emit 输出单个 JSON 对象（stdout 唯一出口）。
// asMap 把 device.* 的结构体转成 envelope.OK 需要的 map（字段名走 json tag）。
func asMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

func emit(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(`{"ok":false,"api":1,"error":{"code":"internal","message":"marshal failed"}}`)
	}
	_, _ = os.Stdout.Write(append(b, '\n'))
}

func str(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return ""
}

// stringSlice 接受 JSON 数组（[]any / []string）并逐项要求字符串。
func stringSlice(v any) ([]string, bool) {
	switch a := v.(type) {
	case []string:
		return a, true
	case []any:
		out := make([]string, 0, len(a))
		for _, item := range a {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// intOf 读整型参数（JSON 反序列化为 float64；缺省 0 交由层内默认值处理）。
func intOf(args map[string]any, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

// budget 每方法超时预算（DESIGN §4.4 v1.1）。packages.* 动作由 pkgs 内部
// 细分（refresh 45s / upgrade|remove 50s），外层各留 2s 余量；结果仍须落在
// uhttpd app 实例 script_timeout=60s 的单次 /ubus 调用窗口内。
func budget(method string, args map[string]any) time.Duration {
	switch method {
	case "packages":
		return pkgs.QueryTimeout + 2*time.Second
	case "action":
		if strings.HasPrefix(str(args, "action"), "packages.") {
			return pkgs.ActionTimeout + 2*time.Second
		}
	case "diagnostics.ping", "diagnostics.traceroute", "diagnostics.nslookup", "wifi.scan":
		return 20 * time.Second
	case "diagnostics.bufferbloat":
		return 45 * time.Second
	case "firmware.ota_check":
		return 30 * time.Second
	}
	return pluginTimeout
}

// dispatch 方法分派（panic 兜底为 internal 信封；始终 exit 0）。
func dispatch(method string, args map[string]any) (resp map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			resp = envelope.Err(envelope.ED(envelope.CodeInternal, "internal error", fmt.Sprint(r)))
		}
	}()

	cfg := config.Load()
	svc := auth.New(
		store.New(store.DefaultDir),
		ratelimit.New("", ratelimit.Config{Fails: cfg.LoginFails, Base: cfg.LockoutBase}),
		cfg,
		validateCredentials,
	)
	svc.Router = hostinfo.Info
	// 配置面（W6.10）：login 时开启一条保留的管理员会话（uci 写入与
	// apply/confirm 必须同会话；app-api 每次调用是新进程 → sid 持久在设备记录），
	// logout/revoke 时销毁，不留残余。
	svc.OpenSession = openConfigSession
	svc.SessionCloser = destroySession

	// 每方法预算（DESIGN §4.4 v1.1）：默认 10s；packages 读 20s；packages.*
	// 动作由 pkgs 包内部按操作细分（refresh 45s / upgrade|remove 50s），
	// 外层再留余量。上限受 uhttpd app 实例 /ubus 单次调用 60s 约束（源码核实）。
	ctx, cancel := context.WithTimeout(context.Background(), budget(method, args))
	defer cancel()

	switch method {
	// 配置面（W6.10「路由器 tab」）：读走注册表白名单；写/apply/confirm/revert
	// 需设备的管理员会话（login 时开启并持久化）。
	case "config.read":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		mgr := uciconf.New(deviceConfigSID)
		v, ce := mgr.Read(str(args, "config"), str(args, "section"), str(args, "option"))
		if ce != nil {
			return envelope.Err(ce)
		}
		return envelope.OK(map[string]any{
			"config": str(args, "config"), "section": str(args, "section"),
			"option": str(args, "option"), "value": v,
		})

	case "config.status":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(configSessionStatus(dev))

	// 配置会话自愈：已配对的设备用 root 密码换一条新的 rpcd 会话，
	// 不重发令牌、不删除配对。失败与登录共用全局限速，避免爆破。
	case "config.reauth":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		password := str(args, "password")
		if strings.TrimSpace(password) == "" {
			return envelope.Err(envelope.E(envelope.CodeBadRequest, "password required"))
		}
		now := time.Now()
		if locked, retry := svc.Limiter.Check(ratelimit.GlobalKey, now); locked {
			_ = retry
			return envelope.Err(envelope.E(envelope.CodeRateLimited, "too many failed attempts"))
		}
		sid, exp, err := openConfigSession(ctx, "root", password)
		if err != nil {
			_ = svc.Limiter.Fail(ratelimit.GlobalKey, now)
			audit.Logf("config reauth fail device=%s err=%v", dev.ID, err)
			return envelope.Err(envelope.E(envelope.CodeInvalidCredentials, "invalid credentials"))
		}
		_ = svc.Limiter.Reset(ratelimit.GlobalKey, now)
		if _, uerr := svc.Store.Update(func(st *store.State) error {
			d := st.Find(dev.ID)
			if d == nil {
				return errors.New("unknown device")
			}
			d.ConfigSID = sid
			d.ConfigSIDExp = exp
			return nil
		}); uerr != nil {
			return envelope.Err(envelope.ED(envelope.CodeInternal, "state write failed", uerr.Error()))
		}
		audit.Logf("config reauth device=%s", dev.ID)
		dev.ConfigSID = sid
		dev.ConfigSIDExp = exp
		return envelope.OK(configSessionStatus(dev))

	case "config.write", "config.revert", "config.changes", "config.apply", "config.confirm", "config.rollback", "config.add", "config.delete":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		mgr := uciconf.New(deviceConfigSID)
		var res map[string]any
		var ce *envelope.Error
		switch method {
		case "config.write":
			res, ce = mgr.Write(dev.ID, str(args, "config"), str(args, "section"), str(args, "option"), args["value"])
		case "config.revert":
			res, ce = mgr.Revert(dev.ID, str(args, "config"))
		case "config.changes":
			res, ce = mgr.Changes(dev.ID, str(args, "config"))
		case "config.apply":
			rollback := true
			if b, ok := args["rollback"].(bool); ok {
				rollback = b
			}
			timeout := 0
			if n, ok := args["timeout"].(float64); ok {
				timeout = int(n)
			}
			res, ce = mgr.Apply(dev.ID, timeout, rollback)
		case "config.confirm":
			res, ce = mgr.Confirm(dev.ID)
		case "config.rollback":
			res, ce = mgr.Rollback(dev.ID)
		case "config.add":
			values, _ := args["values"].(map[string]any)
			res, ce = mgr.Add(dev.ID, str(args, "config"), str(args, "section_type"), values)
		case "config.delete":
			res, ce = mgr.Delete(dev.ID, str(args, "config"), str(args, "section"))
		}
		if ce != nil {
			return envelope.Err(ce)
		}
		return envelope.OK(res)

	case "cron.read":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		f, ce := cronfile.Read(cronfile.Path)
		if ce != nil {
			return envelope.Err(ce)
		}
		return envelope.OK(map[string]any{"path": f.Path, "content": f.Content, "exists": f.Exists})

	case "cron.write":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		n, lines, ce := cronfile.Write(cronfile.Path, str(args, "content"))
		if ce != nil {
			return envelope.Err(ce)
		}
		audit.Logf("cron write bytes=%d lines=%d device=%s", n, lines, dev.ID)
		return envelope.OK(map[string]any{"path": cronfile.Path, "bytes": n, "lines": lines})

	case "device.screen.set":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		patch := device.ScreenPatch{}
		var changed []string
		if _, ok := args["brightness"]; ok {
			b := intOf(args, "brightness")
			patch.Brightness = &b
			changed = append(changed, fmt.Sprintf("brightness=%d", b))
		}
		if _, ok := args["theme"]; ok {
			th := str(args, "theme")
			patch.Theme = &th
			changed = append(changed, "theme="+th)
		}
		if _, ok := args["rotate"]; ok {
			r := intOf(args, "rotate")
			patch.Rotate = &r
			changed = append(changed, fmt.Sprintf("rotate=%d", r))
		}
		if v, ok := args["pages"]; ok {
			arr, ok := v.([]any)
			if !ok {
				return envelope.Err(envelope.E(envelope.CodeBadRequest, "pages must be array"))
			}
			pages := make([]string, 0, len(arr))
			for _, it := range arr {
				page, ok := it.(string)
				if !ok {
					return envelope.Err(envelope.E(envelope.CodeBadRequest, "page must be string"))
				}
				pages = append(pages, page)
			}
			patch.Pages = pages
			changed = append(changed, "pages="+strings.Join(pages, ","))
		}
		if len(changed) == 0 {
			return envelope.Err(envelope.E(envelope.CodeBadRequest, "no screen field"))
		}
		s, err := device.New().SetScreen(ctx, patch)
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeActionFailed, "screen set failed", err.Error()))
		}
		audit.Logf("device screen set %s device=%s", strings.Join(changed, ","), dev.ID)
		return envelope.OK(asMap(s))

	case "device.fan.set":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		patch := device.FanPatch{}
		var changed []string
		if v, ok := args["enabled"]; ok {
			b, _ := v.(bool)
			patch.Enabled = &b
			changed = append(changed, fmt.Sprintf("enabled=%v", b))
		}
		for _, f := range []struct {
			name string
			dst  **int
		}{
			{"start_temp", &patch.StartTemp},
			{"full_speed_temp", &patch.FullSpeedTemp},
			{"start_speed", &patch.StartSpeed},
			{"max_speed", &patch.MaxSpeed},
			{"hysteresis", &patch.Hysteresis},
			{"interval", &patch.Interval},
		} {
			if _, ok := args[f.name]; !ok {
				continue
			}
			n := intOf(args, f.name)
			*f.dst = &n
			changed = append(changed, fmt.Sprintf("%s=%d", f.name, n))
		}
		if v, ok := args["temp_sources"]; ok {
			list, ok := stringSlice(v)
			if !ok {
				return envelope.Err(envelope.E(envelope.CodeBadRequest, "temp_sources must be an array of strings"))
			}
			patch.TempSources = &list
			changed = append(changed, fmt.Sprintf("temp_sources=%d", len(list)))
		}
		if len(changed) == 0 {
			return envelope.Err(envelope.E(envelope.CodeBadRequest, "no fan field"))
		}
		fan, err := device.New().SetFan(ctx, patch)
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeActionFailed, "fan set failed", err.Error()))
		}
		audit.Logf("device fan set %s device=%s", strings.Join(changed, ","), dev.ID)
		return envelope.OK(asMap(fan))

	case "device.cpufreq.set":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		patch := device.CpufreqPatch{}
		var changed []string
		if _, ok := args["governor"]; ok {
			g := str(args, "governor")
			patch.Governor = &g
			changed = append(changed, "governor="+g)
		}
		if _, ok := args["min_khz"]; ok {
			n := intOf(args, "min_khz")
			patch.MinKHz = &n
			changed = append(changed, fmt.Sprintf("min_khz=%d", n))
		}
		if _, ok := args["max_khz"]; ok {
			n := intOf(args, "max_khz")
			patch.MaxKHz = &n
			changed = append(changed, fmt.Sprintf("max_khz=%d", n))
		}
		if len(changed) == 0 {
			return envelope.Err(envelope.E(envelope.CodeBadRequest, "no cpufreq field"))
		}
		cpu, err := device.New().SetCpufreq(ctx, patch)
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeActionFailed, "cpufreq set failed", err.Error()))
		}
		audit.Logf("device cpufreq set %s device=%s", strings.Join(changed, ","), dev.ID)
		return envelope.OK(asMap(cpu))

	case "diagnostics.ping", "diagnostics.traceroute", "diagnostics.nslookup":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		d := diagnostics.New()
		var r diagnostics.Result
		var err error
		switch method {
		case "diagnostics.ping":
			count := intOf(args, "count")
			if count == 0 {
				count = 4
			}
			timeout := intOf(args, "timeout")
			if timeout == 0 {
				timeout = 3
			}
			r, err = d.Ping(ctx, str(args, "host"), count, timeout)
		case "diagnostics.traceroute":
			hops := intOf(args, "max_hops")
			if hops == 0 {
				hops = 12
			}
			r, err = d.Traceroute(ctx, str(args, "host"), hops)
		default:
			r, err = d.Nslookup(ctx, str(args, "host"), str(args, "server"))
		}
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeBadRequest, "diagnostics failed", err.Error()))
		}
		return envelope.OK(asMap(r))

	case "diagnostics.bufferbloat":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(asMap(diagnostics.New().Bufferbloat(ctx)))

	case "firmware.status":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(asMap(firmware.Status()))

	case "firmware.ota_check":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(asMap(firmware.OTACheck(ctx)))

	case "system.processes":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		r, err := processes.List(ctx)
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeActionFailed, "processes failed", err.Error()))
		}
		return envelope.OK(asMap(r))

	case "wifi.scan":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		r, err := wifi.New().Scan(ctx, str(args, "device"))
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeBadRequest, "wifi scan failed", err.Error()))
		}
		return envelope.OK(asMap(r))

	case "wifi.status":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(asMap(wifi.New().Status(ctx)))

	case "device.caps", "device.screen.get", "device.fan.get", "device.cpufreq.get":
		// Phase 2 M0：只读设备状态；能力/字段由 internal/device 探测。
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		d := device.New()
		switch method {
		case "device.caps":
			return envelope.OK(asMap(d.Caps(ctx)))
		case "device.screen.get":
			return envelope.OK(asMap(d.Screen(ctx)))
		case "device.fan.get":
			return envelope.OK(asMap(d.Fan(ctx)))
		default:
			return envelope.OK(asMap(d.Cpufreq(ctx)))
		}

	case "info":
		info := hostinfo.Info()
		info["features"] = []string{"status", "actions", "devices", "mdns", "packages", "bandix", "config", "cron", "device"}
		info["auth"] = []string{"password"}
		// 根口令是否已设（未设时 rpcd session.login 接受任意密码——
		// DESIGN v1.0.2 / WORKPLAN 坑位 #28；App 应在配对前提示）
		info["password_set"] = rootPasswordSet()
		return envelope.OK(info)

	case "login":
		p, e := svc.Login(ctx, str(args, "username"), str(args, "password"), str(args, "device_name"), str(args, "client_ip"))
		return reply(p, e)

	case "refresh":
		p, e := svc.Refresh(str(args, "device_id"), str(args, "refresh_token"))
		return reply(p, e)

	case "logout":
		p, e := svc.Logout(str(args, "device_id"), str(args, "refresh_token"))
		return reply(p, e)

	case "status":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		raw, err := daemonfwd.New(cfg.DaemonURL).Status(ctx)
		if err != nil {
			return envelope.Err(envelope.ED(envelope.CodeDataUnavailable, "daemon snapshot unavailable", err.Error()))
		}
		return envelope.OK(map[string]any{"snapshot": raw})

	case "action":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		actionID := str(args, "action")
		aargs := map[string]string{}
		if m, ok := args["args"].(map[string]any); ok {
			for k, v := range m {
				switch t := v.(type) {
				case string:
					aargs[k] = t
				case float64:
					// 数值参数（App 传 JSON number）：整数值转十进制串，
					// 小数丢弃（各动作校验器只接受整数/字符集白名单）
					if t == math.Trunc(t) && !math.IsInf(t, 0) {
						aargs[k] = strconv.FormatInt(int64(t), 10)
					}
				case bool:
					if t {
						aargs[k] = "1"
					} else {
						aargs[k] = "0"
					}
				}
			}
		}
		// 软件包动作（WP-5 扩展；同一 action 方法 + 白名单前缀路由）。
		if strings.HasPrefix(actionID, "packages.") {
			mgr := pkgs.New(store.DefaultDir)
			res, pe := mgr.Action(ctx, actionID, aargs["name"])
			if pe != nil {
				return envelope.Err(pe)
			}
			return envelope.OK(res)
		}
		// ubus 转发项（WP-5 §5 机制；条目显式注册，无任意透传）。
		if ubusfwd.Handles(actionID) {
			res, fe := ubusfwd.New().Execute(ctx, actionID, aargs)
			if fe != nil {
				return envelope.Err(fe)
			}
			return envelope.OK(res)
		}
		exec := actions.New("", whitelist(cfg))
		res, ae := exec.Do(ctx, actionID, aargs)
		if ae != nil {
			return envelope.Err(ae)
		}
		return envelope.OK(res)

	case "packages":
		if _, e := svc.Authenticate(str(args, "access_token")); e != nil {
			return envelope.Err(e)
		}
		mgr := pkgs.New(store.DefaultDir)
		pg, pe := mgr.List(ctx, str(args, "scope"), str(args, "query"), intOf(args, "page"), intOf(args, "per_page"))
		if pe != nil {
			return envelope.Err(pe)
		}
		return envelope.OK(map[string]any{
			"scope":    pg.Scope,
			"page":     pg.Page,
			"per_page": pg.PerPage,
			"total":    pg.Total,
			"pages":    pg.Pages,
			"items":    pg.Items,
		})

	case "devices":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		list, e := svc.ListDevices(dev.ID)
		if e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(map[string]any{"devices": list})

	case "revoke":
		dev, e := svc.Authenticate(str(args, "access_token"))
		if e != nil {
			return envelope.Err(e)
		}
		if e := svc.Revoke(dev.ID, str(args, "device_id")); e != nil {
			return envelope.Err(e)
		}
		return envelope.OK(map[string]any{})

	default:
		return envelope.Err(envelope.ED(envelope.CodeBadRequest, "unknown method", method))
	}
}

// reply 统一封装信封（auth 层全部方法返回**裸载荷**；错误已带信封）。
func reply(p map[string]any, e *envelope.Error) map[string]any {
	if e != nil {
		return envelope.Err(e)
	}
	if p == nil {
		p = map[string]any{}
	}
	return envelope.OK(p)
}

// whitelist 默认集 ∪ uci 追加项（config.WhitelistExtra）。
func whitelist(cfg config.Config) []string {
	out := append([]string{}, actions.DefaultWhitelist...)
	out = append(out, cfg.WhitelistExtra...)
	return out
}

// validateCredentials 生产凭据校验：rpcd session.login 探测 + 立即销毁
// （DESIGN §3.1：复用平台凭据机制，尊重密码变更；探测会话不留残余）。
//
// 前置：要求根口令已设置（DESIGN v1.0.2 / WORKPLAN 坑位 #28——shadow 空口令
// 时 rpcd 接受任意密码，会签发长效凭据，必须显式拒绝）。
func validateCredentials(ctx context.Context, username, password string) error {
	if username == "" || password == "" {
		return errors.New("empty credentials")
	}
	if !rootPasswordSet() {
		return errors.New("router password not set")
	}
	req, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		return err
	}
	out, err := ubusCommand(ctx, "call", "session", "login", string(req)).Output()
	if err != nil {
		return err
	}
	var resp struct {
		SID string `json:"ubus_rpc_session"`
	}
	if err := json.Unmarshal(out, &resp); err != nil || resp.SID == "" {
		return errors.New("login rejected")
	}
	destroy, _ := json.Marshal(map[string]string{"ubus_rpc_session": resp.SID})
	_ = ubusCommand(ctx, "call", "session", "destroy", string(destroy)).Run()
	return nil
}

// openConfigSession 开启配置面所需的**保留**会话（管理员凭据 → 全量 ACL）。
// 与 validateCredentials 的差别：不销毁；超时按配置面需要取长值（默认 12h）。
func openConfigSession(ctx context.Context, username, password string) (string, int64, error) {
	req, err := json.Marshal(map[string]any{"username": username, "password": password, "timeout": 43200})
	if err != nil {
		return "", 0, err
	}
	out, err := ubusCommand(ctx, "call", "session", "login", string(req)).Output()
	if err != nil {
		return "", 0, err
	}
	var resp struct {
		SID     string `json:"ubus_rpc_session"`
		Expires int64  `json:"expires"`
	}
	if err := json.Unmarshal(out, &resp); err != nil || resp.SID == "" {
		return "", 0, errors.New("config session rejected")
	}
	return resp.SID, time.Now().Unix() + resp.Expires, nil
}

// destroySession 销毁一条 rpcd 会话（logout/revoke 时调用）。
func destroySession(ctx context.Context, sid string) error {
	if sid == "" {
		return nil
	}
	req, _ := json.Marshal(map[string]string{"ubus_rpc_session": sid})
	return ubusCommand(ctx, "call", "session", "destroy", string(req)).Run()
}

// configSessionStatus 返回配置会话可用性（App 设置页与写面前置检查）。
func configSessionStatus(dev store.Device) map[string]any {
	now := time.Now().Unix()
	left := dev.ConfigSIDExp - now
	if left < 0 {
		left = 0
	}
	valid := dev.ConfigSID != "" && (dev.ConfigSIDExp == 0 || now < dev.ConfigSIDExp-60)
	return map[string]any{
		"valid":      valid,
		"expires_in": left,
	}
}

// deviceConfigSID 取设备持久化的配置会话 sid（过期视为不可用）。
func deviceConfigSID(deviceID string) string {
	st, err := store.New(store.DefaultDir).Load()
	if err != nil {
		return ""
	}
	d := st.Find(deviceID)
	if d == nil || d.ConfigSID == "" {
		return ""
	}
	if d.ConfigSIDExp > 0 && time.Now().Unix() >= d.ConfigSIDExp-60 {
		return ""
	}
	return d.ConfigSID
}

// rootPasswordSet 读 /etc/shadow 判断 root 口令（读失败时按"已设"放行，
// 以 session.login 结果为准）。
func rootPasswordSet() bool {
	b, err := os.ReadFile("/etc/shadow")
	if err != nil {
		return true
	}
	return auth.RootPasswordSet(string(b))
}

// ubusCommand 构造 ubus CLI 命令（PATH 查找，回退常见绝对路径——rpcd 子进程
// 环境 PATH 可能极简）。
func ubusCommand(ctx context.Context, args ...string) *exec.Cmd {
	p, err := exec.LookPath("ubus")
	if err != nil {
		for _, cand := range []string{"/bin/ubus", "/usr/bin/ubus", "/sbin/ubus"} {
			if _, serr := os.Stat(cand); serr == nil {
				p = cand
				break
			}
		}
	}
	if p == "" {
		p = "ubus"
	}
	return exec.CommandContext(ctx, p, args...)
}
