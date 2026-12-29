package host

import "os/exec"

func disarmThenReap(cmd *exec.Cmd, disarm func()) error {
	if !waitUntilExited(cmd.Process.Pid) {
		err := cmd.Wait()
		disarm()

		return err
	}

	disarm()

	return cmd.Wait()
}
