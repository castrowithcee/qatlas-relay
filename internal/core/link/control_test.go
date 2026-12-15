package link

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

func TestControlPassesOverUnknownMessages(t *testing.T) {
	var stream bytes.Buffer
	stream.Write([]byte{0, 0, 0, 3, 0xff, 0xfe, 1}) // a type no release knows
	c := NewControl(&stream)
	if err := c.Write(&protocol.OK{Request: 7}); err != nil {
		t.Fatal(err)
	}
	m, err := c.Read()
	if ok, is := m.(*protocol.OK); err != nil || !is || ok.Request != 7 {
		t.Fatalf("got %+v, err %v", m, err)
	}
}

func TestControlRefusesWhatIsTooLong(t *testing.T) {
	stream := bytes.NewBuffer(binary.BigEndian.AppendUint32(nil, maxControl+1))
	if _, err := NewControl(stream).Read(); !errors.Is(err, protocol.ErrMalformed) {
		t.Fatalf("err %v", err)
	}
}
