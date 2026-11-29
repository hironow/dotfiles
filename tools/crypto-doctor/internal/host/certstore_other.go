//go:build !windows

package host

import "errors"

// PersonalCertificates: only Windows has a certificate store of this kind.
func (o OS) PersonalCertificates() ([][]byte, error) { return nil, errors.ErrUnsupported }
