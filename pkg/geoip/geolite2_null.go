// Package geoip helps in geolocation operations.
package geoip

import (
	"io"
	"net"
)

type nullGeoLite struct{}

var _ Locator = (*nullGeoLite)(nil)

var _ io.Closer = (*nullGeoLite)(nil)

// NewNullGeoLite returns a no-op [Locator] that resolves every IP to an empty country and the
// zero Position, never failing. The server falls back to it in every edition when no GeoIP
// database opens.
func NewNullGeoLite() Locator {
	return &nullGeoLite{}
}

func (g *nullGeoLite) Close() error {
	return nil
}

func (g *nullGeoLite) GetCountry(_ net.IP) (string, error) {
	return "", nil
}

func (g *nullGeoLite) GetPosition(_ net.IP) (Position, error) {
	return Position{}, nil
}
