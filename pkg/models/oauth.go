package models

import (
	"time"
)

// OAuthClient is a client that can ask a person to let it act for them on one protected resource:
// the command line, built in, on the API, or an AI client on the MCP endpoint. Its ID is the
// client_id it presents: a built-in client's fixed name, the HTTPS URL of its metadata document,
// which ShellHub fetched and keeps until ExpiresAt, or an identifier ShellHub handed out when the
// client registered itself.
type OAuthClient struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URI          string    `json:"uri"`
	RedirectURIs []string  `json:"redirect_uris"`
	Registered   bool      `json:"registered"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	// Resource is the path, under the issuer, of the one protected resource the client may get
	// tokens for.
	Resource string `json:"resource"`
	// BuiltIn marks a client the server itself defines, such as the command line client: it is
	// never swept, and no client may register itself under its name.
	BuiltIn bool `json:"built_in"`
	// Allowed reports that a person allowed the client once, or that it is built in; the sweep
	// spares an allowed registered client after its grants are gone.
	Allowed bool `json:"-"`
}

// OAuthGrant is what a person allowed one client on one machine: to act as them in the namespaces
// they ticked. Machine identifies the installation a built-in client was allowed on, the
// fingerprint of the key it keeps there, and MachineName is the name it shows for it; both are
// empty for every other client, and a person holds one grant per client and machine. SignedInAt is when the person last
// proved who they are for it, and ReauthProof whether a fresh proof is still unspent. TokenVersion
// is the person's token version when they allowed it, so revoking their tokens or changing their
// password ends it. ClientHost is the host the consent page showed the person when they allowed the
// client. ExpiresAt is when the grant ends, 30 days after the person last allowed the client,
// however much the client used it since.
type OAuthGrant struct {
	ID         string `json:"id"`
	UserID     string `json:"-"`
	ClientID   string `json:"client_id"`
	ClientName string `json:"client_name"`
	ClientURI  string `json:"client_uri"`
	ClientHost string `json:"client_host"`
	// ClientResource and ClientBuiltIn are the client's resource path and built-in mark, read
	// with the grant. ClientKind is the kind of client that resource serves, which the server
	// fills from its configuration for Connected apps.
	ClientResource string    `json:"-"`
	ClientKind     string    `json:"client_kind"`
	ClientBuiltIn  bool      `json:"client_built_in"`
	Machine        string    `json:"machine"`
	MachineName    string    `json:"machine_name"`
	TenantIDs      []string  `json:"namespaces"`
	SignedInAt     time.Time `json:"signed_in_at"`
	ReauthProof    bool      `json:"-"`
	TokenVersion   int       `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	LastUsedAt     time.Time `json:"last_used_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// OAuthRefreshToken is a refresh token's record, kept only as the digest of the token. Once it is
// used it records the digest of the token that replaced it and when.
type OAuthRefreshToken struct {
	Digest          string
	GrantID         string
	SuccessorDigest string
	RotatedAt       *time.Time
	CreatedAt       time.Time
}
