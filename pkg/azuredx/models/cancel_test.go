package models

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// Error text returned by ADX when the shared query run is cancelled, copied from a real response.
const sharedRunCancelledMessage = "Query execution has resulted in error (0x80131500): Partial query failure: 0x80131500 (message: Read from IStreamSource failed ===> One or more errors occurred. (Partial query failure: Query was cancelled (E_QUERY_CANCELLED). (message: 'Client disconnected, or client connection has been cut (E_QUERY_CANCELLED): ')): )."

func TestIsSharedQueryCancelled(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"shared run cancelled", errors.New(sharedRunCancelledMessage), true},
		{"shared run cancelled, short form", errors.New("Partial query failure: 0x80131500 (message: Read from IStreamSource failed ===> One or more errors occurred. (Client disconnected, or client connection has been cut (E_QUERY_CANCELLED)): )."), true},
		{"shared run cancelled for another reason", errors.New("Query execution has resulted in error (0x80131500): Partial query failure: 0x80131500 (message: Read from IStreamSource failed ===> One or more errors occurred. (Query execution has resulted in error (0x0): Query cancelled (E_QUERY_CANCELLED).): )."), false},
		{"client disconnected without stream", errors.New("Client disconnected, or client connection has been cut (E_QUERY_CANCELLED)"), false},
		{"cancelled for another reason", errors.New("Query was cancelled (E_QUERY_CANCELLED)"), false},
		{"runaway query", errors.New("Partial query failure: Low memory condition (E_LOW_MEMORY_CONDITION)"), false},
		{"semantic error", errors.New("Semantic error: 'MyTable' could not be resolved"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, IsSharedQueryCancelled(tt.err))
		})
	}
}

func TestPropertiesWithoutResultsCache(t *testing.T) {
	p := NewConnectionProperties(&DatasourceSettings{DataConsistency: "weakconsistency", CacheMaxAge: "5m", ServerTimeoutValue: "00:05:00"}, nil)

	got := p.WithoutResultsCache()

	require.Equal(t, "", got.Options.CacheMaxAge)
	require.Equal(t, "weakconsistency", got.Options.DataConsistency)
	require.Equal(t, "00:05:00", got.Options.ServerTimeout)
	require.Equal(t, "5m", p.Options.CacheMaxAge, "original properties must not change")

	var nilProps *Properties
	require.Nil(t, nilProps.WithoutResultsCache())
}
