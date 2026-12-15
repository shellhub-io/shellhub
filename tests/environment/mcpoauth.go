package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	mcpMetadataDirEnv = "SHELLHUB_TEST_MCP_METADATA_DIR"
	mcpMetadataHost   = "client-metadata"

	// MCPMetadataClientID is the client_id of the AI client whose metadata document a stack started
	// with [Config.MCPOAuthClientMetadata] serves: the document's own HTTPS URL.
	MCPMetadataClientID = "https://" + mcpMetadataHost + "/client.json"
	// MCPMetadataClientName is the name that document gives the client.
	MCPMetadataClientName = "metadata document client"
	// MCPMetadataRedirect is the loopback redirect URI that document registers, which any port
	// matches.
	MCPMetadataRedirect = "http://127.0.0.1/callback"
)

const mcpMetadataCaddyfile = `{
	auto_https off
	admin off
}

https://` + mcpMetadataHost + ` {
	tls /etc/client-metadata/cert.pem /etc/client-metadata/key.pem

	handle /client.json {
		header Cache-Control "max-age=60"
		header Content-Type application/json
		root * /etc/client-metadata
		file_server
	}

	handle {
		respond 404
	}
}
`

func mcpMetadataDir(stack string) (string, error) {
	return filepath.Abs(filepath.Join(stackArtifactsDir, "mcp-metadata", stack))
}

func (cfg Config) mcpMetadataLayer() (map[string]string, string, error) {
	dir, err := mcpMetadataDir(cfg.Name)
	if err != nil {
		return nil, "", err
	}

	certificate, err := SelfSignedCertificate(mcpMetadataHost)
	if err != nil {
		return nil, dir, err
	}

	if err := writeCertificate(dir, certificate); err != nil {
		return nil, dir, err
	}

	document, err := json.Marshal(map[string]any{
		"client_id":                  MCPMetadataClientID,
		"client_name":                MCPMetadataClientName,
		"redirect_uris":              []string{MCPMetadataRedirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return nil, dir, err
	}

	if err := os.WriteFile(filepath.Join(dir, "client.json"), document, 0o600); err != nil {
		return nil, dir, err
	}

	if err := os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte(mcpMetadataCaddyfile), 0o600); err != nil {
		return nil, dir, err
	}

	return map[string]string{
		mcpMetadataDirEnv: dir,
		"SHELLHUB_MCP_OAUTH_METADATA_PRIVATE_HOSTS": mcpMetadataHost,
	}, dir, nil
}
