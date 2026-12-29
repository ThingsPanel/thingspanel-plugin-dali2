package main

import (
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fakeDaliserver(t *testing.T, reply func(address, command byte) [4]byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var req [4]byte
				if _, err := io.ReadFull(c, req[:]); err != nil {
					return
				}
				if req[0] != daliServerProtocol || req[1] != 0 {
					return
				}
				resp := reply(req[2], req[3])
				_, _ = c.Write(resp[:])
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func testConfig(t *testing.T, addr string, max int) map[string]any {
	t.Helper()
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"bridge_host": host, "bridge_port": port, "max_short_address": max}
}

func TestDiscoverAndCollectRealDALIQueries(t *testing.T) {
	addr := fakeDaliserver(t, func(encoded, command byte) [4]byte {
		short := (encoded & 0x7f) >> 1
		if encoded&1 == 0 {
			t.Errorf("gear address missing command bit: %#x", encoded)
		}
		switch {
		case (short == 0 || short == 3) && command == daliQueryStatus:
			status := byte(0x20)
			if short == 3 {
				status = 0xC1
			}
			return [4]byte{2, 1, status, 0}
		case (short == 0 || short == 3) && command == daliQueryActual:
			level := byte(127)
			if short == 3 {
				level = 0
			}
			return [4]byte{2, 1, level, 0}
		case short == 0 && command == daliQueryGroupsLow:
			return [4]byte{2, 1, 0x81, 0} // groups 0 and 7
		case short == 0 && command == daliQueryGroupsHigh:
			return [4]byte{2, 1, 0x02, 0} // group 9
		case short == 0 && command == daliQuerySceneBase:
			return [4]byte{2, 1, 96, 0}
		case short == 0 && command == daliQuerySceneBase+3:
			return [4]byte{2, 1, 0xFF, 0} // unprogrammed scene
		default:
			return [4]byte{2, 0, 0, 0}
		}
	})
	cfg := testConfig(t, addr, 4)
	got, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "short-00" || got[1].ID != "short-03" {
		t.Fatalf("unexpected discovery: %#v", got)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	zero := readings["short-00"]
	if zero["lamp_on"] != true || zero["actual_level_raw"] != 127 {
		t.Fatalf("bad address 0 telemetry: %#v", zero)
	}
	if got := zero["group_memberships"].([]int); len(got) != 3 || got[0] != 0 || got[1] != 7 || got[2] != 9 {
		t.Fatalf("bad group mask decode: %#v", zero["group_memberships"])
	}
	if got := zero["scene_levels_raw"].(map[string]int); len(got) != 1 || got["0"] != 96 {
		t.Fatalf("bad scene query decode or MASK handling: %#v", zero["scene_levels_raw"])
	}
	three := readings["short-03"]
	if three["gear_failure"] != true || three["lamp_failure"] != true || three["power_failure"] != true || three["actual_level_raw"] != 0 {
		t.Fatalf("bad address 3 telemetry: %#v", three)
	}
}

func TestDALIQueriesAreReadOnlyAndUseExpectedCommands(t *testing.T) {
	seen := map[byte]int{}
	addr := fakeDaliserver(t, func(encoded, command byte) [4]byte {
		if encoded != 1 {
			t.Errorf("unexpected short address encoding %#x", encoded)
		}
		seen[command]++
		if command == daliQueryStatus {
			return [4]byte{2, 1, 0, 0}
		}
		return [4]byte{2, 1, 0xFF, 0}
	})
	if _, err := Collect(context.Background(), testConfig(t, addr, 0)); err != nil {
		t.Fatal(err)
	}
	for command, count := range map[byte]int{daliQueryStatus: 1, daliQueryActual: 1, daliQueryGroupsLow: 1, daliQueryGroupsHigh: 1} {
		if seen[command] != count {
			t.Fatalf("command %#x count %d, want %d", command, seen[command], count)
		}
	}
	for scene := 0; scene < 16; scene++ {
		if seen[byte(daliQuerySceneBase+scene)] != 1 {
			t.Fatalf("scene query %#x was not sent exactly once", daliQuerySceneBase+scene)
		}
	}
	if len(seen) != 20 {
		t.Fatalf("unexpected number of commands, saw %d want 20", len(seen))
	}
	for command := range seen {
		if command < daliQueryStatus || command == 0xFF {
			t.Fatalf("unexpected non-read command %#x", command)
		}
	}
}

func TestListDevicesUsesDiscoveredShortAddressAndSourceScope(t *testing.T) {
	addr := fakeDaliserver(t, func(encoded, command byte) [4]byte {
		if encoded == 0x09 && command == daliQueryStatus {
			return [4]byte{2, 1, 0x20, 0}
		}
		return [4]byte{2, 0, 0, 0}
	})
	cfg := testConfig(t, addr, 5)
	cfg["source_id"] = "east-wing"
	h := newHandler(sdk.ConnectorInfo{})
	resp, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.List) != 1 || resp.List[0].ProtocolConfig != `{"remote_id":"short-04"}` {
		t.Fatalf("unexpected upstream discovery response: %#v", resp)
	}
	wantNumber := deviceNumber("east-wing", "short-04")
	if resp.List[0].DeviceNumber != wantNumber {
		t.Fatalf("device number %q, want %q", resp.List[0].DeviceNumber, wantNumber)
	}
}

func TestSameShortAddressOnDifferentBusesIsIsolated(t *testing.T) {
	first := deviceNumber("east-wing", "short-04")
	second := deviceNumber("west-wing", "short-04")
	if first == second {
		t.Fatal("same short address on different buses must have different platform IDs")
	}
	configs := map[string]map[string]any{
		"device-east": {"bridge_host": "gateway", "source_id": "east-wing", "remote_id": "short-04"},
		"device-west": {"bridge_host": "gateway", "source_id": "west-wing", "remote_id": "short-04"},
	}
	groups, _ := groupSources(configs)
	if len(groups) != 2 {
		t.Fatalf("different bus identities must not share a collection group, got %d", len(groups))
	}
}

func TestDiscoverRejectsMissingBridgeConfig(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"source_id": "lab-bus"}); err == nil {
		t.Fatal("expected bridge_host validation error")
	}
}

func TestCollectRejectsInvalidDaliserverFrame(t *testing.T) {
	addr := fakeDaliserver(t, func(_, _ byte) [4]byte { return [4]byte{9, 1, 42, 0} })
	_, err := Collect(context.Background(), testConfig(t, addr, 0))
	if err == nil {
		t.Fatal("expected malformed protocol response error")
	}
}

func TestCollectRejectsDaliserverTransferError(t *testing.T) {
	addr := fakeDaliserver(t, func(_, _ byte) [4]byte { return [4]byte{2, 255, 0, 0} })
	_, err := Collect(context.Background(), testConfig(t, addr, 0))
	if err == nil {
		t.Fatal("expected bus transfer error")
	}
}

func TestLiveSimulatorDiscoverCollect(t *testing.T) {
	host := os.Getenv("DALI_LIVE_HOST")
	if host == "" {
		t.Skip("set DALI_LIVE_HOST to verify live/sim.py over TCP")
	}
	port := 55825
	if raw := os.Getenv("DALI_LIVE_PORT"); raw != "" {
		var err error
		port, err = strconv.Atoi(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg := map[string]any{"bridge_host": host, "bridge_port": port, "source_id": "lab-dali2", "timeout_ms": 1000, "max_short_address": 0}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "short-00" {
		t.Fatalf("unexpected simulator discovery: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings["short-00"]
	if got["actual_level_raw"] != 127 || got["lamp_on"] != true {
		t.Fatalf("unexpected simulator telemetry: %#v", got)
	}
}
