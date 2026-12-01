# quartz-modem-api (M4c)

Normalized, versioned modem contract for LuCI. Go rpcd exec plugin; ubus object
`quartz-modem-api`; no daemon, no JWT.

```
/usr/libexec/rpcd/quartz-modem-api   # binary; filename = ubus object name
```

## Methods (M1 + M2 + M3)

| Method | Args | Returns |
|---|---|---|
| `info` | — | `{api_version, modems:[{id,alias,model,state,path,network}]}` from `uci show qmodem` |
| `snapshot` | `{modem}` | `{api_version, updated, modem:{...}, errors[]}` |
| `signal` | `{modem}` | `{api_version, updated, modem_id, signal, cell_info, serving_cells, capabilities, errors[]}` |
| `config_get` | `{modem}` | `{dial, network_prefer, prefer_options, errors[]}`; secrets only as `password_set/pin_set` |
| `config_set` | `{modem, config}` | `{changed[], needs_redial}`; validated `uci batch`, no auto disconnect |
| `dial` | `{modem, action}` | qmodem result; `dial/hang/redial` |
| `network_set` | `{modem, prefer[]}` | `{prefer[]}`; qmodem `set_network_prefer` |
| `lockband_get` | `{modem}` | `{classes:[{name, available[], locked[], unrestricted}]}` |
| `lockband_set` | `{modem, class, bands[]}` | `{class, bands[]}`; qmodem `set_lockband` |
| `sms_list` | `{modem, limit, offset}` | `{mode, messages[], total}`; qmodem.sms list |
| `sms_sync` | `{modem}` | qmodem result; poll SIM into DB |
| `sms_send` | `{modem, recipient, content, conversation_contact}` | qmodem result; number/content validated |
| `sms_delete` | `{modem, ids[]}` | `{deleted, errors[]}` |
| `sms_mark_read` | `{modem, ids[]}` | `{marked, errors[]}` |
| `sms_storage_get` | `{modem}` | `{configured, mem1/2/3, slots}` parsed from `AT+CPMS` |
| `sms_config_get` | `{modem}` | `{mode, use_ubus, auto_delete, forwarding, poll_interval}` |
| `sms_modems` | — | `{modems[]}` |
| `diag_get` | `{modem}` | `{imei_masked, reboot_caps, disabled_features[], dns}` |
| `dial_log` | `{modem, lines}` | `{lines[], total}`; last 100 by default |
| `dial_log_clear` | `{modem}` | qmodem result; log only |
| `at_cfg` | `{modem}` | `{ports[], valid_ports[], using_port, commands[]}`; command suggestions |
| `at_send` | `{modem, port, command}` | `{status, command, output}`; port whitelist + AT prefix checks |
| `reboot` | `{modem, method}` | qmodem result; soft/hard capability gate |
| `imei_set` | `{modem, imei, confirm}` | `{imei_masked, reboot_required}`; 15 digits + last-4 confirm |
| `sim_slots` | `{modem}` | `{supported, slots[], current}`; 0-based |
| `sim_set_slot` | `{modem, slot}` | `{slot, previous, redial}`; qmodem auto-redials |
| `modems_available` | — | `{devices[]}` |
| `modems_scan` | `{type}` | `{code, message, output?}`; all/usb/pcie |
| `modem_remove` | `{modem}` | `{removed, updated}`; deletes UCI + stops instance |

`neighbors` is accepted by the `signal` signature but not fetched yet. System
reboot/IMEI/modem management are M4b.

## Envelope

```json
{"ok":true,"data":{...}}
{"ok":false,"error":{"code":"not_found","message":"modem not readable","detail":"8_1"}}
```

Partial failures stay in `data.errors[]`; a single optional block failure does
not blank the page.

## Write safety

- `config_set` accepts only the dial whitelist (APN/PDP/auth/username/password/PIN/DNS/metric/enable_dial/force_set_apn/use_ubus); unknown keys are ignored, invalid values return `invalid`.
- One `uci batch` under `flock /var/lock/qmodem-config.lock`, with `commit qmodem`; it never restarts the network or redials on its own.
- Passwords/PIN are write-only: reads expose `password_set/pin_set`, never the value; batch errors are reported without echoing input.
- `lockband_set` / `network_set` validate class/band/network values before calling qmodem; UI adds a second confirmation.
- `sms_send` validates the recipient (never guesses a country code) and content, then calls `qmodem.sms send`; the UI confirms recipient/content/cost first.
- `sms_delete` / `sms_mark_read` use DB ids, not list indexes; bulk operations are bounded and report partial failures.
- `sms_sync` polls the SIM into qmodem-smsd's local DB; plain `sms_list` does not auto-sync.
- `diag_get` masks the IMEI server-side (last 4 digits only); `dial_log_clear` does not touch the data connection.
- `at_send` accepts any `AT...` command (including CFUN/CGDCONT/lock/IMEI writes); it rejects non-AT input, control characters and oversized payloads, and requires the port to be in qmodem's valid list. The UI is responsible for the danger warning + confirmation.
- `reboot` checks qmodem's soft/hard capabilities; `imei_set` requires 15 digits and the last four digits of the current IMEI as confirmation.
- `sim_set_slot` switches the SIM and qmodem auto-redials; the UI warns about the interruption and offers switching back. `modem_remove` deletes the UCI section and stops that instance; never remove the only live modem without a recovery plan.

## Normalization (real-device driven)

- Fibocom NR bandwidth is already MHz; `100M` → `100` (no `/5`).
- Quectel `get_stats` counters are swapped to host view; Fibocom `netdev` is not.
- `sim_info.ISP` may be a PLMN (`46001`); mapped to 中国联通/移动/电信/广电.
- `sim_info` SIM Slot is 1-based; `get_sim_slot` is 0-based and only used as fallback.
- `get_mode` handles both `{"mode":"qmi"}` and `{"mode":{"qmi":"1",...}}`.
- `network_info` may omit ISP/CQI/AMBR/IP; absent fields are omitted, never faked.
- IPv4 fallback: netifd `network.interface.<section>` first, then `<network>`.
- Sensitive values (IMEI/IMSI/ICCID/SMS content) are never copied into logs or docs.
- `info.modems[].model` is the UCI `name` (e.g. `fm150-ae`); the selected modem's exact case comes from `snapshot.modem.model` (`FM150-AE`).
- `get_lockband` is normalized from both nested `{lockband:{LTE:{...}}}` and flat `{band_class,lock_band}` shapes; `unrestricted` means locked set equals all available bands.
- `qmodem.sms list` may return `messages`, `msg` or `received`; the adapter unifies them and accepts boolean fields as `true/"1"/1`.
- `sms_storage_get` parses `AT+CPMS` mem1/2/3 + used/total; absent capacity is omitted rather than faked.

## Build / test

```bash
cd src
go test ./...                         # unit tests incl. Quectel + FM150 real shapes
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/quartz-modem-api ./cmd/quartz-modem-api

# target package (in the Builder tree)
make package/quartz-modem-api/compile -j1
```

Real-device read-only check (NL68K, 2026-12-01):

```bash
echo '{"modem":"8_1"}' | ./quartz-modem-api call config_get
# → enabled/use_ubus/ipv4v6/metric 11/network_prefer 3G,4G,5G; no password values
echo '{"modem":"8_1"}' | ./quartz-modem-api call lockband_get
# → UMTS/LTE/NR classes, all bands selected (unrestricted)
echo '{"modem":"8_1","limit":5,"offset":0}' | ./quartz-modem-api call sms_list
# → mode database_poll + messages[]; only counts/keys were inspected on-device
echo '{"modem":"8_1"}' | ./quartz-modem-api call sms_storage_get
# → SM 0/50; no send/delete/mark_read was executed
echo '{"modem":"8_1"}' | ./quartz-modem-api call diag_get
# → masked IMEI + DNS + reboot caps
echo '{"modem":"8_1","lines":20}' | ./quartz-modem-api call dial_log
echo '{"modem":"8_1","port":"/dev/ttyUSB1","command":"AT+CGMM"}' | ./quartz-modem-api call at_send
# → FM150-AE; read-only query, no writes
```

Arch note: the package arch follows the build tree. NL68K is
`aarch64_generic`; a tree configured for H5000M (`aarch64_cortex-a53`) produces
a package apk that `apk` refuses on NL68K even though the Go binary runs. Build
the adapter in the rockchip/armv8 tree for NL68K releases.

## Layout

```
src/go.mod
src/cmd/quartz-modem-api/main.go        # rpcd exec protocol (list/call) + method dispatch
src/internal/model/model.go             # normalized contract
src/internal/qmodem/collect.go          # qmodem parsing/normalization
src/internal/qmodem/client.go           # ubus/uci/netifd/sysfs/daemon-series
src/internal/qmodem/config.go           # UCI config read/validate/batch write, lockband parse
src/internal/qmodem/actions.go          # dial/network prefer/lockband ubus calls
src/internal/qmodem/sms.go              # qmodem.sms list/send/storage/config
src/internal/qmodem/diag.go             # masked IMEI/DNS/dial log/AT console
src/internal/qmodem/sim_modems.go       # SIM slots, device inventory, scan/remove
src/internal/qmodem/collect_test.go     # Quectel + FM150 fixtures
src/internal/qmodem/config_test.go      # config/lockband validation tests
src/internal/qmodem/sms_test.go         # SMS number/content/storage tests
src/internal/qmodem/diag_test.go        # IMEI mask/AT allowlist/DNS tests
```
