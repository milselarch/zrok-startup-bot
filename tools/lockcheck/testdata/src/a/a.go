package a

import "sync"

type S struct {
	mu sync.Mutex
	n  int
}

func (s *S) get() int       { s.mu.Lock(); defer s.mu.Unlock(); return s.n }
func (s *S) getLocked() int { return s.n }
func (s *S) wrapper() int   { return s.get() }

func (s *S) Bad() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get() // want `may acquire a.S.mu`
}

func (s *S) Transitive() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wrapper() // want `may acquire a.S.mu`
}

func (s *S) Closure() {
	f := func() { s.mu.Lock(); s.mu.Unlock() }
	s.mu.Lock()
	f() // want `may acquire a.S.mu`
	s.mu.Unlock()
}

func (s *S) Double() {
	s.mu.Lock()
	s.mu.Lock() // want `locked again`
}

func (s *S) Good() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getLocked()
}

func (s *S) Released() int {
	s.mu.Lock()
	s.n++
	s.mu.Unlock()
	return s.get()
}

func (s *S) Goroutine() {
	s.mu.Lock()
	defer s.mu.Unlock()
	go s.get()
}
