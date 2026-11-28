//go:build !unix

package lock

import "github.com/rs/zerolog/log"

type Lock struct{}

// Acquire is a no-op on platforms that do not support flock.
func Acquire(_ string) (*Lock, error) {
	log.Warn().Msg("Locking is not supported on this platform, concurrent runs are not prevented")
	return &Lock{}, nil
}

func (l *Lock) Release() error {
	return nil
}
