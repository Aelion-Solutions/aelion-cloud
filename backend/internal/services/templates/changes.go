package templates

import (
	"sync"
	"time"
)

// changeNotifyDelay merges the many small updates of one edit or sync.
const changeNotifyDelay = 300 * time.Millisecond

// changeNotifier tells other services that a template's revision or sync state changed.
type changeNotifier struct {
	mu       sync.Mutex
	listener func(templateID string)
	pending  map[string]bool
}

// SetChangeListener registers the function that runs after a template changed.
func (s *Service) SetChangeListener(listener func(templateID string)) {
	s.changes.mu.Lock()
	defer s.changes.mu.Unlock()
	s.changes.listener = listener
}

// NotifyChanged reports a change of templateID to the listener shortly afterwards.
func (s *Service) NotifyChanged(templateID string) {
	s.changes.mu.Lock()
	defer s.changes.mu.Unlock()
	listener := s.changes.listener
	if listener == nil || s.changes.pending[templateID] {
		return
	}
	if s.changes.pending == nil {
		s.changes.pending = map[string]bool{}
	}
	s.changes.pending[templateID] = true
	time.AfterFunc(changeNotifyDelay, func() {
		s.changes.mu.Lock()
		delete(s.changes.pending, templateID)
		s.changes.mu.Unlock()
		listener(templateID)
	})
}
