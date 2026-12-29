// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"strings"
	"time"
)

func (h *handler) subscribeControl(c mqtt.Client, id string, cfg map[string]any) {
	number := value(cfg, "device_number")
	if number == "" || strings.ContainsAny(number, "/+#") {
		return
	}
	prefix := "plugin/dali2/devices/command/" + number + "/"
	token := c.Subscribe(prefix+"+", 1, func(client mqtt.Client, m mqtt.Message) {
		messageID := strings.TrimPrefix(m.Topic(), prefix)
		if messageID == "" || strings.ContainsAny(messageID, "/+#") || len(messageID) > 128 {
			return
		}
		body := append([]byte(nil), m.Payload()...)
		retained := m.Retained()
		go func() {
			h.controlMu.Lock()
			defer h.controlMu.Unlock()
			key := id + "/" + messageID
			err := fmt.Errorf("retained, invalid, or duplicate command")
			var data map[string]any
			if !retained && len(body) <= 4096 && !h.seenCommands[key] {
				// Fail closed when the bounded process-lifetime deduplication table fills.
				if len(h.seenCommands) < 10000 {
					h.seenCommands[key] = true
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					data, err = h.control(ctx, id, cfg, body)
					cancel()
				}
			}
			ack := map[string]any{"device_id": id, "result": 0, "message": "readback confirmed"}
			if err != nil {
				ack["result"] = 1
				ack["message"] = err.Error()
			}
			raw, _ := json.Marshal(ack)
			t := client.Publish("devices/command/response/"+messageID, 1, false, raw)
			t.WaitTimeout(3 * time.Second)
			if err == nil {
				raw, _ = json.Marshal(data)
				client.Publish("devices/telemetry", 0, false, raw)
			}
		}()
	})
	token.WaitTimeout(5 * time.Second)
}

func (h *handler) control(ctx context.Context, id string, cfg map[string]any, body []byte) (map[string]any, error) {
	h.mu.RLock()
	defer h.mu.RUnlock() // Binding revocation waits for this bounded operation.
	if !sameConfig(h.bound[id], cfg) || cfg["enable_control"] != true {
		return nil, fmt.Errorf("control disabled or stale binding")
	}
	var request struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, fmt.Errorf("invalid command")
	}
	bridge, err := parseBridgeConfig(cfg)
	if err != nil {
		return nil, err
	}
	var address int
	if _, err = fmt.Sscanf(value(cfg, "remote_id"), "short-%02d", &address); err != nil || address < 0 || address > 63 || value(cfg, "remote_id") != fmt.Sprintf("short-%02d", address) {
		return nil, fmt.Errorf("invalid bound address")
	}
	command := byte(0)
	selector := byte(1)
	want := 0
	switch request.Method {
	case "off":
	case "on":
		command = 5
		v, ok, e := daliCommand(ctx, bridge, byte(address), 0xA1)
		if e != nil || !ok {
			return nil, fmt.Errorf("max level unavailable")
		}
		want = int(v)
	case "set_level":
		n, e := intConfig(request.Params, "level", -1)
		if e != nil || n < 0 || n > 254 {
			return nil, fmt.Errorf("level must be 0..254")
		}
		want = n
		command = byte(n)
		selector = 0
	case "recall_scene":
		n, e := intConfig(request.Params, "scene", -1)
		if e != nil || n < 0 || n > 15 {
			return nil, fmt.Errorf("scene must be 0..15")
		}
		v, ok, e := daliCommand(ctx, bridge, byte(address), byte(0xB0+n))
		if e != nil || !ok || v == 255 {
			return nil, fmt.Errorf("scene unavailable")
		}
		want = int(v)
		command = byte(0x10 + n)
	default:
		return nil, fmt.Errorf("unsupported method")
	}
	for k := range request.Params {
		if k != "group" && !(k == "level" && request.Method == "set_level") && !(k == "scene" && request.Method == "recall_scene") {
			return nil, fmt.Errorf("unsupported parameter %s", k)
		}
	}
	targets := []int{address}
	if _, groupMode := request.Params["group"]; groupMode {
		group, e := intConfig(request.Params, "group", -1)
		if e != nil || group < 0 || group > 15 {
			return nil, fmt.Errorf("group must be 0..15")
		}
		targets = nil
		// Query every short address before any write. Refuse unbound or unauthorized members.
		for a := 0; a < 64; a++ {
			mask, present, e := daliCommand(ctx, bridge, byte(a), byte(0xC0+group/8))
			if e != nil {
				return nil, e
			}
			if !present || mask&(1<<uint(group%8)) == 0 {
				continue
			}
			authorized := false
			for _, b := range h.bound {
				if b["enable_control"] == true && value(b, "source_id") == value(cfg, "source_id") && value(b, "_tp_scope") == value(cfg, "_tp_scope") && value(b, "bridge_host") == value(cfg, "bridge_host") && fmt.Sprint(b["bridge_port"]) == fmt.Sprint(cfg["bridge_port"]) && value(b, "remote_id") == fmt.Sprintf("short-%02d", a) {
					authorized = true
				}
			}
			if !authorized {
				return nil, fmt.Errorf("group contains unbound member")
			}
			targets = append(targets, a)
		}
		member := false
		for _, target := range targets {
			if target == address {
				member = true
			}
		}
		if !member {
			return nil, fmt.Errorf("bound target is outside group")
		}
		if len(targets) == 0 {
			return nil, fmt.Errorf("empty group")
		}
		// Scene/max level can differ by gear. Restrict group fanout to explicit level/off.
		if request.Method != "off" && request.Method != "set_level" {
			return nil, fmt.Errorf("group supports off and set_level")
		}
	}
	for _, a := range targets {
		if _, _, err := daliFrame(ctx, bridge, byte(a<<1)|selector, command); err != nil {
			return nil, err
		}
		confirmed := false
		for attempt := 0; attempt < 20; attempt++ {
			level, ok, e := daliCommand(ctx, bridge, byte(a), 0xA0)
			if e != nil {
				return nil, e
			}
			if ok && int(level) == want {
				confirmed = true
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
		if !confirmed {
			return nil, fmt.Errorf("readback unconfirmed; partial group changes may have occurred")
		}
	}
	return map[string]any{"short_address": address, "actual_level_raw": want}, nil
}
