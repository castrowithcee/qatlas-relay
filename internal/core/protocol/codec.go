package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"
)

// ErrMalformed is the cause of every decoding error. A peer that sends malformed data loses the connection or
// stream it came on.
var ErrMalformed = errors.New("malformed protocol data")

// MaxMessage bounds an encoded message, so a peer can not make the other side buffer more.
const MaxMessage = 60 << 10

// optionalTag is the first tag a receiver may ignore when it does not know it. An unknown tag below it is an
// error, because its sender relies on it.
const optionalTag = 128

// message is a value made of tagged fields. fields names every field once and serves both directions, so
// encoding and decoding can not drift apart.
type message interface {
	fields(c *codec)
}

// codec walks the fields of a message: tag (1 byte), length (2 bytes), value, in strictly ascending tag order.
// A missing field and an empty value are the same; the encoder leaves empty fields out.
type codec struct {
	decoding bool
	buf      []byte // encoding: output; decoding: rest of the input
	err      error
}

func encodeFields(m message) ([]byte, error) {
	c := &codec{}
	m.fields(c)
	if c.err == nil && len(c.buf) > MaxMessage {
		c.err = fmt.Errorf("%w: %d bytes, limit %d", ErrMalformed, len(c.buf), MaxMessage)
	}
	return c.buf, c.err
}

func decodeFields(m message, data []byte) error {
	if len(data) > MaxMessage {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrMalformed, len(data), MaxMessage)
	}
	if err := checkOrder(data); err != nil {
		return err
	}
	c := &codec{decoding: true, buf: data}
	m.fields(c)
	c.skipUnknown(256)
	return c.err
}

// checkOrder verifies the framing of all fields, so the walk after it only deals with content.
func checkOrder(data []byte) error {
	last := -1
	for len(data) > 0 {
		if len(data) < 3 {
			return fmt.Errorf("%w: truncated field", ErrMalformed)
		}
		tag, n := int(data[0]), int(binary.BigEndian.Uint16(data[1:]))
		switch {
		case tag <= last:
			return fmt.Errorf("%w: field %d out of order", ErrMalformed, tag)
		case n == 0:
			return fmt.Errorf("%w: field %d is empty", ErrMalformed, tag)
		case len(data) < 3+n:
			return fmt.Errorf("%w: truncated field %d", ErrMalformed, tag)
		}
		last, data = tag, data[3+n:]
	}
	return nil
}

func (c *codec) fail(tag byte, format string, args ...any) {
	if c.err == nil {
		c.err = fmt.Errorf("%w: field %d: %s", ErrMalformed, tag, fmt.Sprintf(format, args...))
	}
}

// skipUnknown drops optional fields below tag that the walk did not ask for and rejects the others.
func (c *codec) skipUnknown(tag int) {
	for c.err == nil && len(c.buf) > 0 && int(c.buf[0]) < tag {
		if c.buf[0] < optionalTag {
			c.fail(c.buf[0], "unknown and required")
			return
		}
		c.buf = c.buf[3+int(binary.BigEndian.Uint16(c.buf[1:])):]
	}
}

// raw moves one value whose length lies between lo and hi; lo 0 makes the field optional.
func (c *codec) raw(tag byte, v []byte, lo, hi int) []byte {
	if c.decoding {
		v = nil
		c.skipUnknown(int(tag))
		if c.err == nil && len(c.buf) > 0 && c.buf[0] == tag {
			n := int(binary.BigEndian.Uint16(c.buf[1:]))
			v, c.buf = c.buf[3:3+n], c.buf[3+n:]
		}
	}
	if c.err != nil {
		return nil
	}
	if len(v) < lo || len(v) > hi {
		c.fail(tag, "%d bytes, want %d to %d", len(v), lo, hi)
		return nil
	}
	if !c.decoding && len(v) > 0 {
		c.buf = append(c.buf, tag)
		c.buf = binary.BigEndian.AppendUint16(c.buf, uint16(len(v)))
		c.buf = append(c.buf, v...)
	}
	return v
}

func (c *codec) bytes(tag byte, v *[]byte, lo, hi int) {
	got := c.raw(tag, *v, lo, hi)
	if c.decoding {
		*v = append([]byte(nil), got...)
	}
}

// array moves a fixed size value. An all zero value counts as missing.
func (c *codec) array(tag byte, v []byte, required bool) {
	var in []byte
	if !allZero(v) {
		in = v
	}
	lo := 0
	if required {
		lo = len(v)
	}
	got := c.raw(tag, in, lo, len(v))
	if len(got) != 0 && len(got) != len(v) {
		c.fail(tag, "%d bytes, want %d", len(got), len(v))
		return
	}
	if c.decoding && len(got) > 0 {
		if allZero(got) {
			c.fail(tag, "zero value")
			return
		}
		copy(v, got)
	}
}

func allZero(v []byte) bool {
	for _, b := range v {
		if b != 0 {
			return false
		}
	}
	return true
}

// uint moves a number in exactly size bytes. Zero is the same as a missing field, so it never travels.
func (c *codec) uint(tag byte, v uint64, size int, required bool) uint64 {
	var full [8]byte
	binary.BigEndian.PutUint64(full[:], v)
	c.array(tag, full[8-size:], required)
	return binary.BigEndian.Uint64(full[:])
}

func (c *codec) uint16(tag byte, v *uint16, required bool) {
	*v = uint16(c.uint(tag, uint64(*v), 2, required))
}

func (c *codec) uint32(tag byte, v *uint32, required bool) {
	*v = uint32(c.uint(tag, uint64(*v), 4, required))
}

func (c *codec) uint64(tag byte, v *uint64, required bool) {
	*v = c.uint(tag, *v, 8, required)
}

func (c *codec) flag(tag byte, v *bool) {
	var n uint64
	if *v {
		n = 1
	}
	n = c.uint(tag, n, 1, false)
	if n > 1 {
		c.fail(tag, "flag %d", n)
	}
	*v = n == 1
}

// text moves a string that people read. Control characters are refused, so no peer reaches a terminal with it.
func (c *codec) text(tag byte, v *string, required bool) { c.textUpTo(tag, v, required, MaxName) }

func (c *codec) textUpTo(tag byte, v *string, required bool, hi int) {
	lo := 0
	if required {
		lo = 1
	}
	got := string(c.raw(tag, []byte(*v), lo, hi))
	if !printable(got) {
		c.fail(tag, "not printable text")
		return
	}
	if c.decoding {
		*v = got
	}
}

// checkName applies the rules of text to an entry of a list.
func checkName(s string) error {
	if s == "" || len(s) > MaxName || !printable(s) {
		return fmt.Errorf("%w: name", ErrMalformed)
	}
	return nil
}

// ValidName reports whether s can be the name of a person, a machine, a service or the relay.
func ValidName(s string) bool { return checkName(s) == nil }

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// versions moves a version range as two numbers in one field.
func (c *codec) versions(tag byte, v *Range, required bool) {
	n := uint32(v.Min)<<16 | uint32(v.Max)
	c.uint32(tag, &n, required)
	if n == 0 {
		return
	}
	got := Range{Min: Version(n >> 16), Max: Version(n)}
	if !got.valid() {
		c.fail(tag, "version range %d to %d", got.Min, got.Max)
		return
	}
	*v = got
}

// list moves entries as one field: each entry has a 2 byte length in front. move serves one entry, encoding or
// decoding it like fields does for a message.
func list[T any](c *codec, tag byte, v *[]T, limit int, encode func(T) ([]byte, error), decode func([]byte) (T, error)) {
	var body []byte
	if !c.decoding {
		if len(*v) > limit {
			c.fail(tag, "%d entries, limit %d", len(*v), limit)
			return
		}
		for _, e := range *v {
			b, err := encode(e)
			if err != nil || len(b) == 0 || len(b) > MaxMessage {
				c.fail(tag, "entry of %d bytes: %v", len(b), err)
				return
			}
			body = binary.BigEndian.AppendUint16(body, uint16(len(b)))
			body = append(body, b...)
		}
	}
	body = c.raw(tag, body, 0, MaxMessage)
	if !c.decoding {
		return
	}
	*v = nil
	for len(body) > 0 && c.err == nil {
		if len(*v) == limit {
			c.fail(tag, "more than %d entries", limit)
			return
		}
		if len(body) < 2 || len(body) < 2+int(binary.BigEndian.Uint16(body)) || binary.BigEndian.Uint16(body) == 0 {
			c.fail(tag, "truncated entry")
			return
		}
		n := int(binary.BigEndian.Uint16(body))
		e, err := decode(body[2 : 2+n])
		if err != nil {
			c.fail(tag, "entry: %v", err)
			return
		}
		*v, body = append(*v, e), body[2+n:]
	}
}

// nested moves a list of values that are made of fields themselves.
func nested[T any, P interface {
	*T
	message
}](c *codec, tag byte, v *[]T, limit int) {
	list(c, tag, v, limit,
		func(e T) ([]byte, error) { return encodeFields(P(&e)) },
		func(b []byte) (T, error) {
			var e T
			err := decodeFields(P(&e), b)
			return e, err
		})
}

// nest moves one value made of fields.
func nest(c *codec, tag byte, m message, required bool) {
	lo := 0
	if required {
		lo = 1
	}
	if c.decoding {
		if b := c.raw(tag, nil, lo, MaxMessage); len(b) > 0 && c.err == nil {
			c.err = decodeFields(m, b)
		}
		return
	}
	b, err := encodeFields(m)
	if c.err == nil {
		c.err = err
	}
	c.raw(tag, b, lo, MaxMessage)
}
