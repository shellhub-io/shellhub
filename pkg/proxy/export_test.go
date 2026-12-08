package proxy

import (
	"net/url"
	"time"
)

func NewDialerWithTimeout(scheme string, selectProxy func(*url.URL) (*url.URL, error), timeout time.Duration) *Dialer {
	dialer := NewDialer(scheme, selectProxy)
	dialer.timeout = timeout

	return dialer
}
