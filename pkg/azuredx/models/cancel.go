package models

import "strings"

// IsSharedQueryCancelled reports whether err is the ADX error for a query whose shared result
// stream was cancelled because a client disconnected: E_QUERY_CANCELLED together with
// IStreamSource and "Client disconnected". It does not check who disconnected; the caller must
// also check that its own request context is still live.
func IsSharedQueryCancelled(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "E_QUERY_CANCELLED") &&
		strings.Contains(msg, "IStreamSource") &&
		strings.Contains(msg, "Client disconnected")
}
