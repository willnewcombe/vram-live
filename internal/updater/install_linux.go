//go:build simulation

package updater

// Simulations exercise the transaction with synthetic images in a test
// directory. They must never be able to modify the running test process.
func CanInstall() bool { return false }

func Install(Release, []byte) (func() error, error) { return nil, errInstall }
