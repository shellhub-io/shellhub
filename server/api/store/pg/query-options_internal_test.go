package pg

import (
	"context"
	"database/sql"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

func TestDeviceListTagSortPath(t *testing.T) {
	options := &queryOptions{clock: clock.New()}
	db := bun.NewDB(&sql.DB{}, pgdialect.New())
	ctx := context.WithValue(context.Background(), CtxTableAlias, "device")
	tagSorted := options.Sort(&query.Sorter{By: "tag:serial", Order: query.OrderAsc})

	cases := []struct {
		description string
		matched     bool
	}{
		{description: "a platform restriction leaves the list free to walk the tag index", matched: false},
		{description: "a filter makes the list sort with a join", matched: true},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			restriction := options.WithDevicePlatform(false)
			if tc.matched {
				restriction = options.Match(&query.Filters{Data: []query.Filter{{
					Type:   query.FilterTypeProperty,
					Params: &query.FilterProperty{Name: "name", Operator: "contains", Value: "web"},
				}}})
			}

			wrapper, err := applyOptionsWrapped(ctx, db.NewSelect().TableExpr("devices AS device"), restriction, tagSorted)
			require.NoError(t, err)

			assert.NotNil(t, wrapper.tagSort)
			assert.Equal(t, tc.matched, wrapper.matched)
		})
	}
}
