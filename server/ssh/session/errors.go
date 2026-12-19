package session

import (
	"errors"
	"fmt"
)

// The SSH gateway logs the specific cause of a billing or firewall denial and sends a generic banner.
var (
	ErrBillingBlock            = fmt.Errorf("Connection to this device is not available as your current namespace doesn't qualify for the free plan. To gain access, you'll need to contact the namespace owner to initiate an upgrade.\n\nFor a detailed estimate of costs based on your use-cases with ShellHub Cloud, visit our pricing page at https://www.shellhub.io/pricing. If you wish to upgrade immediately, navigate to https://cloud.shellhub.io/settings/billing. Your cooperation is appreciated.") //nolint:all
	ErrFirewallBlock           = errors.New("you cannot connect to this device because a firewall rule block your connection")
	ErrFirewallUnknown         = errors.New("failed to evaluate the firewall rule")
	ErrHost                    = errors.New("failed to get the device address")
	ErrDial                    = errors.New("failed to connect to device agent, please check the device connection")
	ErrHostKey                 = errors.New("failed to verify the device identity")
	ErrInvalidVersion          = errors.New("failed to parse device version")
	ErrUnsuportedPublicKeyAuth = errors.New("connections using public keys are not permitted when the agent version is 0.5.x or earlier")
	ErrEvaluatePublicKey       = errors.New("failed to evaluate the provided public key")
	ErrSeatAlreadySet          = errors.New("this seat was already set")
	ErrSeatNotFound            = errors.New("this seat has no agent channel")
	ErrTooManySeats            = errors.New("the session holds too many session channels")
	ErrTooManyForwards         = errors.New("the session holds too many port forwards")
	ErrClientClosing           = errors.New("the client connection is closing")
	ErrSandboxRequired         = errors.New("the device cannot build the sandbox the access policy requires")
	ErrSandboxReport           = errors.New("the device answered the sandbox request with something other than a report")
	ErrWebData                 = errors.New("failed to parse the web session data")
	ErrExecData                = errors.New("the exec session handoff carries no principal")
	ErrLicenseBlock            = fmt.Errorf("Connection blocked: your ShellHub instance has exceeded the maximum number of devices allowed by your license. Please contact support or remove unused devices.") //nolint:all

	ErrLicenseNotAuthorized = fmt.Errorf("Connection blocked: this ShellHub instance's license does not authorize this service. Please contact support.") //nolint:staticcheck,perfsprint // shown verbatim to the SSH client as a full sentence
)
