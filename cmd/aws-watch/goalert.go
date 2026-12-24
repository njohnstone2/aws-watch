package main

import (
	"context"
	"fmt"
	"strings"
)

// GoAlertNotifier adapts an AlertMessage to GoAlert's Generic Incoming API.
type GoAlertNotifier struct {
	doer    HTTPDoer
	baseURL string
	token   string
}

func (n *GoAlertNotifier) Type() string { return "goalert" }

type goalertPayload struct {
	Token   string `json:"token"`
	Summary string `json:"summary"`
	Details string `json:"details"`
	Dedup   string `json:"dedup"`
}

func (n *GoAlertNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	if n.baseURL == "" || n.token == "" {
		return fmt.Errorf("goalert url or integration token is empty")
	}
	alert := buildAlertMessage(ev)
	url := strings.TrimRight(n.baseURL, "/") + "/api/v2/generic/incoming"
	return postJSON(ctx, httpDoerOrNew(n.doer), url, goalertPayload{
		Token:   n.token,
		Summary: alert.Title,
		Details: alert.Details,
		Dedup:   alert.Dedup,
	}, nil)
}
