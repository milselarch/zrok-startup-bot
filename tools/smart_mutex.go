package tools

import "sync"

type SmartMutexUnlock struct {
	// Note that this only works within a single goroutine
	smartMutex   *SmartMutex
	targetLockID uint
}

func (smu *SmartMutexUnlock) Unlock() bool {
	sm := smu.smartMutex
	if sm == nil {
		return false
	}
	sm.innerMu.Lock()
	defer sm.innerMu.Unlock()

	if smu.targetLockID == 0 {
		return false
	}
	if sm.heldLockID != smu.targetLockID {
		return false
	}

	sm.mu.Unlock()
	sm.heldLockID = 0
	return true
}

type SmartMutex struct {
	mu         sync.Mutex
	innerMu    sync.Mutex
	heldLockID uint
	lockID     uint
}

func (sm *SmartMutex) GetIsLocked() bool {
	// stupid language doesn't have a way of checking if mutex is held,
	// so we just acquire it and return true if acquisition fails
	// (which means it was locked)
	if sm.mu.TryLock() {
		defer sm.mu.Unlock()
		return false
	}
	return true
}

func (sm *SmartMutex) Lock() SmartMutexUnlock {
	sm.innerMu.Lock()
	defer sm.innerMu.Unlock()

	if sm.heldLockID == 0 {
		sm.mu.Lock()
		sm.lockID++
		sm.heldLockID = sm.lockID

		return SmartMutexUnlock{
			smartMutex:   sm,
			targetLockID: sm.lockID,
		}
	}

	return SmartMutexUnlock{
		smartMutex:   sm,
		targetLockID: 0,
	}
}
