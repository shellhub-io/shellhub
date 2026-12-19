package geoip

import "net"

// Locator resolves an IP address to where it is. Implementations answer from a local database, so
// a lookup is offline and the answer is a guess with no confidence attached.
type Locator interface {
	// GetCountry returns an ISO country code.
	GetCountry(ip net.IP) (string, error)

	GetPosition(ip net.IP) (Position, error)
}
