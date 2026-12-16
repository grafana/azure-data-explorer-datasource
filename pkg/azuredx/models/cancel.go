package models

import "strings"

// IsSharedQueryCancelled reports whether ADX failed a query because the query run it was
// attached to was cancelled when that run's client disconnected. ADX does this when the
// query results cache is on and an identical query is already running: the second query
// reads the first run's result stream ("Read from IStreamSource failed"), and fails with
// E_QUERY_CANCELLED "Client disconnected" when the first client goes away.
//
// The caller must check that its own request was not cancelled; only then is the
// disconnected client someone else.
func IsSharedQueryCancelled(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if !strings.Contains(msg, "E_QUERY_CANCELLED") {
		return false
	}
	return strings.Contains(msg, "IStreamSource") || strings.Contains(msg, "Client disconnected")
}
