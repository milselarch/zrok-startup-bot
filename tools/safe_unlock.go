package tools

import "sync"

type SafeUnlock struct {
	once sync.Once
	mu   *sync.Mutex
}

func (u *SafeUnlock) Unlock() { u.once.Do(u.mu.Unlock) }

func LockOnce(mu *sync.Mutex) *SafeUnlock {
	mu.Lock()
	return &SafeUnlock{mu: mu}
}
