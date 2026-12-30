package web

import (
	"errors"
	"fmt"
)

// Failures in setting up a web terminal session: resolving the device, authenticating to it,
// and opening the SSH session behind the browser's connection.
var (
	ErrConnect            = errors.New("failed to connect to device")
	ErrSession            = errors.New("failed to create a session between the server to the agent")
	ErrGetAuth            = errors.New("failed to get auth data from key")
	ErrFindDevice         = errors.New("failed to find the device")
	ErrFindPublicKey      = errors.New("failed to get the public key from the server")
	ErrForbiddenPublicKey = errors.New("failed to use the public key for this action")
	ErrDataPublicKey      = errors.New("failed to parse the public key data")
	ErrPty                = errors.New("failed to request the pty to agent")
	ErrShell              = errors.New("failed to get the shell to agent")
	ErrAuthentication     = errors.New("failed to authenticate to device")
)

// Failures in framing the messages exchanged with the browser.
var (
	ErrConnReadMessageSocketWrite  = errors.New("failed to write the message's data to socket")
	ErrConnReadMessageJSONInvalid  = errors.New("failed to parse the message from json")
	ErrConnReadMessageKindInvalid  = errors.New("this kind of message is invalid")
	ErrApprovalNotAnswered         = errors.New("the browser did not answer the approval before it expired")
	ErrApprovalRefused             = errors.New("the login approval was refused")
	ErrConnWriteMessageFailedFrame = errors.New("failed to create frame")
	ErrApprovalCodeMissing         = errors.New("the gateway's approval challenge carried no code")
	ErrConnReadMessageInputTooLong = errors.New("input is too long, maximum allowed is 4096 runes")
)

// Failures in reading the parameters the browser passes when upgrading to a WebSocket.
var (
	ErrWebSocketGetToken      = errors.New("failed to get the token from query")
	ErrWebSocketGetDimensions = errors.New("failed to get terminal dimensions from query")
	ErrWebSocketGetIP         = errors.New("failed to get the client address")
	ErrWebSocketGetOffset     = errors.New("failed to get the output offset from query")
)

var (
	// ErrBridgeCredentialsNotFound is returned when the SSH bridge finds no parked credentials
	// for the connection, which means the handoff expired or was already consumed.
	ErrBridgeCredentialsNotFound = errors.New("failed to find the credentials")
	// ErrBridgeNoHostKey is returned when the bridge is given no host key of the SSH server,
	// leaving it nothing to pin its loopback connection to.
	ErrBridgeNoHostKey = errors.New("no host key of the SSH server to pin")
	// ErrBridgeDecryptPassword is returned, joined with the cause, when the parked credentials
	// hold a password the server cannot decrypt, so the bridge ends before it tries to log in
	// to the device.
	ErrBridgeDecryptPassword = errors.New("failed to decrypt the credentials' password")
	// ErrTerminalNotFound is returned when a resume or an end names a terminal the bridge does
	// not keep: one that never existed, one whose shell exited, one left detached past the
	// timeout, or one opened without resumable or through an API key, which the bridge never
	// keeps. A resume that lands while the shell is ending, because it exited or the timeout
	// fired, attaches instead, and its socket is closed as soon as the shell has ended.
	ErrTerminalNotFound = errors.New("failed to find the terminal")
	// ErrTerminalNotOwned is returned when a resume or an end names a terminal another account
	// opened, or when a resume names one this account opened from another namespace, which an end
	// accepts. A caller without an account, an API key or an administrator outside a namespace,
	// is always refused.
	ErrTerminalNotOwned = errors.New("the terminal belongs to another account")
	// ErrTerminalReplaced is sent to a browser whose terminal another browser resumed, as the
	// last message before its socket closes, so it stops instead of resuming the terminal back.
	// A browser that stopped reading misses it and resumes as after a drop.
	ErrTerminalReplaced = errors.New("the terminal was opened somewhere else")
	// ErrTerminalLimit is returned when an account that already keeps 128 resumable terminals,
	// attached or detached, across every namespace, opens another resumable one. The account has
	// to end one of them first.
	ErrTerminalLimit = errors.New("the account keeps as many terminals as it can")
	// ErrContainerRefused is sent before the reason a terminal in a container could not be opened.
	ErrContainerRefused = errors.New("the container's terminal was refused")
)

// Failures in reading the parameters of a session request.
var (
	ErrGetToken      = errors.New("token not found on request query")
	ErrGetIP         = errors.New("the client address was not resolved")
	ErrGetDimensions = errors.New("failed to get a terminal dimension")
	ErrGetOffset     = errors.New("failed to get a non-negative output offset")
)

// ErrCredentialsPasswordTooLong is returned for a web terminal password longer than
// maxPasswordLength bytes.
var ErrCredentialsPasswordTooLong = fmt.Errorf("the password is longer than %d bytes", maxPasswordLength)

// ErrCredentialsUsernameTooLong is returned for a web terminal username longer than
// maxUsernameLength characters.
var ErrCredentialsUsernameTooLong = fmt.Errorf("the username is longer than %d characters", maxUsernameLength)

// ErrCredentialsPublicKeyTooLong is returned for a web terminal public key longer than
// maxPublicKeyLength bytes.
var ErrCredentialsPublicKeyTooLong = fmt.Errorf("the public key is longer than %d bytes", maxPublicKeyLength)

// ErrCredentialsFingerprintTooLong is returned for a web terminal public key fingerprint longer
// than maxFingerprintLength bytes.
var ErrCredentialsFingerprintTooLong = fmt.Errorf("the fingerprint is longer than %d bytes", maxFingerprintLength)

// Refusals the browser is shown, as opposed to internal failures.
var (
	ErrAccessDenied = errors.New("access to the device has been denied")
)
