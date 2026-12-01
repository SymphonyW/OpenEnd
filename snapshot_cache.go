package main

import (
	"sync"
	"time"
)

// Share a recent scan across pages and coalesce overlapping requests.
const listSnapshotLifetime = 2 * time.Second

type listSnapshot[T any] struct {
	mu     sync.Mutex
	rows   []T
	readAt time.Time
}

func (s *listSnapshot[T]) get(scan func() ([]T, error)) ([]T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.readAt) < listSnapshotLifetime {
		return s.rows, nil
	}
	rows, err := scan()
	if err != nil {
		return nil, err
	}
	s.rows, s.readAt = rows, time.Now()
	return rows, nil
}

func (s *listSnapshot[T]) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readAt = time.Time{}
	s.rows = nil
}

func (a *App) invalidateProcessAndPortLists() {
	a.processList.invalidate()
	a.portList.invalidate()
}
