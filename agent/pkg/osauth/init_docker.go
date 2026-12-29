//go:build docker

package osauth

func init() {
	DefaultPasswdFilename = "/host/etc/passwd" //nolint:gosec // the path of a file, not a credential
	DefaultShadowFilename = "/host/etc/shadow"
	DefaultGroupFilename = "/host/etc/group"
}
