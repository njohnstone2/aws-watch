package main

// NotifierDeps carries the injected cold-start dependencies needed to build
// notifiers for an invocation.
type NotifierDeps struct {
	NewSlack    func(token string) slackPoster
	Token       string // legacy slack_token
	SecretValue string // value resolved from Destination.SecretRef
	Doer        HTTPDoer
	Secrets     SecretGetter
}

type NotifierFactory func(NotifierDeps, Destination) Notifier

// Registry maps config destination types to their adapter factories.
var Registry = map[string]NotifierFactory{
	"slack": func(d NotifierDeps, dest Destination) Notifier {
		token := d.Token
		if dest.SecretRef != "" {
			token = d.SecretValue
		}
		return &SlackNotifier{newSlack: d.NewSlack, token: token}
	},
	"grafana-oncall": func(d NotifierDeps, dest Destination) Notifier {
		doer := d.Doer
		if doer == nil {
			doer = newHTTPClient()
		}
		return &GrafanaOncallNotifier{doer: doer}
	},
}
