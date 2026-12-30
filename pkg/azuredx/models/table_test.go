package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana-plugin-sdk-go/experimental"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tableFromJSONFile(name string) (tr *TableResponse, err error) {
	file, err := os.Open(path.Join("./testdata", name))
	if err != nil {
		return
	}
	defer file.Close() //nolint:errcheck
	return TableFromJSON(file)
}

func TestResponseToFrames(t *testing.T) {
	var serviceTags json.RawMessage
	var tags json.RawMessage
	var logs json.RawMessage
	_ = serviceTags.UnmarshalJSON([]byte("[{\"key\": \"cloud_RoleInstance\", \"value\": \"test-cloud-id\"},{\"key\": \"cloud_RoleName\", \"value\": \"test-app\"}]"))
	_ = tags.UnmarshalJSON([]byte("[{\"key\":\"appId\",\"value\":\"test-app\"}]"))
	_ = logs.UnmarshalJSON([]byte("[{\"timestamp\": 1687260450000,\"fields\": [{\"key\":\"key\", \"value\": \"test\"},{\"key\":\"value\", \"value\": \"value\"}]}]"))
	var emptyArray json.RawMessage
	_ = emptyArray.UnmarshalJSON([]byte("[]"))
	tests := []struct {
		name     string
		testFile string
		errorIs  assert.ErrorAssertionFunc
		frame    *data.Frame
		format   string
	}{
		{
			name:     "single bool should have extracted value",
			testFile: "print_true.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTable,
		},
		{
			name:     "supported types should load with values",
			testFile: "supported_types_with_vals.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTable,
		},
		{
			name:     "supported types should load with null values",
			testFile: "nulls_in_table.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTable,
		},
		{
			name:     "number should be converted to bool",
			testFile: "convert_number_to_bool.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTable,
		},
		{
			name:     "traces should be converted to dataframe appropriately",
			testFile: "adx_traces_table.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTrace,
		},
		{
			name:     "traces with empty dynamics should be converted to dataframe appropriately",
			testFile: "adx_traces_table_empty_dynamics.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeTrace,
		},
		{
			name:     "logs should be converted to dataframe appropriately",
			testFile: "adx_logs_table.json",
			errorIs:  assert.NoError,
			format:   data.VisTypeLogs,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			respTable, err := tableFromJSONFile(tt.testFile)
			if err != nil {
				t.Errorf("unable to run test '%v', could not load file '%v': %v", tt.name, tt.testFile, err)
			}

			frames, err := respTable.ToDataFrames("", tt.format)
			tt.errorIs(t, err)
			if err != nil {
				return
			}

			experimental.CheckGoldenJSONFrame(t, "./testdata/golden_data", tt.name, frames[0], false)
		})
	}

	t.Run("query with exceptions", func(t *testing.T) {
		_, err := tableFromJSONFile("query_with_exceptions.json")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Query execution lacks memory resources")
	})

	t.Run("query with object exceptions", func(t *testing.T) {
		_, err := tableFromJSONFile("query_with_object_exceptions.json")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "The results of this query exceed the set limit of 500000 records")
		assert.True(t, backend.IsDownstreamError(err))
	})

	t.Run("query with no rows", func(t *testing.T) {
		respTable, err := tableFromJSONFile("no_rows.json")
		assert.NoError(t, err)
		frames, err := respTable.ToDataFrames("", "")
		assert.NoError(t, err)
		assert.Empty(t, frames)
	})
}

func TestKustoExceptionUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		expected KustoException
	}{
		{
			name:     "string",
			data:     `"Query execution lacks memory resources to complete"`,
			expected: "Query execution lacks memory resources to complete",
		},
		{
			name:     "object uses the full message",
			data:     `{"error": {"code": "LimitsExceeded", "message": "Query execution has exceeded the allowed limits", "@message": "Query execution has exceeded the allowed limits (80DA0003): details"}}`,
			expected: "Query execution has exceeded the allowed limits (80DA0003): details",
		},
		{
			name:     "object without the full message",
			data:     `{"error": {"code": "TooManyRequests", "message": "Request is denied due to throttling."}}`,
			expected: "Request is denied due to throttling.",
		},
		{
			name:     "object with only a code",
			data:     `{"error": {"code": "Internal service error"}}`,
			expected: "Internal service error",
		},
		{
			name:     "object with an empty error keeps the raw JSON",
			data:     `{"error": {}}`,
			expected: `{"error": {}}`,
		},
		{
			name:     "unknown form keeps the raw JSON",
			data:     `{"unexpected": true}`,
			expected: `{"unexpected": true}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var e KustoException
			require.NoError(t, json.Unmarshal([]byte(tt.data), &e))
			assert.Equal(t, tt.expected, e)
		})
	}
}

func TestTableFromJSONExceptions(t *testing.T) {
	tests := []struct {
		name     string
		response string
		expected string
	}{
		{
			name:     "string",
			response: `{"Tables": [{"TableName": "Table_0", "Columns": [], "Rows": []}], "Exceptions": ["Query execution lacks memory resources to complete (80DA0007)"]}`,
			expected: "Query execution lacks memory resources to complete (80DA0007)",
		},
		{
			name:     "several objects",
			response: `{"Tables": [{"TableName": "Table_0", "Columns": [], "Rows": []}], "Exceptions": [{"error": {"code": "LimitsExceeded", "message": "Query execution has exceeded the allowed limits."}}, {"error": {"code": "TooManyRequests", "message": "Request is denied due to throttling."}}]}`,
			expected: "Query execution has exceeded the allowed limits. Request is denied due to throttling.",
		},
		{
			name:     "no tables",
			response: `{"Exceptions": [{"error": {"code": "LimitsExceeded", "message": "Query execution has exceeded the allowed limits."}}]}`,
			expected: "Query execution has exceeded the allowed limits.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := TableFromJSON(strings.NewReader(tt.response))
			require.Error(t, err)
			assert.Equal(t, tt.expected, err.Error())
			assert.True(t, backend.IsDownstreamError(err))
		})
	}
}

func TestTableFromJSONBodyReadError(t *testing.T) {
	// A response that is cut off in the middle of its rows, as when reading the body fails.
	const partialResponse = `{"Tables": [{"TableName": "Table_0", "Columns": [{"ColumnName": "n", "ColumnType": "int"}], "Rows": [[1], [2], `

	tests := []struct {
		name    string
		readErr error
		status  backend.RequestStatus
	}{
		{
			name:    "request cancelled",
			readErr: context.Canceled,
			status:  backend.RequestStatusCancelled,
		},
		{
			name:    "deadline exceeded",
			readErr: context.DeadlineExceeded,
			status:  backend.RequestStatusError,
		},
		{
			name:    "response body too large",
			readErr: fmt.Errorf("error: %w, response limit is set to: %d", httpclient.ErrResponseBodyTooLarge, 80000000),
			status:  backend.RequestStatusError,
		},
		{
			name:    "connection error",
			readErr: errors.New("read tcp 10.0.0.1:1234->10.0.0.2:443: read: connection timed out"),
			status:  backend.RequestStatusError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := io.MultiReader(strings.NewReader(partialResponse), iotest.ErrReader(tt.readErr))
			_, err := TableFromJSON(body)
			require.Error(t, err)
			assert.Equal(t, "failed to read the Azure Data Explorer response: "+tt.readErr.Error(), err.Error())
			assert.ErrorIs(t, err, tt.readErr)
			assert.True(t, backend.IsDownstreamError(err))
			assert.Equal(t, tt.status, backend.RequestStatusFromError(err))
		})
	}
}

func TestTableFromJSONBodyReadErrorAtEdges(t *testing.T) {
	const fullResponse = `{"Tables": [{"TableName": "Table_0", "Columns": [{"ColumnName": "n", "ColumnType": "int"}], "Rows": [[1], [2], [3]]}]}`

	tests := []struct {
		name    string
		body    io.Reader
		readErr error
	}{
		{
			// jsoniter returns io.EOF, not the read error, when its first read fails.
			name:    "read fails before any data",
			body:    iotest.ErrReader(context.Canceled),
			readErr: context.Canceled,
		},
		{
			// The SDK's response size limit returns the last bytes and the error in the same Read call.
			name:    "response size limit of the plugin SDK",
			body:    httpclient.MaxBytesReader(io.NopCloser(strings.NewReader(fullResponse)), 50),
			readErr: httpclient.ErrResponseBodyTooLarge,
		},
		{
			// net/http returns io.ErrUnexpectedEOF when the body is shorter than its Content-Length.
			name:    "body cut short by the connection",
			body:    io.MultiReader(strings.NewReader(fullResponse[:60]), iotest.ErrReader(io.ErrUnexpectedEOF)),
			readErr: io.ErrUnexpectedEOF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := TableFromJSON(tt.body)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to read the Azure Data Explorer response: ")
			assert.ErrorIs(t, err, tt.readErr)
			assert.True(t, backend.IsDownstreamError(err))
		})
	}

	t.Run("complete response, then a read error", func(t *testing.T) {
		// The read error comes after the whole response: the response is used.
		tr, err := TableFromJSON(io.MultiReader(strings.NewReader(fullResponse), iotest.ErrReader(context.Canceled)))
		require.NoError(t, err)
		require.Len(t, tr.Tables, 1)
		assert.Len(t, tr.Tables[0].Rows, 3)
	})
}

func TestTableFromJSONMalformedResponse(t *testing.T) {
	// The JSON is not a valid response: the decode error is returned as before and is not
	// marked as a downstream error.
	tests := []struct {
		name     string
		body     io.Reader
		contains string
	}{
		{
			name:     "wrong type",
			body:     strings.NewReader(`{"Tables": [{"TableName": "Table_0", "Rows": "not an array"}]}`),
			contains: "models.TableResponse.Tables",
		},
		{
			// The decoder returns a bare io.EOF here, so this checks that readErrorRecorder
			// does not record io.EOF as a read error.
			name:     "empty body",
			body:     strings.NewReader(""),
			contains: "EOF",
		},
		{
			name:     "body ends early without a read error",
			body:     strings.NewReader(`{"Tables": [{"TableName": "Table_0", "Columns": [{"ColumnNam`),
			contains: "unexpected end of input",
		},
		{
			// jsoniter goes on reading after a syntax error, so reading the body can still fail
			// later. The syntax error is what stopped decoding, so it is the error returned.
			name:     "syntax error, then a read error",
			body:     io.MultiReader(strings.NewReader(`{"Tables": [}`+strings.Repeat(" ", 1000)), iotest.ErrReader(context.Canceled)),
			contains: "expect { or n, but found }",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := TableFromJSON(tt.body)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.contains)
			assert.NotContains(t, err.Error(), "failed to read the Azure Data Explorer response")
			assert.NotErrorIs(t, err, context.Canceled)
			assert.False(t, backend.IsDownstreamError(err))
		})
	}
}

func TestGetPrimaryResultTable(t *testing.T) {
	tests := []struct {
		name              string
		tables            []Table
		expectedTableName string
		expectError       bool
	}{
		{
			name: "returns first table",
			tables: []Table{
				{TableName: "First", Columns: []Column{{ColumnName: "col1", ColumnType: "string"}}, Rows: []Row{[]interface{}{"value1"}}},
				{TableName: "Second", Columns: []Column{}, Rows: []Row{}},
			},
			expectedTableName: "First",
		},
		{
			name:        "returns error for empty response",
			tables:      []Table{},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &TableResponse{Tables: tt.tables}
			table, err := tr.getPrimaryResultTable()

			if tt.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedTableName, table.TableName)
			}
		})
	}
}

func TestTableResponse_ToADXTimeSeries(t *testing.T) {
	tests := []struct {
		name                  string
		testFile              string // use either file or table, not both
		testTable             *TableResponse
		errorIs               require.ErrorAssertionFunc
		seriesCountIs         require.ComparisonAssertionFunc
		seriesCount           int
		perSeriesValueCountIs require.ComparisonAssertionFunc
		perSeriesValueCount   int
	}{
		{
			name:                  "should load series response",
			testFile:              "adx_timeseries_multi_label_multi_value.json",
			seriesCountIs:         require.Equal,
			seriesCount:           8,
			perSeriesValueCountIs: require.Equal,
			perSeriesValueCount:   10,
		},
		{
			name:                  "should not err with null valued object column",
			testFile:              "adx_timeseries_null_value_column.json",
			seriesCountIs:         require.Equal,
			seriesCount:           8,
			perSeriesValueCountIs: require.Equal,
			perSeriesValueCount:   216,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.testFile != "" && tt.testTable != nil {
				t.Errorf("test logic error: test should not have both a testFile and a testTable")
			}
			var err error
			respTable := tt.testTable
			if tt.testFile != "" {
				respTable, err = tableFromJSONFile(tt.testFile)
				if err != nil {
					t.Errorf("unable to run test '%v', could not load file '%v': %v", tt.name, tt.testFile, err)
				}
			}

			initialFrames, err := respTable.ToDataFrames("T | select NotActualQuery", "")
			require.NoError(t, err)

			require.Equal(t, 1, len(initialFrames))

			convertedFrame, err := ToADXTimeSeries(initialFrames[0])
			require.NoError(t, err)

			tt.seriesCountIs(t, tt.seriesCount, len(convertedFrame.Fields)-1)
			for i, f := range convertedFrame.Fields {
				tt.perSeriesValueCountIs(t, tt.perSeriesValueCount, f.Len(), "for field named %v at index %v", f.Name, i)
			}
		})
	}
}

func TestTraceDynamicFields(t *testing.T) {
	response, err := TableFromJSON(strings.NewReader(`{"Tables":[{
		"Columns":[
			{"ColumnName":"references","ColumnType":"dynamic"},
			{"ColumnName":"warnings","ColumnType":"dynamic"},
			{"ColumnName":"stackTraces","ColumnType":"dynamic"}
		],
		"Rows":[[[{"refType":"EXTERNAL","spanID":"span","traceID":"trace"}],["slow request"],["frame 1\nframe 2"]]]
	}]}`))
	require.NoError(t, err)

	want := []string{
		`[{"refType":"EXTERNAL","spanID":"span","traceID":"trace"}]`,
		`["slow request"]`,
		`["frame 1\nframe 2"]`,
	}
	t.Run("trace", func(t *testing.T) {
		frames, err := response.ToDataFrames("", data.VisTypeTrace)
		require.NoError(t, err)
		require.Len(t, frames, 1)
		require.Len(t, frames[0].Fields, len(want))
		for i, field := range frames[0].Fields {
			if assert.Equal(t, data.FieldTypeJSON, field.Type(), field.Name) {
				assert.JSONEq(t, want[i], string(field.At(0).(json.RawMessage)), field.Name)
			}
		}
	})
	t.Run("table", func(t *testing.T) {
		frames, err := response.ToDataFrames("", data.VisTypeTable)
		require.NoError(t, err)
		require.Len(t, frames, 1)
		require.Len(t, frames[0].Fields, len(want))
		for i, field := range frames[0].Fields {
			if assert.Equal(t, data.FieldTypeString, field.Type(), field.Name) {
				assert.JSONEq(t, want[i], field.At(0).(string), field.Name)
			}
		}
	})
}

func TestTraceTagsAndLogs(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]string
	}{
		{
			name: "null tags serviceTags and logs",
			body: `{"Tables":[{"Columns":[
				{"ColumnName":"tags","ColumnType":"dynamic"},
				{"ColumnName":"serviceTags","ColumnType":"dynamic"},
				{"ColumnName":"logs","ColumnType":"dynamic"},
				{"ColumnName":"warnings","ColumnType":"dynamic"}
			],"Rows":[[null,null,null,null]]}]}`,
			want: map[string]string{
				"tags":        "null",
				"serviceTags": "null",
				"logs":        "null",
				"warnings":    "null",
			},
		},
		{
			name: "logs stored as a string",
			body: `{"Tables":[{"Columns":[
				{"ColumnName":"logs","ColumnType":"string"}
			],"Rows":[["[{\"timestamp\":1687260450000,\"fields\":{\"msg\":\"hi\"}}]"]]}]}`,
			want: map[string]string{
				"logs": `[{"timestamp":1687260450000,"fields":[{"key":"msg","value":"hi"}]}]`,
			},
		},
		{
			name: "empty tags string",
			body: `{"Tables":[{"Columns":[
				{"ColumnName":"tags","ColumnType":"string"}
			],"Rows":[[""]]}]}`,
			want: map[string]string{
				"tags": "null",
			},
		},
		{
			name: "empty logs string",
			body: `{"Tables":[{"Columns":[
				{"ColumnName":"logs","ColumnType":"string"}
			],"Rows":[[""]]}]}`,
			want: map[string]string{
				"logs": "null",
			},
		},
		{
			name: "tags object and logs array",
			body: `{"Tables":[{"Columns":[
				{"ColumnName":"tags","ColumnType":"dynamic"},
				{"ColumnName":"logs","ColumnType":"dynamic"}
			],"Rows":[[{"appId":"test-app"},[{"timestamp":1687260450000,"fields":{"key":"value"}}]]]}]}`,
			want: map[string]string{
				"tags": `[{"key":"appId","value":"test-app"}]`,
				"logs": `[{"timestamp":1687260450000,"fields":[{"key":"key","value":"value"}]}]`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, err := TableFromJSON(strings.NewReader(tt.body))
			require.NoError(t, err)
			frames, err := response.ToDataFrames("", data.VisTypeTrace)
			require.NoError(t, err)
			require.Len(t, frames, 1)
			require.Len(t, frames[0].Fields, len(tt.want))
			for _, field := range frames[0].Fields {
				want, ok := tt.want[field.Name]
				require.True(t, ok, field.Name)
				require.Equal(t, data.FieldTypeJSON, field.Type(), field.Name)
				got, ok := field.At(0).(json.RawMessage)
				require.Truef(t, ok, "%s: got %T", field.Name, field.At(0))
				assert.JSONEq(t, want, string(got), field.Name)
			}
		})
	}
}
