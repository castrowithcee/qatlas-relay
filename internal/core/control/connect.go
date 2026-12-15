package control

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

// OpConnect takes a client.Destination. The answer to it has no result; then both ends send records until each has sent
// its last one. Not every system can end one direction of a local channel, and a lost end must not look like a regular
// one, so the records say it.
const OpConnect Operation = "connect"

// Stream is a connection to a service. A handler that returns one leaves it to the channel, which closes it.
type Stream interface {
	io.ReadWriteCloser
	// CloseWrite ends the direction to the service. The other one goes on.
	CloseWrite() error
}

// A record is its kind, the length of its content in two bytes, and the content.
const (
	recordData   = 0
	recordEnd    = 1 // the last one of a direction
	recordFailed = 2 // a *core.Error; the connection is over
)

const maxRecord = 32 << 10

// records writes data as records. Its methods may run at the same time.
type records struct {
	mu   sync.Mutex
	conn io.Writer
}

func (r *records) put(kind byte, content []byte) error {
	record := append(binary.BigEndian.AppendUint16([]byte{kind}, uint16(len(content))), content...)
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.conn.Write(record)
	return err
}

func (r *records) Write(p []byte) (int, error) {
	sent := 0
	for sent < len(p) {
		n := min(len(p)-sent, maxRecord)
		if err := r.put(recordData, p[sent:sent+n]); err != nil {
			return sent, err
		}
		sent += n
	}
	return sent, nil
}

func (r *records) fail(err error) {
	if content, err := json.Marshal(worded(err)); err == nil {
		_ = r.put(recordFailed, content)
	}
}

// take reads records and passes their data to out, until the other end is gone or failed. It calls end at the last one
// of the direction.
func take(in io.Reader, out io.Writer, end func() error) error {
	var head [3]byte
	ended := false
	for {
		if _, err := io.ReadFull(in, head[:]); err != nil {
			return errGone
		}
		content := make([]byte, binary.BigEndian.Uint16(head[1:]))
		if _, err := io.ReadFull(in, content); err != nil {
			return errGone
		}
		var err error
		switch {
		case head[0] == recordFailed:
			e := &core.Error{}
			if err := json.Unmarshal(content, e); err != nil {
				return err
			}
			return e
		case ended || head[0] > recordFailed:
			return errors.New("unexpected record on the local channel")
		case head[0] == recordEnd:
			ended, err = true, end()
		default:
			_, err = out.Write(content)
		}
		if err != nil {
			return err
		}
	}
}

// errGone says that the other end of the channel closed it.
var errGone = errors.New("the running qrelay ended the connection")

// serveStream passes data between the program behind conn and stream, until both directions ended or one end is gone. A
// direction that breaks cuts the other one, so nobody takes cut data for complete.
func serveStream(conn net.Conn, in io.Reader, stream Stream) {
	out := &records{conn: conn}
	var left atomic.Int32 // directions that go on
	left.Store(2)
	ended := func() {
		if left.Add(-1) == 0 {
			_ = conn.Close()
		}
	}
	var both sync.WaitGroup
	both.Go(func() {
		if _, err := io.Copy(out, stream); err != nil {
			out.fail(err)
			_ = conn.Close()
			return
		}
		_ = out.put(recordEnd, nil)
		ended()
	})
	both.Go(func() {
		// It reads on after the end of its direction, to notice that the program is gone.
		err := take(in, stream, func() error { defer ended(); return stream.CloseWrite() })
		if err != errGone {
			out.fail(err)
		}
		_ = stream.Close()
		_ = conn.Close()
	})
	both.Wait()
}

// Connect reaches a service of another machine and passes data between it and the caller, until both directions ended.
// The end of in ends the direction to the service, and end is called when the service sends nothing more.
func Connect(ctx context.Context, dial Dialer, d client.Destination, in io.Reader, out io.Writer, end func() error) error {
	opening, cancel := context.WithTimeout(ctx, OpConnect.timeout())
	defer cancel()
	conn, err := dial(opening)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	late := context.AfterFunc(opening, func() { _ = conn.Close() })
	answers := bufio.NewReader(conn)
	if _, err := ask(conn, answers, OpConnect, d); err != nil {
		return err
	}
	if !late() {
		return noAnswer(opening.Err())
	}
	var sent, received atomic.Bool
	broken := make(chan error, 1)
	go func() {
		if err := send(&records{conn: conn}, in, &sent); err != nil {
			broken <- err
			_ = conn.Close()
		}
	}()
	err = take(answers, out, func() error { received.Store(true); return end() })
	select {
	case err := <-broken:
		return err
	default:
	}
	if err == errGone && sent.Load() && received.Load() {
		return nil
	}
	return err
}

// send passes all of in to the running role and then the end of the direction. It returns only an error of in: why the
// role takes nothing more shows in what it sends.
func send(to *records, in io.Reader, sent *atomic.Bool) error {
	p := make([]byte, maxRecord)
	for {
		n, err := in.Read(p)
		if n > 0 {
			if _, err := to.Write(p[:n]); err != nil {
				return nil
			}
		}
		if err == io.EOF {
			sent.Store(true)
			_ = to.put(recordEnd, nil)
			return nil
		}
		if err != nil {
			return err
		}
	}
}
