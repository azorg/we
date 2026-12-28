// File: "store_other.go"

//go:build !linux

package idx

// openStoreHandle fails closed on non-Linux platforms until native file
// boundary verification is done (see QA-0106).
func openStoreHandle(_ string, _ storeMode) (storeHandle, error) {
	return nil, errStoreUnsupported
}

// EOF: "store_other.go"
