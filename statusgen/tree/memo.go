package tree

import "sync"

// memo works out each answer once, whoever asks, and holds up nobody who asks for another one.
type memo[K comparable, V any] struct {
	mu    sync.Mutex
	known map[K]func() V
}

func (m *memo[K, V]) get(k K, read func() V) V {
	m.mu.Lock()
	f, ok := m.known[k]
	if !ok {
		if m.known == nil {
			m.known = map[K]func() V{}
		}
		f = sync.OnceValue(read)
		m.known[k] = f
	}
	m.mu.Unlock()
	return f()
}
