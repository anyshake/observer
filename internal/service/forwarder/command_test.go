package forwarder

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestCommandReaderFraming(t *testing.T) {
	long := strings.Repeat("A", forwarderMaxCommandLength+1)
	cases := []struct {
		name   string
		chunks []string
		want   []string
	}{
		{"one CRLF command in one read", []string{"AT+REALTIME=1\r\n"}, []string{"AT+REALTIME=1"}},
		{"command split across reads", []string{"AT+REALTIME", "=1\r\n"}, []string{"AT+REALTIME=1"}},
		{"LF terminator", []string{"AT+REALTIME=1\n"}, []string{"AT+REALTIME=1"}},
		{"two commands in one read", []string{"AT+REALTIME=0\r\nAT+REALTIME=1\r\n"}, []string{"AT+REALTIME=0", "AT+REALTIME=1"}},
		{"CR and LF in different reads", []string{"AT+REALTIME=1\r", "\n"}, []string{"AT+REALTIME=1"}},
		{"one byte per read", strings.Split("AT+REALTIME=1\r\n", ""), []string{"AT+REALTIME=1"}},
		{"no terminator yet", []string{"AT+REALTIME=1"}, nil},
		{"empty line", []string{"\r\n"}, []string{""}},
		{"longest accepted line", []string{long[1:] + "\r\n"}, []string{long[1:]}},
		{"overlong line dropped, next line kept", []string{long, long, "tail\r\nAT+REALTIME=1\r\n"}, []string{"AT+REALTIME=1"}},
		{"overlong line in one read dropped", []string{long + "\nAT+REALTIME=1\n"}, []string{"AT+REALTIME=1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r commandReader
			var got []string
			for _, chunk := range tc.chunks {
				got = append(got, r.feed([]byte(chunk))...)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("commands = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommandReaderPendingIsBounded(t *testing.T) {
	var r commandReader
	junk := bytes.Repeat([]byte("x"), 4096)
	for i := 0; i < 1000; i++ {
		if got := r.feed(junk); got != nil {
			t.Fatalf("commands from junk without a line feed: %q", got)
		}
		if len(r.pending) > forwarderMaxCommandLength+1 {
			t.Fatalf("pending grew to %d bytes", len(r.pending))
		}
	}
	if got := r.feed([]byte("\nAT+REALTIME=1\r\n")); !reflect.DeepEqual(got, []string{"AT+REALTIME=1"}) {
		t.Fatalf("after junk: commands = %q", got)
	}
}

// Splitting a stream into reads at any points must not change the commands
// it carries: this is the property a TCP reader needs.
func FuzzCommandReaderChunking(f *testing.F) {
	f.Add([]byte("AT+REALTIME=0\r\nAT+REALTIME=1\r\n"), []byte{3, 9, 1})
	f.Add([]byte("AT+REALTIME=1\n"), []byte{1})
	f.Add(append(bytes.Repeat([]byte("y"), 200), "\r\nAT+REALTIME=1\r\n"...), []byte{7, 64, 2})
	f.Fuzz(func(t *testing.T, stream, cuts []byte) {
		var whole commandReader
		want := whole.feed(stream)

		var chunked commandReader
		var got []string
		rest := stream
		for i := 0; len(rest) > 0; i++ {
			n := 1
			if len(cuts) > 0 {
				n = int(cuts[i%len(cuts)])%17 + 1
			}
			if n > len(rest) {
				n = len(rest)
			}
			got = append(got, chunked.feed(rest[:n])...)
			rest = rest[n:]
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("chunked %q != whole %q for %q", got, want, stream)
		}
		for _, c := range want {
			if len(c) > forwarderMaxCommandLength || strings.ContainsAny(c, "\n") {
				t.Fatalf("command %q breaks the line bound", c)
			}
		}
	})
}
