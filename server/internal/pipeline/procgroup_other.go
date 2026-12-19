//go:build !unix

package pipeline

import "os/exec"

func ownGroup(cmd *exec.Cmd) {}
