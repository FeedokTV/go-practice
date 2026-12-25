package domain

import (
	"time"
)

type EventType string

const (
	EventLike EventType = "like"
)

type AccountEvent struct {
	ID        string    `json:"id"`
	EventType EventType `json:"event_type"`
	Timestamp int       `json:"timestamp"` // two fast messages may have one timestamp, but still use for simplicity
}

func GenerateEvent(id string) (AccountEvent, error) {
	return AccountEvent{ID: id, EventType: EventLike, Timestamp: int(time.Now().UnixMilli())}, nil
}
