package output

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTextNumbersPreserveLegacyFormatAndLargeIntegers(t *testing.T) {
	nested := map[string]any{"values": []any{json.Number("3.00"), json.Number("9007199254740993")}}
	for _, tc := range []struct {
		input any
		want  string
	}{
		{json.Number("3.00"), "3"}, {json.Number("1000000"), "1e+06"},
		{json.Number("9007199254740993"), "9007199254740993"},
		{nested, `{"values":[3,9007199254740993]}`},
	} {
		assert.Equal(t, tc.want, FormatValue(tc.input))
	}
	assert.Equal(t, json.Number("3.00"), nested["values"].([]any)[0])
}
