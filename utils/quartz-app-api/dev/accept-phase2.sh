#!/usr/bin/env bash
# Phase 2 只读验收：device.* / diagnostics.* / wifi.scan / system.processes / firmware.status。
#
# 用法：API=https://192.168.1.1/ubus ROUTER_PASS=quartz ./dev/accept-phase2.sh
# 不调用任何写方法；结束时 logout 本脚本创建的设备。
set -uo pipefail

API="${API:-https://127.0.0.1:8443/ubus}"
PASSWD="${ROUTER_PASS:-quartz}"
SID0="00000000000000000000000000000000"
HERE="$(cd "$(dirname "$0")" && pwd)"
LOG="$HERE/accept-phase2-$(date +%Y%m%d-%H%M%S).log"
PASS=0; FAIL=0
ck() { if [ "$2" -eq 0 ]; then echo "PASS  $1"; PASS=$((PASS+1)); else echo "FAIL  $1"; FAIL=$((FAIL+1)); fi; }
call() { curl -sk --max-time 25 "$API" -H 'Content-Type: application/json' \
	-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"call\",\"params\":[\"$SID0\",\"$1\",\"$2\",$3]}"; }
jget() { python3 -c '
import sys, json
d = json.load(sys.stdin)
try: d = d["result"][1]
except Exception: print(""); raise SystemExit
for k in sys.argv[1:]:
    if isinstance(d, dict): d = d.get(k)
    elif isinstance(d, list): d = d[int(k)] if int(k) < len(d) else None
    else: d = None
print("" if d is None else d)' "$@"; }
has() { printf '%s' "$1" | grep -q "$2"; }

exec > >(tee "$LOG") 2>&1
echo "== Phase 2 只读验收（$(date -Iseconds)）=="

OUT=$(call quartz-app-api login "{\"username\":\"root\",\"password\":\"$PASSWD\",\"device_name\":\"accept-phase2\"}")
TOK=$(printf '%s' "$OUT" | jget access_token)
DEV=$(printf '%s' "$OUT" | jget device_id)
ck "登录" $([ -n "$TOK" ] && echo 0 || echo 1)
if [ -z "$TOK" ]; then echo "登录失败，终止"; exit 1; fi

OUT=$(call quartz-app-api device.caps "{\"access_token\":\"$TOK\"}")
ck "device.caps 返回 screen" $(has "$OUT" '"screen"' && echo 0 || echo 1)
ck "device.caps 返回 fan" $(has "$OUT" '"fan"' && echo 0 || echo 1)
ck "device.caps 返回 cpufreq" $(has "$OUT" '"cpufreq"' && echo 0 || echo 1)

OUT=$(call quartz-app-api device.screen.get "{\"access_token\":\"$TOK\"}")
ck "screen.get supported" $(has "$OUT" '"supported":true' && echo 0 || echo 1)
ck "screen.get brightness" $(has "$OUT" '"brightness"' && echo 0 || echo 1)

OUT=$(call quartz-app-api device.fan.get "{\"access_token\":\"$TOK\"}")
ck "fan.get pwm" $(has "$OUT" '"pwm"' && echo 0 || echo 1)
ck "fan.get pwm_max" $(has "$OUT" '"pwm_max"' && echo 0 || echo 1)

OUT=$(call quartz-app-api device.cpufreq.get "{\"access_token\":\"$TOK\"}")
ck "cpufreq.get governor" $(has "$OUT" '"governor"' && echo 0 || echo 1)
ck "cpufreq.get available" $(has "$OUT" '"available_governors"' && echo 0 || echo 1)

OUT=$(call quartz-app-api diagnostics.ping "{\"access_token\":\"$TOK\",\"host\":\"127.0.0.1\",\"count\":1,\"timeout\":1}")
ck "diagnostics.ping exit 0" $(has "$OUT" '"exit_code":0' && echo 0 || echo 1)
ck "diagnostics.ping output" $(has "$OUT" 'PING 127.0.0.1' && echo 0 || echo 1)

OUT=$(call quartz-app-api diagnostics.traceroute "{\"access_token\":\"$TOK\",\"host\":\"127.0.0.1\",\"max_hops\":1}")
ck "diagnostics.traceroute output" $(has "$OUT" 'traceroute to 127.0.0.1' && echo 0 || echo 1)

OUT=$(call quartz-app-api diagnostics.nslookup "{\"access_token\":\"$TOK\",\"host\":\"localhost\"}")
ck "diagnostics.nslookup output" $(has "$OUT" 'Name:' && echo 0 || echo 1)

OUT=$(call quartz-app-api wifi.scan "{\"access_token\":\"$TOK\"}")
ck "wifi.scan device" $(has "$OUT" '"device"' && echo 0 || echo 1)
ck "wifi.scan cells" $(has "$OUT" '"cells"' && echo 0 || echo 1)

OUT=$(call quartz-app-api system.processes "{\"access_token\":\"$TOK\"}")
ck "system.processes count" $(has "$OUT" '"count"' && echo 0 || echo 1)
ck "system.processes list" $(has "$OUT" '"processes"' && echo 0 || echo 1)

OUT=$(call quartz-app-api firmware.status "{\"access_token\":\"$TOK\"}")
ck "firmware.status description" $(has "$OUT" '"description"' && echo 0 || echo 1)
ck "firmware.status target" $(has "$OUT" '"target"' && echo 0 || echo 1)

call quartz-app-api logout "{\"access_token\":\"$TOK\",\"device_id\":\"$DEV\"}" >/dev/null
echo "== 结果：PASS=$PASS FAIL=$FAIL =="
[ "$FAIL" -eq 0 ]
