package main

import (
	"context"
	"fmt"
)

// VictorOpsNotifier adapts an AlertMessage to the Splunk On-Call (VictorOps)
// REST endpoint. The endpoint URL contains the API key and routing key and is
// supplied as a secret.
type VictorOpsNotifier struct {
	doer     HTTPDoer
	endpoint string
}

func (n *VictorOpsNotifier) Type() string { return "victorops" }

type victorOpsPayload struct {
	MessageType       string `json:"message_type"`
	EntityID          string `json:"entity_id"`
	EntityDisplayName string `json:"entity_display_name"`
	StateMessage      string `json:"state_message"`
	Timestamp         int64  `json:"timestamp"`
}

func (n *VictorOpsNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	if n.endpoint == "" {
		return fmt.Errorf("victorops endpoint is empty")
	}
	alert := buildAlertMessage(ev)
	return postJSON(ctx, httpDoerOrNew(n.doer), n.endpoint, victorOpsPayload{
		MessageType:       "CRITICAL",
		EntityID:          alert.Dedup,
		EntityDisplayName: alert.Title,
		StateMessage:      alert.Details,
		Timestamp:         alertTimestamp(ev.Time),
	}, nil)
}
