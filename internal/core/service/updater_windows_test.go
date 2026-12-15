package service

import (
	"encoding/binary"
	"encoding/xml"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestUpdaterTask(t *testing.T) {
	raw, err := updaterDefinition(`C:\Program Files\A & B\qrelay.exe`, time.Date(2030, 1, 2, 3, 4, 5, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	if units[0] != 0xfeff {
		t.Fatal("the byte order mark is missing")
	}
	text := strings.Replace(string(utf16.Decode(units[1:])), ` encoding="UTF-16"`, "", 1)
	var task struct {
		Start   string `xml:"Triggers>TimeTrigger>StartBoundary"`
		User    string `xml:"Principals>Principal>UserId"`
		Command string `xml:"Actions>Exec>Command"`
		Args    string `xml:"Actions>Exec>Arguments"`
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		t.Fatal(err)
	}
	if task.Start != "2030-01-02T03:19:05" || task.User != "S-1-5-18" || task.Command != `C:\Program Files\A & B\qrelay.exe` ||
		task.Args != "update auto run" {
		t.Fatalf("got %+v", task)
	}
}
