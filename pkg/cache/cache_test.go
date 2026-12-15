package cache

import (
	"context"
	"errors"
	"testing"

	cacheMock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGet(t *testing.T) {
	type Test struct {
		Value bool
	}

	cache := cacheMock.NewMockCache(t)

	type Expected struct {
		value *Test
		err   error
	}

	tests := []struct {
		description string
		key         string
		setup       func()
		expected    Expected
	}{
		{
			description: "fail to get the cache due a error",
			key:         "fail_with_error",
			setup: func() {
				cache.On("Get", mock.Anything, "fail_with_error", mock.Anything).
					Return(errors.New("failed with error")).
					Once()
			},
			expected: Expected{nil, errors.New("failed with error")},
		},
		{
			description: "fail to find this vaue from the cache",
			key:         "fail_when_not_found",
			setup: func() {
				cache.On("Get", mock.Anything, "fail_when_not_found", mock.Anything).
					Return(nil).
					Run(func(args mock.Arguments) {
						value, ok := args.Get(2).(**Test)
						require.True(t, ok)
						(*value) = nil
					}).
					Once()
			},
			expected: Expected{nil, ErrGetNotFound},
		},
		{
			description: "success to get data from cache",
			key:         "success",
			setup: func() {
				cache.On("Get", mock.Anything, "success", mock.Anything).
					Return(nil).
					Run(func(args mock.Arguments) {
						value, ok := args.Get(2).(**Test)
						require.True(t, ok)
						(*value) = &Test{
							Value: true,
						}
					}).Once()
			},
			expected: Expected{&Test{
				Value: true,
			}, nil},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			ctx := context.Background()

			test.setup()

			value, err := Get[Test](ctx, cache, test.key)
			assert.Equal(t, test.expected, Expected{
				value: value,
				err:   err,
			})
		})
	}
}

func TestIsNull(t *testing.T) {
	if !IsNull(NewNullCache()) {
		t.Fatal("the null cache reports itself as a real one")
	}

	if IsNull(&cacheMock.MockCache{}) {
		t.Fatal("another cache reports itself as the null one")
	}
}
