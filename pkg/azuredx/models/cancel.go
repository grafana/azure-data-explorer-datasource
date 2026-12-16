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
	// IStreamSource shows that the query was reading another run's result stream. Without
	// it, a retry would only repeat the same query.
	msg := err.Error()
	return strings.Contains(msg, "E_QUERY_CANCELLED") && strings.Contains(msg, "IStreamSource")
}
