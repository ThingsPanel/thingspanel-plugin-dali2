// SPDX-License-Identifier: MIT
package main

import (
	"context"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"testing"
)

func TestControlAuthorizationAndValidation(t *testing.T) {
	writes := 0
	addr := fakeDaliserver(t, func(address, command byte) [4]byte {
		if address&1 == 0 || command < 0x20 {
			writes++
		}
		if address == 3 && command == 0xC0 {
			return [4]byte{2, 1, 1, 0}
		}
		return [4]byte{2, 0, 0, 0}
	})
	cfg := testConfig(t, addr, 0)
	cfg["remote_id"] = "short-00"
	cfg["source_id"] = "test"
	h := newHandler(sdk.ConnectorInfo{})
	h.bound["dev"] = clone(cfg)
	for _, body := range []string{`{"method":"off"}`, `{"method":"set_level","params":{"level":80}}`} {
		if _, err := h.control(context.Background(), "dev", cfg, []byte(body)); err == nil {
			t.Fatal("default disabled accepted")
		}
	}
	cfg["enable_control"] = true
	h.bound["dev"] = clone(cfg)
	for _, body := range []string{`{"method":"set_level","params":{"level":255}}`, `{"method":"off","params":{"address":1}}`, `{"method":"set_level","params":{"level":80,"group":0}}`, `{"method":"unknown"}`} {
		if _, err := h.control(context.Background(), "dev", cfg, []byte(body)); err == nil {
			t.Fatal("invalid or unbound group accepted")
		}
	}
	h.bound["dev"]["source_id"] = "changed"
	if _, err := h.control(context.Background(), "dev", cfg, []byte(`{"method":"off"}`)); err == nil {
		t.Fatal("stale binding accepted")
	}
	if writes != 0 {
		t.Fatalf("rejected commands caused %d writes", writes)
	}
}

func TestControlRequiresIndependentReadback(t *testing.T) {
	addr := fakeDaliserver(t, func(address, command byte) [4]byte {
		if command == 0 {
			return [4]byte{2, 0, 0, 0}
		}
		return [4]byte{2, 1, 127, 0}
	})
	cfg := testConfig(t, addr, 0)
	cfg["remote_id"] = "short-00"
	cfg["enable_control"] = true
	h := newHandler(sdk.ConnectorInfo{})
	h.bound["dev"] = clone(cfg)
	if _, err := h.control(context.Background(), "dev", cfg, []byte(`{"method":"off"}`)); err == nil {
		t.Fatal("successful transfer without matching readback accepted")
	}
}
