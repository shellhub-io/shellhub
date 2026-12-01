package web

import (
	"sync"
	"time"
)

type manager[T any] struct {
	ttl    time.Duration
	tokens *sync.Map
}

func newManager[T any](ttl time.Duration) *manager[T] {
	return &manager[T]{
		ttl:    ttl,
		tokens: new(sync.Map),
	}
}

func (m *manager[T]) save(id string, data T) {
	m.tokens.Store(id, data)

	go time.AfterFunc(m.ttl, func() {
		m.tokens.Delete(id)
	})
}

func (m *manager[T]) get(id string) (T, bool) {
	l, ok := m.tokens.LoadAndDelete(id)
	if !ok {
		var zero T

		return zero, false
	}

	v, ok := l.(T)

	return v, ok
}
