// Package events publishes server events to the connected web clients: docs/architecture/contract.md §5.6.
package events

import "sync"

const (
	TypeScan       = "scan"
	TypeLibrary    = "library"
	TypeNowPlaying = "nowPlaying"
)

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type LibraryData struct {
	Reason string `json:"reason"`
}

const (
	ReasonScan          = "scan"
	ReasonScanUnchanged = "scan_unchanged"
)

func Library(reason string) Event { return Event{Type: TypeLibrary, Data: LibraryData{Reason: reason}} }

const SubscriberBuffer = 32

type Bus struct {
	mu     sync.RWMutex
	nextID int
	subs   map[int]chan Event
}

func NewBus() *Bus { return &Bus{subs: map[int]chan Event{}} }

func (b *Bus) Publish(e Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default:
		}
	}
}

func (b *Bus) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, SubscriberBuffer)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[id] = ch
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, id)
			b.mu.Unlock()
			close(ch)
		})
	}
}

func (b *Bus) Subscribers() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}
