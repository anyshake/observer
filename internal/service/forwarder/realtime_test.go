package forwarder

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/timesource"
)

// The realtime command switches a connection to the realtime bus however
// TCP delivers its bytes: in one segment, split, LF-terminated, or
// coalesced with another command (anyshake/observer#45).
func TestRealtimeCommandByteSequences(t *testing.T) {
	cases := []struct {
		name     string
		segments []string
		realtime bool
	}{
		{"single CRLF write", []string{"AT+REALTIME=1\r\n"}, true},
		{"split across writes", []string{"AT+REALTIME", "=1\r\n"}, true},
		{"LF terminator", []string{"AT+REALTIME=1\n"}, true},
		{"coalesced off then on", []string{"AT+REALTIME=0\r\nAT+REALTIME=1\r\n"}, true},
		{"coalesced on then off", []string{"AT+REALTIME=1\r\nAT+REALTIME=0\r\n"}, false},
	}
	hw, port := startForwarder(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := dialForwarder(t, port)
			defer conn.Close()
			for _, segment := range tc.segments {
				if _, err := conn.Write([]byte(segment)); err != nil {
					t.Fatal(err)
				}
				// Give each write its own segment and its own Read.
				time.Sleep(20 * time.Millisecond)
			}
			if tc.realtime {
				expectBus(t, conn, func(e explorer.Event) { hw.EmitRealtime(e) }, "RTZ")
			} else {
				expectBus(t, conn, func(e explorer.Event) { hw.Emit(e) }, "NRZ")
			}
		})
	}
}

func startForwarder(t *testing.T) (*testsupport.Hardware, int) {
	t.Helper()
	_, handler := testsupport.OpenDAO(t)
	testsupport.InitStation(t, handler)
	port := freePort(t)
	if err := handler.SettingsSet(t.Context(), ID, "listen_host", action.String, 0, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := handler.SettingsSet(t.Context(), ID, "listen_port", action.Int, 0, int64(port)); err != nil {
		t.Fatal(err)
	}
	hw := testsupport.NewHardware()
	svc := New(t.Context(), hw, handler, timesource.New(nil))
	if err := svc.Init(t.Context()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { testsupport.StopService(t, svc) })
	hw.WaitSubscribed(t)
	hw.WaitSubscribedRealtime(t)
	waitRunning(t, svc, true)
	return hw, port
}

// expectBus emits events tagged with channel code `code` through `emit`
// until one arrives on conn. Only the bus the connection is subscribed to
// reaches it, so an arrival shows which bus that is.
func expectBus(t *testing.T, conn net.Conn, emit func(explorer.Event), code string) {
	t.Helper()
	event := explorer.Event{
		Timestamp:  time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC),
		SampleRate: 100,
		ChannelData: []explorer.ChannelData{{
			ChannelCode: code,
			ChannelId:   1,
			Data:        []int32{1, 2, 3},
		}},
	}
	deadline := time.Now().Add(2 * time.Second)
	buf := make([]byte, 512)
	for time.Now().Before(deadline) {
		emit(event)
		_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		n, err := conn.Read(buf)
		if n > 0 && strings.Contains(string(buf[:n]), code) {
			return
		}
		if err != nil && !isTimeout(err) {
			t.Fatalf("read: %v", err)
		}
	}
	t.Fatalf("no %s event within 2 s: the connection is not on that bus", code)
}
