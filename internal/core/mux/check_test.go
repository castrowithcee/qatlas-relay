package mux

import (
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

func TestCheckStreamsNeedVersion2(t *testing.T) {
	old, _ := pair(t, Config{}, Config{})
	_, err := old.Open(protocol.KindCheck, nil)
	wantCode(t, err, protocol.CodeUnsupported, false, false)

	// One that arrives on a link of version 1 is refused like other kinds that are not switched on.
	l, _ := raw(t, Config{Version: 1})
	sendRaw(t, l, protocol.Frame{Type: protocol.FrameOpen, Stream: 1, Kind: protocol.KindControl},
		protocol.Frame{Type: protocol.FrameOpen, Stream: 3, Kind: protocol.KindCheck})
	if f := expect(t, l, protocol.FrameReset); f.Stream != 3 || f.Code != protocol.CodeUnsupported {
		t.Fatalf("got %+v", f)
	}

	c, s := pair(t, Config{Version: 2}, Config{Version: 2})
	if _, in := open(t, c, s, protocol.KindCheck); in.Kind() != protocol.KindCheck {
		t.Fatalf("got kind %d", in.Kind())
	}
}
