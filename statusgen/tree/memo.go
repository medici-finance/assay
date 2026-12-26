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

// stock is what was read before anybody asked for it, until somebody does.
type stock[K comparable, V any] struct {
	mu   sync.Mutex
	left map[K]V
	all  map[K]bool
}

func (s *stock[K, V]) put(k K, v V) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.left == nil {
		s.left, s.all = map[K]V{}, map[K]bool{}
	}
	s.left[k], s.all[k] = v, true
}

func (s *stock[K, V]) take(k K) (V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.left[k]
	delete(s.left, k)
	return v, ok
}

func (s *stock[K, V]) had(k K) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.all[k]
}
