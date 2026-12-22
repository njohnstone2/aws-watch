package main

import (
	"net/http"
)

// NotifierDeps carries the injected cold-start dependencies needed to build notifiers.
type NotifierDeps struct {
	NewSlack func(token string) slackPoster
	Token    string
	Doer     HTTPDoer
	Secrets  SecretGetter
}

type NotifierFactory func(NotifierDeps) Notifier

// Registry maps config destination types to their adapter factories.
var Registry = map[string]NotifierFactory{
	"slack": func(d NotifierDeps) Notifier {
		return &SlackNotifier{newSlack: d.NewSlack, token: d.Token}
	},
	"grafana-oncall": func(d NotifierDeps) Notifier {
		doer := d.Doer
		if doer == nil {
			doer = &http.Client{}
		}
		return &GrafanaOncallNotifier{doer: doer}
	},
}
