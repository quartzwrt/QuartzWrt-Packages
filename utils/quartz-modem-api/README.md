# quartz-modem-api (0.2.2)

Normalized, versioned modem contract for LuCI. Go rpcd exec plugin; ubus object
`quartz-modem-api`; no daemon, no JWT.

```
/usr/libexec/rpcd/quartz-modem-api   # binary; filename = ubus object name
```

## Methods (0.2.2)

| Method | Args | Returns |
|---|---|---|
| `info` | — | `{api_version, modems:[{id,alias,model,state,path,network}]}` from `uci show qmodem` |
| `snapshot` | `{modem}` | `{api_version, updated, modem:{...}, errors[]}` |
| `signal` | `{modem}` | `{api_version, updated, modem_id, signal, cell_info, serving_cells, capabilities, errors[]}` |
| `neighbor_get` | `{modem}` | `{vendor, supported, unsupported_note?, neighbors[], lock?, boot_hook?, errors[]}`; explicit scan via `get_neighborcell` |
| `cell_lock_set` | `{modem, rat, pci, arfcn, band, scs, boot_hook}` | `{rat, pci, arfcn, band, scs_khz, boot_hook, reboot_required?, raw}`; ARFCN required, PCI optional |
| `cell_unlock` | `{modem}` | `{unlocked, boot_hook, reboot_required?, raw}`; clears the lock and boot hook |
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

Neighbor scans are an explicit long-running action (Quectel `AT+QENG="neighbourcell"`
can take tens of seconds), so they are not part of `snapshot` or `signal`.
`neighbor_get` also returns the current cell-lock state and qmodem's boot hook.

## Envelope

```json
{"ok":true,"data":{...}}
{"ok":false,"error":{"code":"not_found","message":"modem not readable","detail":"8_1"}}
```

Partial failures stay in `data.errors[]`; a single optional block failure does
not blank the page.

`modem not readable` means the adapter could not read anything from the `qmodem`
ubus object (not a modem fault). Check `ubus list qmodem` first: rpcd can lose a
plugin object across SIGHUP reloads (a reload signal interrupting the plugin's
method-list read makes rpcd drop it without retrying). rpcd is fixed by
`Builder config/patches/package/system/rpcd/patches/010-rpcd-plugin-load-race.patch`;
this package also ships `/etc/init.d/quartz-modem-api`, which reloads rpcd once
at boot if the object is missing.

## Write safety

- `config_set` accepts only the dial whitelist (APN/PDP/auth/username/password/PIN/DNS/metric/enable_dial/force_set_apn/use_ubus); unknown keys are ignored, invalid values return `invalid`.
- One `uci batch` under `flock /var/lock/qmodem-config.lock`, with `commit qmodem`; it never restarts the network or redials on its own.
- Passwords/PIN are write-only: reads expose `password_set/pin_set`, never the value; batch errors are reported without echoing input.
- `lockband_set` / `network_set` validate class/band/network values before calling qmodem; UI adds a second confirmation.
- `lockband_set` with an empty band list means "unrestricted/all"; on FM150 the vendor script maps it to `AT+GTACT=...,0` (automatic) because the firmware rejects a mixed UMTS+LTE+NR band list. The UI sends an empty list when every band is selected.
- `sms_send` validates the recipient (never guesses a country code) and content, then calls `qmodem.sms send`; the UI confirms recipient/content/cost first.
- `sms_delete` / `sms_mark_read` use DB ids, not list indexes; bulk operations are bounded and report partial failures.
- `sms_sync` polls the SIM into qmodem-smsd's local DB; plain `sms_list` does not auto-sync.
- `diag_get` masks the IMEI server-side (last 4 digits only); `dial_log_clear` does not touch the data connection.
- `at_send` accepts any `AT...` command (including CFUN/CGDCONT/lock/IMEI writes); it rejects non-AT input, control characters and oversized payloads, and requires the port to be in qmodem's valid list. The UI is responsible for the danger warning + confirmation.
- `reboot` checks qmodem's soft/hard capabilities; `imei_set` requires 15 digits and the last four digits of the current IMEI as confirmation.
- `cell_lock_set`/`cell_unlock` validate RAT (NR/LTE), PCI (NR ≤1007 / LTE ≤503), ARFCN range and SCS (kHz or index); an NR band may be supplied or is derived from the ARFCN via `BandFromNRARFCN()` (TS 38.104 ranges). The AT response is inspected for `ERROR`/`unsupported` so a rejected lock is not reported as success.
- Fibocom locks are verified after the write by re-reading `get_neighborcell`: a successful AT `OK` is not proof the lock engaged. If the reported lock does not match the request, the adapter clears the lock/boot hook and returns an error.
- FM150 (`89602.1000.00.03.07.17`) only actually applies **LTE** cell locks. NR locks return OK but stay inactive (status 0 before and after a modem reset); the 7-parameter V3.6.7 form (`...,<scs>,<nrband>`) returns ERROR. The adapter surfaces this as "did not report an active lock" instead of a false success. Its working GTCELLLOCK syntax is `AT+GTCELLLOCK=<mode>,<rat>,<type>,<earfcn>[,<PCI>]`.
- FM350 (MediaTek) uses `AT+EMMCHLCK` instead of GTCELLLOCK; the qmodem fork maps its status into the same `lockcell_status` shape. Locking returns `reboot_required: true` (the record is only applied after a modem reset); `cell_unlock` returns `reboot_required: false` because `EMMCHLCK=0` takes effect immediately.
- FM150 AT manual V3.6.7 §9.1.19 Note 3 says the cell lock is written to EFS and takes effect when the UE is reset. The adapter returns `reboot_required: true` for Fibocom locks and for FM150 unlocks so the UI can ask the user to reboot the modem.
- The same manual notes that **SA neighbour cell information is not supported** by the firmware; in SA mode `get_neighborcell` typically returns only the service cell. LTE/NSA can return neighbours. FM350 SA does return neighbours.
- MediaTek platform filtering: `lockband_get` drops the UMTS class and `config_get` drops the 3G preference option; `lockband_set UMTS` / `network_set 3G` are rejected server-side. The modem-reported band wins; the ARFCN fallback only fills gaps.
- `sim_set_slot` switches the SIM and qmodem auto-redials; the UI warns about the interruption and offers switching back. `modem_remove` deletes the UCI section and stops that instance; never remove the only live modem without a recovery plan.

## Normalization (real-device driven)

- Fibocom NR bandwidth is already MHz; `100M` → `100` (no `/5`). FM350 (MediaTek) reports `+GTCCINFO` bandwidth in 0.2 MHz units; the qmodem fork converts it (`500` → `100`) before the adapter sees it.
- Quectel `get_stats` counters are swapped to host view; Fibocom `netdev` is not.
- `sim_info.ISP` may be a PLMN (`46001`); mapped to 中国联通/移动/电信/广电. FM350 may return the name as UTF-16BE hex (`4E2D56FD8054901A`); `OperatorName()` decodes it before matching, and `sim.plmn` is derived from IMSI (MCC+MNC) or, when FM150 exposes no IMSI, from `sim_info.ISP` if it is already a 5/6-digit PLMN. The UI uses `sim.plmn` for the operator logo and APN suggestions, so the serving cell PLMN (which can differ on shared RAN) is not used. English/Fibocom names (`China Unicom`, `CHN-UNICOM`, `CHN-CMCC`, `China Telecom`, `China Broadnet`) are normalized to the same Chinese display names.
- `sim_info` SIM Slot is 1-based; `get_sim_slot` is 0-based and only used as fallback.
- `get_mode` handles both `{"mode":"qmi"}` and `{"mode":{"qmi":"1",...}}`.
- `network_info` may omit ISP/CQI/AMBR/IP; absent fields are omitted, never faked.
- IPv4 fallback: netifd `network.interface.<section>` first, then `<network>`.
- Sensitive values (IMEI/IMSI/ICCID/SMS content) are never copied into logs or docs.
- `info.modems[].model` is the UCI `name` (e.g. `fm150-ae`); the selected modem's exact case comes from `snapshot.modem.model` (`FM150-AE`).
- `get_lockband` is normalized from both nested `{lockband:{LTE:{...}}}` and flat `{band_class,lock_band}` shapes; `unrestricted` means locked set equals all available bands.
- `qmodem.sms list` may return `messages`, `msg` or `received`; the adapter unifies them and accepts boolean fields as `true/"1"/1`.
- `sms_storage_get` parses `AT+CPMS` mem1/2/3 + used/total; absent capacity is omitted rather than faked.
- Neighbor entries are normalized across vendors: NR fibocom (`ss_rsrp/ss_rsrq/ss_sinr`), Quectel (`rsrp/rsrq`, `neighbourcell` intra/inter), Gosuncn/OpenLuAT; bands become digit-only plus a `n78`/`B3` label; out-of-range sentinel values (255/25599) are dropped.
- Pre-0.2.2 qmodem Fibocom neighbor columns were shifted; the adapter detects that shape (`legacy: true`) and converts the recoverable fields, so an app-only update does not show nonsense.
- `lockcell_status` is normalized from Fibocom's 7-field object and Quectel's `NR/LTE` keys; `lockcell_boot_hook` is returned as `{enabled, delay, at_cmds}`.
- Dial rates (`dial.rx_bps/tx_bps`) are overlaid from the modem's `network` netdev counters (`/sys/class/net/<iface>/statistics/{rx,tx}_bytes`) whenever the dial is running: Fibocom's MediaTek branch (FM350) has no `AT+GTSTATIS` rate command, and the netdev counters are fresher than qmodem's 10s-cached AT rates on other vendors. A small state file per section under `/tmp/quartz-modem-api/` keeps the baseline between the short-lived rpcd calls; the first call primes a 250ms window, later calls use the elapsed interval (≥1s; stale baselines re-prime, counter resets clamp to 0). If the interface is missing, `network_info` rates are kept.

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
echo '{"modem":"8_1"}' | ./quartz-modem-api call neighbor_get
# → vendor fibocom; NR PCI 161 / 627264 / n78 / RSRP -75 / RSRQ -11 / SINR 29; lock unlocked
# (FM150-AE in SA reports only the serving cell in AT+GTCCINFO?)
echo '{"modem":"8_1","rat":"LTE","pci":"162","arfcn":"1650","band":"3","scs":"","boot_hook":false}' | ./quartz-modem-api call cell_lock_set
# → ok; read-back lockcell_status 1,0,0,1650,162 (FM150 LTE lock works)
echo '{"modem":"8_1","rat":"NR","pci":"161","arfcn":"627264","band":"78","scs":"30","boot_hook":false}' | ./quartz-modem-api call cell_lock_set
# → error "did not report an active lock" (FM150 firmware ignores NR cell lock; rollback clears it)
#   Tested with and without AT+CFUN=1,1: status stays 0 after reboot too.
#   The V3.6.7 7-parameter form (...,<scs>,<nrband>) returns ERROR on this firmware.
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
