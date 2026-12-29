package cli

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestEmptyPageFieldsUseLoadedCollectionMetadata(t *testing.T) {
	for _, key := range []string{"fields", "schema"} {
		ui := navigatorTUI{
			recordsState: RecordsQueryState{Collection: "posts"},
			collections:  []map[string]any{{"name": "posts", key: []any{map[string]any{"name": "title"}}}},
			observedCols: map[string]struct{}{},
		}
		ui.observeColumns()
		assert.Contains(t, ui.observedCols, "title")
		ui.recordsState.Fields = []string{"id"}
		ui.observedCols = map[string]struct{}{}
		ui.observeColumns()
		assert.NotContains(t, ui.observedCols, "title")
	}
}
