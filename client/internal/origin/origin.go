// Package origin compares web origins the way the command line client trusts a server: by scheme,
// host and port, as RFC 6454 defines them, with ASCII hosts only.
package origin

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// ErrForeign is returned, wrapped with the address at fault, when an address is off the origin
// the client trusts, or has a host that is not ASCII and so is on no origin.
var ErrForeign = errors.New("the server named an address off its own origin")

const maxRedirects = 10

func of(address *url.URL) (string, error) {
	host := address.Hostname()
	if strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", fmt.Errorf("%w: the host %q is not ASCII; name it in its xn-- form", ErrForeign, host)
	}

	port := address.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(address.Scheme)]
	}

	return strings.ToLower(address.Scheme) + "://" + strings.ToLower(host) + ":" + port, nil
}

// Same reports whether a and b are on one origin. It returns [ErrForeign] when either host is not
// ASCII.
func Same(a, b *url.URL) (bool, error) {
	first, err := of(a)
	if err != nil {
		return false, err
	}

	second, err := of(b)
	if err != nil {
		return false, err
	}

	return first == second, nil
}

// StayOn is an [http.Client] CheckRedirect that follows a redirect only to the origin of the first
// request, so an https request never moves to http. It returns [ErrForeign] for a redirect off
// that origin, and an error after 10 redirects.
func StayOn(request *http.Request, via []*http.Request) error {
	same, err := Same(request.URL, via[0].URL)
	if err != nil {
		return err
	}

	if !same {
		return fmt.Errorf("%w: a redirect to %s", ErrForeign, request.URL.Redacted())
	}

	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	return nil
}
