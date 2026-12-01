package qmodem

// SMS operations through the qmodem.sms ubus object. The adapter keeps the
// qmodem payload mostly as-is (the SMS database owns IDs/threading) but
// normalizes booleans/types and validates outgoing numbers/content.
//
// Sending is a user-visible, possibly billed action: the UI must confirm it.
// Reads below do not send anything; sync may poll the SIM into the local DB.

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

const (
	smsTimeout    = 45 * time.Second
	maxSMSContent = 1000
	maxSMSIDs     = 50
)

type smsWireMessage struct {
	ID                  int64           `json:"id"`
	Type                string          `json:"type"`
	Sender              string          `json:"sender"`
	Recipient           string          `json:"recipient"`
	ConversationContact string          `json:"conversation_contact"`
	Content             string          `json:"content"`
	Timestamp           int64           `json:"timestamp"`
	IsRead              json.RawMessage `json:"is_read"`
	Success             json.RawMessage `json:"success"`
	Complete            json.RawMessage `json:"complete"`
}

func callSMS(method string, args map[string]any) ([]byte, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("encode request")
	}
	ctx, cancel := context.WithTimeout(context.Background(), smsTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ubus", "call", "qmodem.sms", method, string(body)).Output()
	if err != nil {
		return nil, fmt.Errorf("qmodem.sms %s failed", method)
	}
	return out, nil
}

func checkSMSResult(raw []byte) error {
	var v struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	if strings.EqualFold(v.Status, "error") {
		if v.Error != "" {
			return fmt.Errorf("SMS backend error")
		}
		return fmt.Errorf("SMS backend error")
	}
	if v.Error != "" {
		return fmt.Errorf("SMS backend error")
	}
	return nil
}

// SMSList reads the SMS database; limit/offset are clamped.
func SMSList(section string, limit, offset int) (*model.SMSListResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	raw, err := callSMS("list", map[string]any{
		"modem_id": section,
		"limit":    limit,
		"offset":   offset,
	})
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	var v struct {
		Mode     string           `json:"mode"`
		Messages []smsWireMessage `json:"messages"`
		Msg      []smsWireMessage `json:"msg"`
		Received []smsWireMessage `json:"received"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid SMS payload")
	}
	wire := v.Messages
	if len(wire) == 0 {
		wire = v.Msg
	}
	if len(wire) == 0 {
		wire = v.Received
	}
	out := &model.SMSListResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
		Mode:       v.Mode,
		Messages:   make([]model.SMSMessage, 0, len(wire)),
		Total:      len(wire),
	}
	for _, m := range wire {
		typ := m.Type
		if typ == "" {
			typ = "received"
		}
		out.Messages = append(out.Messages, model.SMSMessage{
			ID:                  m.ID,
			Type:                typ,
			Sender:              m.Sender,
			Recipient:           m.Recipient,
			ConversationContact: m.ConversationContact,
			Content:             m.Content,
			Timestamp:           m.Timestamp,
			IsRead:              smsBool(m.IsRead, false),
			Success:             smsBoolPtr(m.Success),
			Complete:            smsBool(m.Complete, true),
		})
	}
	return out, nil
}

// SMSSync asks qmodem-smsd to poll the SIM into the local database.
func SMSSync(section string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := callSMS("sync", map[string]any{"modem_id": section})
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	return decodeAny(raw), nil
}

// SMSSend validates and sends one message. country_code is deliberately not
// inferred; the UI passes an explicit international prefix when needed.
func SMSSend(section, recipient, content, conversationContact string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	recipient, err := ValidateSMSRecipient(recipient)
	if err != nil {
		return nil, err
	}
	content, err = ValidateSMSContent(content)
	if err != nil {
		return nil, err
	}
	if conversationContact != "" {
		if _, err := ValidateSMSRecipient(conversationContact); err != nil {
			return nil, fmt.Errorf("invalid conversation contact")
		}
	}
	args := map[string]any{
		"modem_id":  section,
		"recipient": recipient,
		"content":   content,
	}
	// qmodem.sms rejects an empty conversation_contact/country_code string;
	// omit them when not explicitly supplied.
	if conversationContact != "" {
		args["conversation_contact"] = conversationContact
	}
	raw, err := callSMS("send", args)
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	return decodeAny(raw), nil
}

// SMSDelete removes messages by DB id.
func SMSDelete(section string, ids []int64) (int, []string, error) {
	ids, err := ValidateSMSIDs(ids)
	if err != nil {
		return 0, nil, err
	}
	if !ValidSection(section) {
		return 0, nil, fmt.Errorf("invalid modem section")
	}
	deleted := 0
	var errs []string
	for _, id := range ids {
		raw, err := callSMS("delete", map[string]any{
			"modem_id": section,
			"id":       id,
			"index":    id,
		})
		if err != nil || checkSMSResult(raw) != nil {
			errs = append(errs, fmt.Sprintf("message %d", id))
			continue
		}
		deleted++
	}
	return deleted, errs, nil
}

// SMSMarkRead marks messages by DB id.
func SMSMarkRead(section string, ids []int64) (int, []string, error) {
	ids, err := ValidateSMSIDs(ids)
	if err != nil {
		return 0, nil, err
	}
	if !ValidSection(section) {
		return 0, nil, fmt.Errorf("invalid modem section")
	}
	marked := 0
	var errs []string
	for _, id := range ids {
		raw, err := callSMS("mark_read", map[string]any{
			"modem_id": section,
			"id":       id,
		})
		if err != nil || checkSMSResult(raw) != nil {
			errs = append(errs, fmt.Sprintf("message %d", id))
			continue
		}
		marked++
	}
	return marked, errs, nil
}

var cpmsPattern = regexp.MustCompile(`\+CPMS:\s*"?([^",]+)"?,(\d+),(\d+),"?([^",]+)"?,(\d+),(\d+)(?:,"?([^",]+)"?,(\d+),(\d+))?`)

// SMSStorageGet returns the configured/AT+CPMS storage view.
func SMSStorageGet(section string) (*model.SMSStorage, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := callSMS("storage_get", map[string]any{"modem_id": section})
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	var v struct {
		Configured string `json:"configured"`
		Response   string `json:"response"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid storage payload")
	}
	return ParseSMSStorage(v.Configured, v.Response), nil
}

// ParseSMSStorage parses "AT+CPMS?" formatted responses into mem1/2/3 slots.
func ParseSMSStorage(configured, response string) *model.SMSStorage {
	out := &model.SMSStorage{
		Configured: configured,
		Mem1:       configured,
		Mem2:       configured,
		Mem3:       configured,
		Slots:      map[string]model.SMSStorageSlot{},
	}
	m := cpmsPattern.FindStringSubmatch(response)
	if len(m) < 7 {
		return out
	}
	out.Mem1, out.Mem2 = m[1], m[4]
	out.Mem3 = m[4]
	if m[7] != "" {
		out.Mem3 = m[7]
	}
	add := func(name string, used, total int) {
		if name == "" {
			return
		}
		out.Slots[name] = model.SMSStorageSlot{Used: used, Total: total}
	}
	if n, err := strconv.Atoi(m[2]); err == nil {
		if total, err := strconv.Atoi(m[3]); err == nil {
			add(m[1], n, total)
		}
	}
	if n, err := strconv.Atoi(m[5]); err == nil {
		if total, err := strconv.Atoi(m[6]); err == nil {
			add(m[4], n, total)
		}
	}
	if m[7] != "" {
		if n, err := strconv.Atoi(m[8]); err == nil {
			if total, err := strconv.Atoi(m[9]); err == nil {
				add(m[7], n, total)
			}
		}
	}
	return out
}

// SMSConfigGet reads qmodem.sms mode/poll settings.
func SMSConfigGet(section string) (*model.SMSConfig, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := callSMS("config_get", map[string]any{"modem_id": section})
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	var v struct {
		Mode         string          `json:"mode"`
		UseUbus      json.RawMessage `json:"use_ubus"`
		AutoDelete   json.RawMessage `json:"auto_delete"`
		Forwarding   json.RawMessage `json:"forwarding"`
		PollInterval int             `json:"poll_interval"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid SMS config payload")
	}
	return &model.SMSConfig{
		Mode:         v.Mode,
		UseUbus:      smsBool(v.UseUbus, false),
		AutoDelete:   smsBool(v.AutoDelete, false),
		Forwarding:   smsBool(v.Forwarding, false),
		PollInterval: v.PollInterval,
	}, nil
}

// SMSModems lists qmodem.sms-capable modems.
func SMSModems() ([]model.SMSModem, error) {
	raw, err := callSMS("modem_list", map[string]any{})
	if err != nil {
		return nil, err
	}
	if err := checkSMSResult(raw); err != nil {
		return nil, err
	}
	var v struct {
		Modems []struct {
			ID            string          `json:"modem_id"`
			Name          string          `json:"name"`
			Mode          string          `json:"mode"`
			UseUbus       json.RawMessage `json:"use_ubus"`
			Enabled       json.RawMessage `json:"enabled"`
			SettingsState string          `json:"settings_state"`
		} `json:"modems"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid modem list payload")
	}
	out := make([]model.SMSModem, 0, len(v.Modems))
	for _, m := range v.Modems {
		out = append(out, model.SMSModem{
			ID:            m.ID,
			Name:          m.Name,
			Mode:          m.Mode,
			UseUbus:       smsBool(m.UseUbus, false),
			Enabled:       smsBool(m.Enabled, false),
			SettingsState: m.SettingsState,
		})
	}
	return out, nil
}

// ValidateSMSRecipient strips visual separators and requires digits with an
// optional leading plus. It never guesses a country code.
func ValidateSMSRecipient(number string) (string, error) {
	number = strings.TrimSpace(number)
	number = strings.NewReplacer(" ", "", "\t", "", "-", "", "(", "", ")", "").Replace(number)
	if number == "" || len(number) > 20 {
		return "", fmt.Errorf("invalid phone number")
	}
	plus := number[0] == '+'
	if plus {
		if len(number) < 2 {
			return "", fmt.Errorf("invalid phone number")
		}
		number = number[1:]
	}
	if number == "" {
		return "", fmt.Errorf("invalid phone number")
	}
	for _, r := range number {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("invalid phone number")
		}
	}
	if plus {
		return "+" + number, nil
	}
	return number, nil
}

// ValidateSMSContent keeps the text verbatim but rejects empty/oversized SMS.
func ValidateSMSContent(content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("message is empty")
	}
	if len([]rune(content)) > maxSMSContent {
		return "", fmt.Errorf("message is too long")
	}
	return content, nil
}

// ValidateSMSIDs bounds bulk operations.
func ValidateSMSIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 || len(ids) > maxSMSIDs {
		return nil, fmt.Errorf("invalid message selection")
	}
	out := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid message selection")
	}
	return out, nil
}

func smsBool(raw json.RawMessage, def bool) bool {
	if b, ok := jsonBool(raw); ok {
		return b
	}
	return def
}

func smsBoolPtr(raw json.RawMessage) *bool {
	if b, ok := jsonBool(raw); ok {
		return &b
	}
	return nil
}
