// Package model defines the normalized contract served by quartz-modem-api.
//
// The shape deliberately mirrors the cellular section of the existing
// quartz-daemon snapshot (AGGREGATE-API.md §3.9) so Dashboard/App and the new
// LuCI app can share field semantics. Fields are optional where the upstream
// vendor command may not expose them.
package model

// APIVersion is the contract version of quartz-modem-api.
const APIVersion = 1

// Info is the list surface used by the modem switcher and capability gates.
type Info struct {
	APIVersion    int            `json:"api_version"`
	QModemVersion string         `json:"qmodem_version,omitempty"`
	Modems        []ModemSummary `json:"modems"`
}

// ModemSummary is a lightweight modem row (no AT round-trips beyond UCI).
type ModemSummary struct {
	ID      string `json:"id"`
	Alias   string `json:"alias,omitempty"`
	Model   string `json:"model,omitempty"`
	State   string `json:"state,omitempty"`
	Path    string `json:"path,omitempty"`
	Network string `json:"network,omitempty"`
}

// Snapshot is the full read-only state of one modem.
type Snapshot struct {
	APIVersion int      `json:"api_version"`
	Updated    int64    `json:"updated"`
	Modem      *Modem   `json:"modem,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

// Modem is the normalized modem state.
type Modem struct {
	ID            string    `json:"id"`
	Alias         string    `json:"alias,omitempty"`
	Model         string    `json:"model,omitempty"`
	Vendor        string    `json:"vendor,omitempty"`
	Firmware      string    `json:"firmware,omitempty"`
	TempC         *float64  `json:"temp_c,omitempty"`
	Registered    bool      `json:"registered"`
	Operator      string    `json:"operator,omitempty"`
	NetworkMode   string    `json:"network_mode,omitempty"`
	ATPort        string    `json:"at_port,omitempty"`
	VoltageMV     int       `json:"voltage_mv,omitempty"`
	ConnectStatus string    `json:"connect_status,omitempty"`
	USBSpeedMbps  int       `json:"usb_speed_mbps,omitempty"`
	USBVersion    string    `json:"usb_version,omitempty"`
	NetworkType   string    `json:"network_type,omitempty"`
	CQIUL         int       `json:"cqi_ul,omitempty"`
	CQIDL         int       `json:"cqi_dl,omitempty"`
	AMBRUL        int       `json:"ambr_ul,omitempty"`
	AMBRDL        int       `json:"ambr_dl,omitempty"`
	CellInfo      *CellInfo `json:"cell_info,omitempty"`
	Signal        *Signal   `json:"signal,omitempty"`
	ServingCells  []Cell    `json:"serving_cells,omitempty"`
	Dial          *Dial     `json:"dial,omitempty"`
	Traffic       *Traffic  `json:"traffic,omitempty"`
	SIM           *SIM      `json:"sim,omitempty"`
	Settings      *Settings `json:"settings,omitempty"`
	Capabilities  *Caps     `json:"capabilities,omitempty"`
}

// CellInfo is the qmodem home-page Cell Information block.
type CellInfo struct {
	NetworkMode string `json:"network_mode,omitempty"`
	Duplex      string `json:"duplex,omitempty"`
	MCC         string `json:"mcc,omitempty"`
	MNC         string `json:"mnc,omitempty"`
	TAC         string `json:"tac,omitempty"`
	CellID      string `json:"cell_id,omitempty"`
	PCI         string `json:"pci,omitempty"`
	ARFCN       string `json:"arfcn,omitempty"`
	Band        string `json:"band,omitempty"`
	ULBandwidth string `json:"ul_bandwidth,omitempty"`
	DLBandwidth string `json:"dl_bandwidth,omitempty"`
	SCS         string `json:"scs,omitempty"`
}

// Signal is the RF measurement block. QualityPct is normalized from the
// upstream progress-bar min/max when present, else from the RSRP fallback
// scale (see qmodem.Collector).
type Signal struct {
	RSRP       *int64   `json:"rsrp,omitempty"`
	RSRQ       *float64 `json:"rsrq,omitempty"`
	SINR       *float64 `json:"sinr,omitempty"`
	RSSI       *int64   `json:"rssi,omitempty"`
	QualityPct *float64 `json:"quality_pct,omitempty"`
	Series     *Series  `json:"series,omitempty"`
}

// Series is the RSRP ring seeded from quartz-daemon when available.
type Series struct {
	Step int     `json:"step"`
	RSRP []int64 `json:"rsrp"`
}

// Cell is a serving cell from get_current_band.
type Cell struct {
	Role        string `json:"role,omitempty"`
	RAT         string `json:"rat,omitempty"`
	Band        string `json:"band,omitempty"`
	Channel     string `json:"channel,omitempty"`
	ChannelType string `json:"channel_type,omitempty"`
	PCI         string `json:"pci,omitempty"`
	DLBandwidth string `json:"dl_bandwidth,omitempty"`
	ULBandwidth string `json:"ul_bandwidth,omitempty"`
	SCS         string `json:"scs,omitempty"`
}

// Dial is the dial/runtime block.
type Dial struct {
	Running bool   `json:"running"`
	IPv4    string `json:"ipv4,omitempty"`
	// RxBps/TxBps keep the legacy field names but carry bytes/second, parsed
	// from qmodem's "MB/s"-style strings. The UI multiplies by 8 for bit/s.
	RxBps int64 `json:"rx_bps,omitempty"`
	TxBps int64 `json:"tx_bps,omitempty"`
}

// Traffic is the qmodem usage counter block (already normalized to host view).
type Traffic struct {
	Available bool   `json:"available"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
	RxBytes   int64  `json:"rx_bytes,omitempty"`
	TxBytes   int64  `json:"tx_bytes,omitempty"`
	Reset     *Reset `json:"reset,omitempty"`
}

// Reset is the traffic reset schedule.
type Reset struct {
	Enabled bool   `json:"enabled"`
	Type    string `json:"type,omitempty"`
	Hour    int    `json:"hour,omitempty"`
	Day     int    `json:"day,omitempty"`
}

// SIM is the SIM summary block.
type SIM struct {
	Status string `json:"status,omitempty"`
	Slot   string `json:"slot,omitempty"`
	Slots  int    `json:"slots,omitempty"`
	ISP    string `json:"isp,omitempty"`
	// PLMN is the SIM home network (MCC+MNC) derived from IMSI. It is used
	// for carrier APN suggestions; the serving cell PLMN may differ when
	// networks share RAN (e.g. China Unicom SIM on a 46011 cell).
	PLMN       string `json:"plmn,omitempty"`
	Switchable bool   `json:"switchable"`
}

// Settings is the best-effort settings echo.
type Settings struct {
	USBMode  string   `json:"usb_mode,omitempty"`
	Prefer   string   `json:"prefer,omitempty"`
	Lockband []string `json:"lockband,omitempty"`
}

// Caps is the per-modem capability gate.
type Caps struct {
	AT          bool `json:"at"`
	SMS         bool `json:"sms"`
	SIMSwitch   bool `json:"sim_switch"`
	Stats       bool `json:"stats"`
	CurrentBand bool `json:"current_band"`
	Temp        bool `json:"temp"`
}

// SignalResult is the payload of the `signal` method.
type SignalResult struct {
	APIVersion   int       `json:"api_version"`
	Updated      int64     `json:"updated"`
	ModemID      string    `json:"modem_id"`
	Signal       *Signal   `json:"signal,omitempty"`
	CellInfo     *CellInfo `json:"cell_info,omitempty"`
	ServingCells []Cell    `json:"serving_cells,omitempty"`
	Capabilities *Caps     `json:"capabilities,omitempty"`
	Errors       []string  `json:"errors,omitempty"`
}

// ConfigResult is the editable connection configuration (UCI + live prefer).
// Secrets are never echoed: only password_set/pin_set presence flags.
type ConfigResult struct {
	APIVersion    int          `json:"api_version"`
	ModemID       string       `json:"modem_id"`
	Model         string       `json:"model,omitempty"`
	Alias         string       `json:"alias,omitempty"`
	Dial          DialSettings `json:"dial"`
	NetworkPrefer []string     `json:"network_prefer,omitempty"`
	PreferOptions []string     `json:"prefer_options,omitempty"`
	Errors        []string     `json:"errors,omitempty"`
}

// DialSettings mirrors the qmodem UCI dial options exposed to the UI.
type DialSettings struct {
	Enabled     bool     `json:"enabled"`
	ForceSetAPN bool     `json:"force_set_apn"`
	UseUbus     bool     `json:"use_ubus"`
	APN         string   `json:"apn,omitempty"`
	PDPIndex    string   `json:"pdp_index,omitempty"`
	PDPType     string   `json:"pdp_type,omitempty"`
	Auth        string   `json:"auth,omitempty"`
	Username    string   `json:"username,omitempty"`
	PasswordSet bool     `json:"password_set"`
	PINSet      bool     `json:"pin_set"`
	DNS         []string `json:"dns,omitempty"`
	Metric      string   `json:"metric,omitempty"`
}

// ConfigPatch is the validated write payload accepted by config.set. Pointer
// fields distinguish "absent" from "clear this value".
type ConfigPatch struct {
	Enabled     *bool     `json:"enabled"`
	ForceSetAPN *bool     `json:"force_set_apn"`
	UseUbus     *bool     `json:"use_ubus"`
	APN         *string   `json:"apn"`
	PDPIndex    *string   `json:"pdp_index"`
	PDPType     *string   `json:"pdp_type"`
	Auth        *string   `json:"auth"`
	Username    *string   `json:"username"`
	Password    *string   `json:"password"`
	PIN         *string   `json:"pincode"`
	DNS         *[]string `json:"dns"`
	Metric      *string   `json:"metric"`
}

// LockbandResult is the normalized get_lockband payload for the signal page.
type LockbandResult struct {
	APIVersion int         `json:"api_version"`
	Updated    int64       `json:"updated"`
	ModemID    string      `json:"modem_id"`
	Classes    []BandClass `json:"classes"`
	Errors     []string    `json:"errors,omitempty"`
}

// BandClass is one RAT band class (UMTS/LTE/NR/NR_NSA).
type BandClass struct {
	Name         string       `json:"name"`
	Available    []BandOption `json:"available"`
	Locked       []string     `json:"locked"`
	Unrestricted bool         `json:"unrestricted"`
}

// BandOption is one selectable band.
type BandOption struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// NeighborResult is the payload of `neighbor_get` (explicit neighbor scan).
// It also carries the modem's current cell-lock state and boot hook because
// qmodem returns all three from get_neighborcell in one AT session.
type NeighborResult struct {
	APIVersion      int        `json:"api_version"`
	Updated         int64      `json:"updated"`
	ModemID         string     `json:"modem_id"`
	Vendor          string     `json:"vendor,omitempty"`
	Supported       bool       `json:"supported"`
	UnsupportedNote string     `json:"unsupported_note,omitempty"`
	Neighbors       []Neighbor `json:"neighbors"`
	Lock            *CellLock  `json:"lock,omitempty"`
	BootHook        *BootHook  `json:"boot_hook,omitempty"`
	Errors          []string   `json:"errors,omitempty"`
}

// Neighbor is one measured neighbor cell. Signal values are normalized to
// dBm/dB; absent values are omitted rather than faked as zero.
type Neighbor struct {
	RAT       string            `json:"rat"`
	PCI       string            `json:"pci,omitempty"`
	ARFCN     string            `json:"arfcn,omitempty"`
	Band      string            `json:"band,omitempty"`
	BandLabel string            `json:"band_label,omitempty"`
	SCSKHz    *int              `json:"scs_khz,omitempty"`
	CellID    string            `json:"cell_id,omitempty"`
	TAC       string            `json:"tac,omitempty"`
	MCC       string            `json:"mcc,omitempty"`
	MNC       string            `json:"mnc,omitempty"`
	RSRP      *float64          `json:"rsrp,omitempty"`
	RSRQ      *float64          `json:"rsrq,omitempty"`
	SINR      *float64          `json:"sinr,omitempty"`
	RSSI      *float64          `json:"rssi,omitempty"`
	RSCP      *float64          `json:"rscp,omitempty"`
	ECNO      *float64          `json:"ecno,omitempty"`
	Relation  string            `json:"relation,omitempty"` // intra/inter (Quectel)
	Legacy    bool              `json:"legacy,omitempty"`   // pre-0.2.2 qmodem Fibocom offsets
	Raw       map[string]string `json:"raw,omitempty"`
}

// CellLock is the normalized current cell-lock state.
type CellLock struct {
	Locked   bool   `json:"locked"`
	RAT      string `json:"rat,omitempty"`
	LockType string `json:"lock_type,omitempty"` // pci | arfcn
	PCI      string `json:"pci,omitempty"`
	ARFCN    string `json:"arfcn,omitempty"`
	Band     string `json:"band,omitempty"`
	SCS      string `json:"scs,omitempty"`
}

// BootHook is qmodem's optional "reapply cell lock after modem init" hook.
type BootHook struct {
	Enabled bool     `json:"enabled"`
	Delay   string   `json:"delay,omitempty"`
	ATCMDs  []string `json:"at_cmds,omitempty"`
}

// CellLockResult is the payload of cell_lock_set / cell_unlock.
type CellLockResult struct {
	APIVersion     int    `json:"api_version"`
	Updated        int64  `json:"updated"`
	ModemID        string `json:"modem_id"`
	RAT            string `json:"rat,omitempty"`
	PCI            string `json:"pci,omitempty"`
	ARFCN          string `json:"arfcn,omitempty"`
	Band           string `json:"band,omitempty"`
	SCSKHz         *int   `json:"scs_khz,omitempty"`
	BootHook       bool   `json:"boot_hook"`
	Unlocked       bool   `json:"unlocked,omitempty"`
	RebootRequired bool   `json:"reboot_required,omitempty"`
	Raw            string `json:"raw,omitempty"`
}

// SMSListResult is the normalized qmodem.sms list payload.
type SMSListResult struct {
	APIVersion int          `json:"api_version"`
	Updated    int64        `json:"updated"`
	ModemID    string       `json:"modem_id"`
	Mode       string       `json:"mode,omitempty"`
	Messages   []SMSMessage `json:"messages"`
	Total      int          `json:"total"`
}

// SMSMessage is one sent/received SMS row.
type SMSMessage struct {
	ID                  int64  `json:"id"`
	Type                string `json:"type"`
	Sender              string `json:"sender,omitempty"`
	Recipient           string `json:"recipient,omitempty"`
	ConversationContact string `json:"conversation_contact,omitempty"`
	Content             string `json:"content"`
	Timestamp           int64  `json:"timestamp"`
	IsRead              bool   `json:"is_read"`
	Success             *bool  `json:"success,omitempty"`
	Complete            bool   `json:"complete"`
}

// SMSStorage is the parsed AT+CPMS view plus the configured storage names.
type SMSStorage struct {
	Configured string                    `json:"configured,omitempty"`
	Mem1       string                    `json:"mem1,omitempty"`
	Mem2       string                    `json:"mem2,omitempty"`
	Mem3       string                    `json:"mem3,omitempty"`
	Slots      map[string]SMSStorageSlot `json:"slots,omitempty"`
}

// SMSStorageSlot is used/total for one storage name.
type SMSStorageSlot struct {
	Used  int `json:"used"`
	Total int `json:"total"`
}

// SMSConfig is the qmodem.sms config_get view.
type SMSConfig struct {
	Mode         string `json:"mode,omitempty"`
	UseUbus      bool   `json:"use_ubus"`
	AutoDelete   bool   `json:"auto_delete"`
	Forwarding   bool   `json:"forwarding"`
	PollInterval int    `json:"poll_interval,omitempty"`
}

// SMSModem is one row from qmodem.sms modem_list.
type SMSModem struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	Mode          string `json:"mode,omitempty"`
	UseUbus       bool   `json:"use_ubus"`
	Enabled       bool   `json:"enabled"`
	SettingsState string `json:"settings_state,omitempty"`
}

// DiagResult is the read-only diagnostics block for the system page.
type DiagResult struct {
	APIVersion       int        `json:"api_version"`
	Updated          int64      `json:"updated"`
	ModemID          string     `json:"modem_id"`
	IMEIMasked       string     `json:"imei_masked,omitempty"`
	RebootCaps       RebootCaps `json:"reboot_caps"`
	DisabledFeatures []string   `json:"disabled_features,omitempty"`
	DNS              *DNSInfo   `json:"dns,omitempty"`
	Errors           []string   `json:"errors,omitempty"`
}

// RebootCaps is the qmodem soft/hard reboot capability.
type RebootCaps struct {
	Soft bool `json:"soft"`
	Hard bool `json:"hard"`
}

// DNSInfo is the operator-provided DNS list.
type DNSInfo struct {
	IPv4 []string `json:"ipv4,omitempty"`
	IPv6 []string `json:"ipv6,omitempty"`
}

// DialLogResult is the dial log tail for the system page.
type DialLogResult struct {
	APIVersion int      `json:"api_version"`
	Updated    int64    `json:"updated"`
	ModemID    string   `json:"modem_id"`
	Lines      []string `json:"lines"`
	Total      int      `json:"total"`
}

// ATConfig is the qmodem AT port/predefined command view.
type ATConfig struct {
	APIVersion int         `json:"api_version"`
	Ports      []string    `json:"ports"`
	ValidPorts []string    `json:"valid_ports"`
	UsingPort  string      `json:"using_port,omitempty"`
	Commands   []ATCommand `json:"commands,omitempty"`
}

// ATCommand is one predefined AT command suggestion.
type ATCommand struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ATSendResult is one AT command response.
type ATSendResult struct {
	Status  string `json:"status"`
	Command string `json:"command"`
	Output  string `json:"output"`
}

// SIMSwitchResult is the SIM slot capability/current slot view.
type SIMSwitchResult struct {
	APIVersion int      `json:"api_version"`
	ModemID    string   `json:"modem_id"`
	Supported  bool     `json:"supported"`
	Slots      []string `json:"slots,omitempty"`
	Current    string   `json:"current,omitempty"`
}

// ModemDevice is one row from qmodem's available-device list.
type ModemDevice struct {
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	Type  string `json:"type,omitempty"`
	Path  string `json:"path,omitempty"`
}

// ModemScanResult is the qmodem scan_all/usb/pcie response.
type ModemScanResult struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
}

// Error is the uniform in-band error payload.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}
