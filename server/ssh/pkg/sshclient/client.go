// Package sshclient builds SSH clients whose channels cannot stop the connection they share.
package sshclient

import (
	gossh "golang.org/x/crypto/ssh"
)

const pendingRequests = 64

// NewClient returns a [gossh.Client] over conn, as [gossh.NewClient] does, except that the requests
// of every channel it opens reach their reader through a bounded buffer. A request that arrives while
// that buffer is full is dropped, and refused when it wants a reply: a session that stops reading
// loses the requests that follow, which makes its Wait report [gossh.ExitMissingError] when one of
// them was the exit status, and the connection's other channels keep working.
func NewClient(conn gossh.Conn, chans <-chan gossh.NewChannel, reqs <-chan *gossh.Request) *gossh.Client {
	return gossh.NewClient(bufferedConn{Conn: conn}, chans, reqs)
}

type bufferedConn struct {
	gossh.Conn
}

func (c bufferedConn) OpenChannel(name string, data []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	channel, requests, err := c.Conn.OpenChannel(name, data)
	if err != nil {
		return nil, nil, err
	}

	return channel, bufferRequests(requests), nil
}

func bufferRequests(requests <-chan *gossh.Request) <-chan *gossh.Request {
	buffered := make(chan *gossh.Request, pendingRequests)

	go func() {
		defer close(buffered)

		for req := range requests {
			select {
			case buffered <- req:
			default:
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}
	}()

	return buffered
}
