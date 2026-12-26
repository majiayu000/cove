package app

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// Preserve the existing parser's output for every line-ending spelling.
func sseDataReference(b []byte) ([]byte, string) {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	b = bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
	var data []byte
	event := ""
	for _, line := range bytes.Split(b, []byte("\n")) {
		key, value, ok := bytes.Cut(line, []byte(":"))
		if !ok {
			continue
		}
		value = bytes.TrimPrefix(value, []byte(" "))
		switch string(key) {
		case "data":
			if data != nil {
				data = append(data, '\n')
			}
			data = append(data, value...)
		case "event":
			event = string(value)
		}
	}
	if event == "" {
		var v struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(data, &v)
		event = v.Type
	}
	return data, event
}

func TestSSEDataMixedLineEndings(t *testing.T) {
	lines := []string{"event: first", "data: ", "data: λ: one", "event: later", ": note", "data:\twide", "data:", "ignored", "data: end"}
	for _, sep := range []string{"\n", "\r\n", "\r"} {
		for start := 0; start <= len(lines); start++ {
			for end := start; end <= len(lines); end++ {
				for _, trailing := range []string{"", sep, sep + sep} {
					b := append(bytes.Join(func() [][]byte {
						var out [][]byte
						for _, line := range lines[start:end] {
							out = append(out, []byte(line))
						}
						return out
					}(), []byte(sep)), trailing...)
					want, wantEvent := sseDataReference(b)
					got, event := sseData(b)
					if !reflect.DeepEqual(got, want) || event != wantEvent {
						t.Fatalf("input %q: (%q,%q) != (%q,%q)", b, got, event, want, wantEvent)
					}
				}
			}
		}
	}
	for _, b := range [][]byte{[]byte("data: {\"type\":\"end\"}\r\ndata:\r\revent:\n"), []byte("data: \n\rdata: a\r\ndata: b\n\rdata: c")} {
		want, wantEvent := sseDataReference(b)
		got, event := sseData(b)
		if !reflect.DeepEqual(got, want) || event != wantEvent {
			t.Fatalf("mixed %q: (%q,%q) != (%q,%q)", b, got, event, want, wantEvent)
		}
	}
}

func TestSSEDataAllocationBound(t *testing.T) {
	frame := append([]byte("event: complete\r\n"), bytes.Repeat([]byte(": unused metadata\r\n"), 4096)...)
	frame = append(frame, []byte("data: hi\r\n\r\n")...)
	n := testing.AllocsPerRun(30, func() {
		data, event := sseData(frame)
		if string(data) != "hi" || event != "complete" {
			panic("wrong parsed event")
		}
	})
	t.Logf("allocations per 4096-line frame: %.0f", n)
	if n > 3 {
		t.Fatalf("event parser allocated %.0f times, want at most 3", n)
	}
}
