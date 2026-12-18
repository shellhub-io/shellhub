package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/spf13/cobra"
)

var (
	codeInLink         = regexp.MustCompile(`(?i)[?&]code=([^&#\s]+)`)
	notACodeCharacter  = regexp.MustCompile(`[^0-9A-Z]`)
	errNotADeviceCode  = errors.New("is not a device code; it is eight letters and digits, as in ABCD-2345, or the link the agent printed")
	errOnlyJSONOutput  = errors.New("the only output format is json")
	errPairingIsLegacy = errors.New("is a legacy namespace, which takes devices only through an install with its tenant id; pairing does not exist there")
)

func parseDeviceCode(input string) (string, error) {
	code := input
	if found := codeInLink.FindStringSubmatch(input); found != nil {
		code = found[1]
	}

	code = notACodeCharacter.ReplaceAllString(strings.ToUpper(code), "")
	if !pairingcode.IsValid(code, pairingcode.DeviceCodeLength) {
		return "", fmt.Errorf("%q %w", input, errNotADeviceCode)
	}

	return code, nil
}

type acceptedDevice struct {
	UID       string `json:"uid"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Tenant    string `json:"tenant"`
	OwnerID   string `json:"owner_id,omitempty"`

	paired bool
}

func (a acceptedDevice) target() string { return a.Namespace + "." + a.Name }

func (a acceptedDevice) print(out io.Writer, output string) error {
	if output == "json" {
		return json.NewEncoder(out).Encode(a)
	}

	switch {
	case !a.paired:
		_, err := fmt.Fprintf(out, "%s accepted\n", Printable(a.target()))

		return err
	case a.OwnerID != "":
		_, err := fmt.Fprintf(out, "%s joined %s as your device\n", Printable(a.target()), Printable(a.Namespace))

		return err
	default:
		_, err := fmt.Fprintf(out, "%s joined %s as a team device\n", Printable(a.target()), Printable(a.Namespace))

		return err
	}
}

func describeDevice(notice io.Writer, preview *models.DeviceLoginCodePreview) {
	details := make([]string, 0, 2) //nolint:mnd // the identity and the operating system

	if preview.Identity != nil && preview.Identity.MAC != "" {
		details = append(details, preview.Identity.MAC)
	}

	if preview.Info != nil && preview.Info.PrettyName != "" {
		details = append(details, preview.Info.PrettyName)
	}

	line := preview.Name
	if len(details) > 0 {
		line += " (" + strings.Join(details, ", ") + ")"
	}

	_, _ = fmt.Fprintln(notice, Printable(line))
}

// ReplacementError is a refused accept that would replace the offline device Old, which --replace
// confirms. It unwraps to the server's refusal.
type ReplacementError struct {
	Target string
	Old    string
	Cause  error
}

func (e *ReplacementError) Error() string {
	return fmt.Sprintf("accepting %s replaces the offline device %q; add --replace to confirm", e.Target, e.Old)
}

func (e *ReplacementError) Unwrap() error { return e.Cause }

func replacementRefused(err error, target string) error {
	if refused, ok := errors.AsType[*user.APIError](err); ok {
		if old := refused.Fields["replace"]; old != "" {
			return &ReplacementError{Target: target, Old: Printable(old), Cause: err}
		}
	}

	return err
}

func refusedIn(namespace string, err error) error {
	if _, replacing := errors.AsType[*ReplacementError](err); replacing {
		return err
	}

	return fmt.Errorf("%s: %w", namespace, err)
}

func resolveCode(ctx context.Context, s *session.Session, code string) (*models.DeviceLoginCodePreview, *session.Namespace, error) {
	namespaces := slices.Clone(s.Namespaces)

	for i := range namespaces {
		ns := &namespaces[i]

		cli, err := s.Client(ns.Tenant)
		if err != nil {
			return nil, nil, err
		}

		preview, err := cli.ResolveDeviceCode(ctx, code)

		switch {
		case err == nil:
			return preview, ns, nil
		case errors.Is(err, client.ErrNotFound), errors.Is(err, client.ErrUnauthorized), errors.Is(err, client.ErrForbidden):
		default:
			return nil, nil, err
		}
	}

	return nil, nil, fmt.Errorf("%w; it may also be a device of a namespace your sign-in does not cover, which `shellhub login` asks again", client.ErrNotFound)
}

func acceptRefused(ns *session.Namespace, device string, err error) error {
	return refusedIn(ns.Name, replacementRefused(err, Printable(ns.Name+"."+device)))
}

func acceptCode(ctx context.Context, notice io.Writer, s *session.Session, code, namespaceFlag string, replace bool) (*acceptedDevice, error) {
	preview, resolvedIn, err := resolveCode(ctx, s, code)
	if err != nil {
		return nil, fmt.Errorf("code %s: %w", code, err)
	}

	describeDevice(notice, preview)

	if preview.Kind == models.DeviceLoginCodeKindPairing {
		return acceptPairingCode(ctx, s, code, namespaceFlag, replace, preview)
	}

	return acceptDeviceCode(ctx, s, resolvedIn, namespaceFlag, replace, preview)
}

func pairingNamespace(ctx context.Context, s *session.Session, namespaceFlag string) (*session.Namespace, error) {
	ns, _, err := currentNamespace(ctx, s, namespaceFlag)
	if err != nil {
		return nil, err
	}

	if ns.Legacy {
		return nil, fmt.Errorf("%s %w", ns.Name, errPairingIsLegacy)
	}

	return ns, nil
}

func acceptPairingCode(ctx context.Context, s *session.Session, code, namespaceFlag string, replace bool, preview *models.DeviceLoginCodePreview) (*acceptedDevice, error) {
	ns, err := pairingNamespace(ctx, s, namespaceFlag)
	if err != nil {
		return nil, err
	}

	cli, err := s.Client(ns.Tenant)
	if err != nil {
		return nil, err
	}

	accepted, err := cli.AcceptPairing(ctx, code, ns.Tenant, replace)
	if err != nil {
		return nil, acceptRefused(ns, preview.Name, err)
	}

	device, err := cli.GetDevice(ctx, accepted.UID)
	if err != nil {
		return nil, err
	}

	return &acceptedDevice{UID: device.UID, Name: device.Name, Namespace: ns.Name, Tenant: ns.Tenant, OwnerID: accepted.OwnerID, paired: true}, nil
}

func acceptDeviceCode(ctx context.Context, s *session.Session, ns *session.Namespace, namespaceFlag string, replace bool, preview *models.DeviceLoginCodePreview) (*acceptedDevice, error) {
	if namespaceFlag != "" && namespaceFlag != ns.Name {
		return nil, fmt.Errorf("-n names %s, but the code belongs to %s", namespaceFlag, ns.Name)
	}

	cli, err := s.Client(ns.Tenant)
	if err != nil {
		return nil, err
	}

	if err := cli.AcceptDevice(ctx, preview.UID, replace); err != nil {
		return nil, acceptRefused(ns, preview.Name, err)
	}

	device, err := cli.GetDevice(ctx, preview.UID)
	if err != nil {
		return nil, err
	}

	return &acceptedDevice{UID: device.UID, Name: device.Name, Namespace: ns.Name, Tenant: ns.Tenant, OwnerID: "", paired: false}, nil
}

func newDeviceCommand() *cobra.Command {
	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "device",
		Short: "Accept devices into a namespace, this machine included",
	}

	command.AddCommand(newDeviceAcceptCommand(), newDeviceAddCommand())

	return command
}

func newDeviceAcceptCommand() *cobra.Command {
	var (
		namespace string
		replace   bool
		output    string
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "accept <code>",
		Short: "Accept the device whose code an agent printed",
		Long: "The code is the one `shellhub-agent pair` prints, as ABCD2345, ABCD-2345 or the whole link. " +
			"A device installed without a namespace goes into the namespace -n, " + namespaceEnv +
			", `shellhub namespace use` or the login's only namespace names; one installed with a namespace is accepted where it is.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if output != "" && output != "json" {
				return errOnlyJSONOutput
			}

			code, err := parseDeviceCode(args[0])
			if err != nil {
				return err
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			accepted, err := acceptCode(cmd.Context(), cmd.ErrOrStderr(), s, code, namespace, replace)
			if err != nil {
				return err
			}

			return accepted.print(cmd.OutOrStdout(), output)
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace a device without one goes into")
	command.Flags().BoolVar(&replace, "replace", false, "replace the offline device with the same identity, when the server asks")
	command.Flags().StringVarP(&output, "output", "o", "", "output format (json)")

	return command
}
