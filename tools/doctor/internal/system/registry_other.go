//go:build !windows

package system

import "github.com/hironow/dotfiles/tools/doctor/port"

// PersistedEnv is empty: only Windows keeps an environment outside of every
// process.
type PersistedEnv struct{}

func (PersistedEnv) Get(port.Scope, string) (value string, set bool, err error) {
	return "", false, nil
}
