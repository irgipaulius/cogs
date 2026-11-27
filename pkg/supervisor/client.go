package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"
)

// Client talks to the supervisor unix socket.
type Client struct {
	SocketPath string
}

// Call performs one RPC.
func (c *Client) Call(req Request) (Response, error) {
	conn, err := net.DialTimeout("unix", c.SocketPath, 3*time.Second)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()
	b, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	b = append(b, '\n')
	if _, err := conn.Write(b); err != nil {
		return Response{}, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	if !sc.Scan() {
		return Response{}, fmt.Errorf("supervisor: empty response")
	}
	var resp Response
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		return Response{}, err
	}
	return resp, nil
}

// Watcher reads a metrics_watch stream.
type Watcher struct {
	conn net.Conn
	sc   *bufio.Scanner
	stop func() bool
}

// Watch opens a metrics_watch stream. The handshake is done when it returns:
// a refused request (bad session, missing permission) is a *RefusedError.
// Cancelling ctx or calling Close ends the stream.
func (c *Client) Watch(ctx context.Context, req Request) (*Watcher, error) {
	req.Op = "metrics_watch"
	var d net.Dialer
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	conn, err := d.DialContext(dctx, "unix", c.SocketPath)
	cancel()
	if err != nil {
		return nil, err
	}
	w := &Watcher{conn: conn, stop: context.AfterFunc(ctx, func() { _ = conn.Close() })}
	b, err := json.Marshal(req)
	if err == nil {
		_, err = conn.Write(append(b, '\n'))
	}
	if err != nil {
		w.Close()
		return nil, err
	}
	w.sc = bufio.NewScanner(conn)
	w.sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	if !w.sc.Scan() {
		w.Close()
		return nil, fmt.Errorf("supervisor: empty response")
	}
	var resp Response
	if err := json.Unmarshal(w.sc.Bytes(), &resp); err != nil {
		w.Close()
		return nil, err
	}
	if !resp.OK {
		w.Close()
		return nil, &RefusedError{Msg: resp.Error}
	}
	return w, nil
}

// Next blocks for the next event. It returns io.EOF when the supervisor ends
// the stream, or the read error after Close / context cancellation.
func (w *Watcher) Next() (WatchEvent, error) {
	var ev WatchEvent
	if !w.sc.Scan() {
		if err := w.sc.Err(); err != nil {
			return ev, err
		}
		return ev, io.EOF
	}
	err := json.Unmarshal(w.sc.Bytes(), &ev)
	return ev, err
}

// Close ends the stream.
func (w *Watcher) Close() {
	w.stop()
	_ = w.conn.Close()
}

// RefusedError is a request the supervisor rejected (auth or permission).
type RefusedError struct{ Msg string }

func (e *RefusedError) Error() string { return "supervisor: " + e.Msg }
