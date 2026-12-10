package runner

import "os/exec"

// killGroupOnCancel keeps exec's default on Windows, which kills only the
// check process on cancellation.
func killGroupOnCancel(*exec.Cmd) {}
