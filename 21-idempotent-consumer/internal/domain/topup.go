package domain

import "time"

type EventType string

const (
	EventLike EventType = "like"
)

type TopupEvent struct {
	ID        string    `json:"id"`
	AccountID string    `json:"account_id"`
	Amount    int       `json:"amount"`
	Cents     int       `json:"cents"`
	SendedAt  time.Time `json:"sended_at"`
}
