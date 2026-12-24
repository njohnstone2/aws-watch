package main

import (
	"context"
	"encoding/json"
	"time"

	log "github.com/sirupsen/logrus"
)

// SecretGetter resolves secrets by name at invocation time.
type SecretGetter = secretProvider

func jsonPretty(data any, indent string) string {
	b, err := json.MarshalIndent(data, "", indent)
	if err != nil {
		log.WithError(err).Error("failed_to_parse_params")
		return ""
	}
	return string(b)
}

// Notification is the canonical, source-agnostic representation of an audit
// event. Adapters render from this instead of parsing CloudTrail or EKS JSON.
type Notification struct {
	Kind           string
	Source         string
	Action         string
	Actor          string // ARN for CloudTrail, username for EKS
	UserName       string // CloudTrail userIdentity.userName
	AccountID      string
	Region         string
	Time           time.Time
	SourceIP       string
	UserAgent      string
	Resource       string // EKS request URI
	ClusterName    string
	ObjectResource string
	ObjectName     string
	Namespace      string
	RequestParams  any
	RequestObject  any
	ResponseObject any
}

// Notifier delivers a Notification to a single downstream destination.
type Notifier interface {
	Type() string
	Send(ctx context.Context, dest Destination, ev Notification) error
}

// Destination is the generic notifier configuration.
type Destination struct {
	Type           string         `yaml:"type"`
	Enabled        bool           `yaml:"enabled"`
	Sources        []string       `yaml:"sources"`
	ChannelID      string         `yaml:"channel-id"`
	SecretRef      string         `yaml:"secret-ref"`
	SubscriberID   string         `yaml:"-"`
	SubscriberName string         `yaml:"-"`
	Extra          map[string]any `yaml:",inline"`
}

func NormalizeEvent(e Event) Notification {
	var n Notification
	switch {
	case e.EKS != nil:
		eks := e.EKS
		n.Kind = "eks"
		n.Source = "EKS"
		n.Action = eks.Verb
		n.Actor = eks.User.Username
		n.UserName = eks.User.Username
		n.Time = eks.RequestReceivedTimestamp
		n.SourceIP = "N/A"
		if len(eks.SourceIPs) > 0 {
			n.SourceIP = eks.SourceIPs[0]
		}
		n.UserAgent = eks.UserAgent
		n.Resource = eks.RequestURI
		n.ClusterName = eks.ClusterName
		n.ObjectResource = eks.ObjectRef.Resource
		n.ObjectName = eks.ObjectRef.Name
		n.Namespace = eks.ObjectRef.Namespace
		if eks.RequestObject.Data != nil {
			n.RequestObject = eks.RequestObject.Data
		}
		if eks.ResponseObject.Data != nil {
			n.ResponseObject = eks.ResponseObject.Data
		}
	case e.Cloudtrail != nil:
		ct := e.Cloudtrail
		n.Kind = "cloudtrail"
		n.Source = ct.EventSource
		n.Action = ct.EventName
		n.Actor = ct.UserIdentity.Arn
		n.UserName = ct.UserIdentity.UserName
		n.AccountID = ct.UserIdentity.AccountID
		n.Region = ct.AwsRegion
		n.Time = ct.EventTime
		n.SourceIP = ct.SourceIPAddress
		n.UserAgent = ct.UserAgent
		n.RequestParams = ct.RequestParameters
	default:
		n.Source = e.EventSource
	}
	return n
}

func (c *AppConfig) Destinations() []Destination {
	var out []Destination
	for _, s := range c.Subscribers {
		for _, d := range s.Destinations {
			d.SubscriberID = s.Id
			d.SubscriberName = s.Name
			out = append(out, d)
		}
	}
	return out
}
