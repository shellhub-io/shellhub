package command

import "fmt"

const (
	sessionHelperArg          = "__shellhub_session__"
	sandboxedSessionHelperArg = "__shellhub_sandboxed_session__"
	sandboxProbeArg           = "__shellhub_sandbox_probe__"
	sandboxLaunchArg          = "__shellhub_sandbox_launch__"
	sandboxProbeLimited       = "limited"
	firstExtraFile            = 3
)

type sessionHelperArgs struct {
	uid     string
	gid     string
	groups  string
	home    string
	program string
	argv    []string
}

func (a sessionHelperArgs) encode(self string) []string {
	return append([]string{self, sessionHelperArg, a.uid, a.gid, a.groups, a.home, a.program}, a.argv...)
}

func decodeSessionHelperArgs(args []string) (sessionHelperArgs, bool) {
	const fields = 7
	if len(args) <= fields || args[1] != sessionHelperArg {
		return sessionHelperArgs{}, false
	}

	return sessionHelperArgs{uid: args[2], gid: args[3], groups: args[4], home: args[5], program: args[6], argv: args[fields:]}, true
}

func decodeSandboxedHelperArgs(args []string) (string, []string, bool) {
	if len(args) < 3 || args[1] != sandboxedSessionHelperArg {
		return "", nil, false
	}

	inner := make([]string, 0, len(args)-1)
	inner = append(inner, args[0], sessionHelperArg)

	return args[2], append(inner, args[3:]...), true
}

func becomeSessionUserFromArgs(uid, gid, groups, home string) error {
	parsedUID, err := parseID(uid)
	if err != nil {
		return fmt.Errorf("uid: %w", err)
	}

	parsedGID, err := parseID(gid)
	if err != nil {
		return fmt.Errorf("gid: %w", err)
	}

	parsedGroups, err := parseGroups(groups)
	if err != nil {
		return fmt.Errorf("groups: %w", err)
	}

	return prepareSession(parsedUID, parsedGID, parsedGroups, home)
}
