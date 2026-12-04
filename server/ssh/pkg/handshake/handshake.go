// Package handshake reports the algorithms that SSH key exchanges agree on, in logs and in
// Prometheus counters, so that an operator can see which peers still need classical algorithms
// before the server stops offering them.
package handshake

import (
	"github.com/prometheus/client_golang/prometheus"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// Algorithms is what one SSH key exchange agreed on. Cipher and MAC are those of the packets the
// local end receives. MAC is empty when Cipher is an AEAD cipher, which authenticates on its own.
type Algorithms struct {
	KeyExchange string
	HostKey     string
	Cipher      string
	MAC         string
}

// FromConn returns the algorithms of the last key exchange that conn completed. It returns false
// when conn does not expose them, which is the case for a nil conn and for a conn from
// [gossh.NewControlClientConn].
func FromConn(conn gossh.ConnMetadata) (Algorithms, bool) {
	withAlgorithms, ok := conn.(gossh.AlgorithmsConnMetadata)
	if !ok {
		return Algorithms{}, false
	}

	negotiated := withAlgorithms.Algorithms()
	if negotiated.KeyExchange == "" {
		return Algorithms{}, false
	}

	return Algorithms{
		KeyExchange: negotiated.KeyExchange,
		HostKey:     negotiated.HostKey,
		Cipher:      negotiated.Read.Cipher,
		MAC:         negotiated.Read.MAC,
	}, true
}

// Fields returns the algorithms as log fields.
func (a Algorithms) Fields() log.Fields {
	return log.Fields{
		"kex":      a.KeyExchange,
		"host_key": a.HostKey,
		"cipher":   a.Cipher,
		"mac":      a.MAC,
	}
}

// Peer names the other end of an SSH connection that the server takes part in.
type Peer string

const (
	// PeerClient is a user's SSH client that connects to the server.
	PeerClient Peer = "client"
	// PeerDevice is an agent that the server connects to through its tunnel.
	PeerDevice Peer = "device"
)

const perProcess = "Counted per server process; sum() across replicas for a fleet total."

// Meter counts SSH key exchanges and public-key authentications by their algorithms. The label
// values are algorithm names that x/crypto agreed on, so they can only be names that the server
// itself offers, and the series count stays bounded.
type Meter struct {
	handshakes *prometheus.CounterVec
	publicKeys *prometheus.CounterVec
}

// NewMeter returns a Meter with every counter at zero.
func NewMeter() *Meter {
	return &Meter{
		handshakes: prometheus.NewCounterVec(prometheus.CounterOpts{ //nolint:exhaustruct // a process-wide counter has no namespace, subsystem or constant labels
			Name: "shellhub_ssh_handshakes_total",
			Help: "SSH key exchanges completed, by peer and by the algorithms they agreed on. " + perProcess,
		}, []string{"peer", "key_exchange", "host_key", "cipher", "mac"}),
		publicKeys: prometheus.NewCounterVec(prometheus.CounterOpts{ //nolint:exhaustruct // a process-wide counter has no namespace, subsystem or constant labels
			Name: "shellhub_ssh_publickey_auths_total",
			Help: "User public-key signatures the SSH server verified and let proceed, with or without a pending approval, by signature algorithm. " + perProcess,
		}, []string{"algorithm"}),
	}
}

// Record counts one key exchange with peer that agreed on algorithms. A nil Meter counts nothing.
func (m *Meter) Record(peer Peer, algorithms Algorithms) {
	if m == nil {
		return
	}

	m.handshakes.WithLabelValues(string(peer), algorithms.KeyExchange, algorithms.HostKey, algorithms.Cipher, algorithms.MAC).Inc()
}

// RecordPublicKey counts one verified user public-key signature that used algorithm. A nil Meter
// counts nothing.
func (m *Meter) RecordPublicKey(algorithm string) {
	if m == nil {
		return
	}

	m.publicKeys.WithLabelValues(algorithm).Inc()
}

// Describe implements [prometheus.Collector].
func (m *Meter) Describe(ch chan<- *prometheus.Desc) {
	m.handshakes.Describe(ch)
	m.publicKeys.Describe(ch)
}

// Collect implements [prometheus.Collector].
func (m *Meter) Collect(ch chan<- prometheus.Metric) {
	m.handshakes.Collect(ch)
	m.publicKeys.Collect(ch)
}
