package test

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mi-bear/m5stack-monchi/internal/voice"
)

func TestParseEnrollLog(t *testing.T) {
	want := sampleTemplates(t)
	var log strings.Builder
	log.WriteString("boot message\r\n")
	for _, tmpl := range want {
		record, err := voice.AppendRecord(nil, tmpl)
		if err != nil {
			t.Fatal(err)
		}
		log.WriteString(voice.EnrollLinePrefix + hex.EncodeToString(record) + "\r\n")
		log.WriteString("debug: rms=1234\n")
	}
	got, err := voice.ParseEnrollLog(strings.NewReader(log.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d templates, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Key != want[i].Key || voice.Distance(got[i].Features, want[i].Features) != 0 {
			t.Errorf("template %d differs", i)
		}
	}
}

func TestParseEnrollLogEmpty(t *testing.T) {
	got, err := voice.ParseEnrollLog(strings.NewReader(""))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %d templates, err %v", len(got), err)
	}
}

func TestParseEnrollLogRejectsBadLines(t *testing.T) {
	record, _ := voice.AppendRecord(nil, sampleTemplates(t)[0])
	cases := map[string]string{
		"bad hex":      voice.EnrollLinePrefix + "zz\n",
		"short record": voice.EnrollLinePrefix + hex.EncodeToString(record[:5]) + "\n",
	}
	for name, input := range cases {
		if _, err := voice.ParseEnrollLog(strings.NewReader(input)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
