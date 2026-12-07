package forwarder

import "bytes"

// forwarderMaxCommandLength bounds one command line, terminator excluded.
// A client that sends more than this without a line feed has the line
// discarded up to its next line feed, so a peer that never sends one cannot
// grow the buffer.
const forwarderMaxCommandLength = 64

// commandReader turns the byte stream a forwarder client sends into command
// lines. TCP is a byte stream: one Read may return part of a command, or
// several commands at once, so lines are reassembled here rather than
// assumed to arrive one per Read. A line ends with "\n"; a "\r" before it is
// dropped, so both CRLF and LF terminators are accepted.
type commandReader struct {
	pending    []byte
	discarding bool
}

// feed consumes data and returns the commands completed by it, in order,
// without their terminators.
func (r *commandReader) feed(data []byte) []string {
	var commands []string
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			if !r.discarding {
				r.pending = append(r.pending, data...)
				if len(r.pending) > forwarderMaxCommandLength+1 {
					r.pending = r.pending[:0]
					r.discarding = true
				}
			}
			return commands
		}
		line := data[:i]
		data = data[i+1:]
		if r.discarding {
			r.discarding = false
			continue
		}
		r.pending = append(r.pending, line...)
		command := bytes.TrimSuffix(r.pending, []byte("\r"))
		if len(command) <= forwarderMaxCommandLength {
			commands = append(commands, string(command))
		}
		r.pending = r.pending[:0]
	}
	return commands
}
