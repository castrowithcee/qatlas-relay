package protocol

import (
	"encoding/binary"
	"fmt"
	"time"
)

// FrameType names what a frame does.
type FrameType uint8

// Frame types of version 1. Unlike message fields, an unknown frame type ends the link.
const (
	FrameOpen     FrameType = 1 // opens a stream: kind, then an encoded message or nothing
	FrameData     FrameType = 2 // bytes of a stream, counted against its window
	FrameWindow   FrameType = 3 // allows the other side to send more bytes on a stream
	FrameFin      FrameType = 4 // the sender sends no more data on the stream
	FrameReset    FrameType = 5 // ends a stream in both directions at once, with a code
	FramePing     FrameType = 6 // asks for a FramePong with the same token
	FramePong     FrameType = 7
	FrameGoAway   FrameType = 8 // no new streams; with a code and the last stream that was accepted
	FrameDatagram FrameType = 9 // one packet of a datagram stream, outside the window and droppable
)

// StreamKind says what a stream carries.
type StreamKind uint8

// Stream kinds. KindUDP is reserved: version 1 answers it with CodeUnsupported.
const (
	KindControl StreamKind = 1
	KindTCP     StreamKind = 2
	KindUDP     StreamKind = 3
	// KindCheck asks whether a service takes connections, without using it. It carries an OpenService like KindTCP.
	KindCheck StreamKind = 4
)

// CheckVersion is the first version with KindCheck. On a link with an earlier one nobody sends it.
const CheckVersion Version = 2

// CheckTimeout bounds a check as a whole.
const CheckTimeout = 25 * time.Second

const (
	// FrameHeader is the size of type and stream ID in front of every payload.
	FrameHeader = 5
	// MaxFramePayload bounds a frame without its header.
	MaxFramePayload = 32 << 10
	// InitialWindow is what each side may send on a new stream before the first FrameWindow.
	InitialWindow = 64 << 10
)

// Frame is one unit on a link. Which fields count depends on Type.
type Frame struct {
	Type    FrameType
	Stream  uint32     // 0 for FramePing, FramePong and FrameGoAway
	Kind    StreamKind // FrameOpen
	Code    Code       // FrameReset, FrameGoAway
	Credit  uint32     // FrameWindow: further bytes allowed
	Last    uint32     // FrameGoAway: highest stream of the receiver that was accepted
	Token   uint64     // FramePing, FramePong
	Payload []byte     // FrameOpen, FrameData, FrameDatagram
}

// AppendFrame adds the encoded frame to dst.
func AppendFrame(dst []byte, f Frame) ([]byte, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	dst = append(dst, byte(f.Type))
	dst = binary.BigEndian.AppendUint32(dst, f.Stream)
	switch f.Type {
	case FrameOpen:
		dst = append(append(dst, byte(f.Kind)), f.Payload...)
	case FrameData, FrameDatagram:
		dst = append(dst, f.Payload...)
	case FrameWindow:
		dst = binary.BigEndian.AppendUint32(dst, f.Credit)
	case FrameReset:
		dst = binary.BigEndian.AppendUint16(dst, uint16(f.Code))
	case FramePing, FramePong:
		dst = binary.BigEndian.AppendUint64(dst, f.Token)
	case FrameGoAway:
		dst = binary.BigEndian.AppendUint16(dst, uint16(f.Code))
		dst = binary.BigEndian.AppendUint32(dst, f.Last)
	}
	return dst, nil
}

// fixedPayload is the payload size of the frame types that carry numbers.
var fixedPayload = map[FrameType]int{
	FrameWindow: 4, FrameFin: 0, FrameReset: 2, FramePing: 8, FramePong: 8, FrameGoAway: 6,
}

// ParseFrame decodes one frame. Payload aliases data.
func ParseFrame(data []byte) (Frame, error) {
	if len(data) < FrameHeader {
		return Frame{}, fmt.Errorf("%w: frame of %d bytes", ErrMalformed, len(data))
	}
	f := Frame{Type: FrameType(data[0]), Stream: binary.BigEndian.Uint32(data[1:])}
	p := data[FrameHeader:]
	if n, ok := fixedPayload[f.Type]; ok && n != len(p) {
		return Frame{}, fmt.Errorf("%w: frame type %d with %d bytes", ErrMalformed, f.Type, len(p))
	}
	switch f.Type {
	case FrameOpen:
		if len(p) == 0 {
			return Frame{}, fmt.Errorf("%w: open frame without kind", ErrMalformed)
		}
		f.Kind, f.Payload = StreamKind(p[0]), p[1:]
	case FrameData, FrameDatagram:
		f.Payload = p
	case FrameWindow:
		f.Credit = binary.BigEndian.Uint32(p)
	case FrameReset:
		f.Code = Code(binary.BigEndian.Uint16(p))
	case FramePing, FramePong:
		f.Token = binary.BigEndian.Uint64(p)
	case FrameGoAway:
		f.Code, f.Last = Code(binary.BigEndian.Uint16(p)), binary.BigEndian.Uint32(p[2:])
	}
	return f, f.check()
}

// check holds the rules that both directions share.
func (f Frame) check() error {
	ofLink := f.Type == FramePing || f.Type == FramePong || f.Type == FrameGoAway
	size := len(f.Payload)
	if f.Type == FrameOpen {
		size++
	}
	switch {
	case f.Type < FrameOpen || f.Type > FrameDatagram:
		return fmt.Errorf("%w: frame type %d", ErrMalformed, f.Type)
	case ofLink != (f.Stream == 0):
		return fmt.Errorf("%w: frame type %d on stream %d", ErrMalformed, f.Type, f.Stream)
	case size > MaxFramePayload:
		return fmt.Errorf("%w: frame payload of %d bytes", ErrMalformed, size)
	case f.Type == FrameOpen && f.Kind == 0, f.Type == FrameWindow && f.Credit == 0,
		(f.Type == FrameReset || f.Type == FrameGoAway) && f.Code == 0, f.Type == FrameData && size == 0:
		return fmt.Errorf("%w: frame type %d without content", ErrMalformed, f.Type)
	}
	return nil
}
