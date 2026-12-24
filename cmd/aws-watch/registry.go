package main

import (
	"fmt"
	"net/url"
	"strings"
)

// NotifierDeps carries the injected cold-start dependencies needed to build
// notifiers for an invocation.
type NotifierDeps struct {
	NewSlack    func(token string) slackPoster
	SecretValue string // value resolved from Destination.SecretRef
	Doer        HTTPDoer
}

type NotifierFactory func(NotifierDeps, Destination) Notifier

// Registry maps config destination types to their adapter factories.
var Registry = map[string]NotifierFactory{
	"slack": func(d NotifierDeps, dest Destination) Notifier {
		return &SlackNotifier{newSlack: d.NewSlack, token: d.SecretValue}
	},
	"grafana-oncall": func(d NotifierDeps, dest Destination) Notifier {
		return &GrafanaOncallNotifier{doer: httpDoerOrNew(d.Doer), webhookURL: d.SecretValue}
	},
	"discord": func(d NotifierDeps, dest Destination) Notifier {
		return &DiscordNotifier{doer: httpDoerOrNew(d.Doer), webhookURL: d.SecretValue}
	},
	"goalert": func(d NotifierDeps, dest Destination) Notifier {
		baseURL, _ := dest.Extra["url"].(string)
		return &GoAlertNotifier{doer: httpDoerOrNew(d.Doer), baseURL: baseURL, token: d.SecretValue}
	},
	"victorops": func(d NotifierDeps, dest Destination) Notifier {
		return &VictorOpsNotifier{doer: httpDoerOrNew(d.Doer), endpoint: d.SecretValue}
	},
}

func httpDoerOrNew(doer HTTPDoer) HTTPDoer {
	if doer == nil {
		return newHTTPClient()
	}
	return doer
}

// secretRequiredTypes lists destination types whose credentials must be
// supplied explicitly via secret-ref.
var secretRequiredTypes = map[string]bool{
	"slack":          true,
	"grafana-oncall": true,
	"discord":        true,
	"goalert":        true,
	"victorops":      true,
}

// allowedExtraFields lists optional non-secret keys accepted per destination
// type. Any other key captured by Destination.Extra is a config typo.
var allowedExtraFields = map[string]map[string]bool{
	"slack":          {},
	"grafana-oncall": {},
	"discord":        {},
	"goalert":        {"url": true},
	"victorops":      {},
}

// validateDestination checks required secrets, extra fields, and required
// non-secret config for a destination. Errors are non-fatal and reported by
// the caller.
func validateDestination(dest Destination, secretValue string) error {
	for key := range dest.Extra {
		if !allowedExtraFields[dest.Type][key] {
			return fmt.Errorf("unknown config field %q for destination type %q", key, dest.Type)
		}
	}
	if dest.Type == "goalert" {
		raw, _ := dest.Extra["url"].(string)
		parsed, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("goalert destination requires a valid http(s) url")
		}
	}
	if secretRequiredTypes[dest.Type] && dest.SecretRef == "" {
		return fmt.Errorf("destination type %q requires secret-ref", dest.Type)
	}
	if dest.SecretRef != "" && secretValue == "" {
		return fmt.Errorf("empty secret value for secret-ref %q", dest.SecretRef)
	}
	return nil
}
