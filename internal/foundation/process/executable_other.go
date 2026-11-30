//go:build (!linux && !windows) || (linux && !amd64)

package process

import "fmt"

func WithExecutableMemory(int, int64, func(ExecutableMemory) error) error {
	return fmt.Errorf("executable process memory requires Windows or Linux amd64")
}
