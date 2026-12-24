package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
)

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type HTTPClient = HTTPDoer

type GrafanaOncallClient struct {
	client HTTPClient
}

// GrafanaOncallNotifier adapts a Notification to the Grafana Oncall webhook.
type GrafanaOncallNotifier struct {
	doer       HTTPDoer
	webhookURL string
}

func (n *GrafanaOncallNotifier) Type() string { return "grafana-oncall" }

func (n *GrafanaOncallNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	if n.webhookURL == "" {
		return fmt.Errorf("grafana-oncall webhook URL is empty")
	}
	client := &GrafanaOncallClient{client: httpDoerOrNew(n.doer)}
	alert := &Alert{
		UID:     uuid.NewString(),
		Title:   "Audit Event (" + ev.Source + ")",
		State:   "alerting",
		Message: buildGrafanaMessage(ev),
	}
	return client.CreateAlertWithContext(ctx, n.webhookURL, alert)
}

type Alert struct {
	UID          string `json:"alert_uid"`
	Title        string `json:"title"`
	ImageUrl     string `json:"image_url"`
	State        string `json:"state"`
	UpstreamLink string `json:"link_to_upstream_details"`
	Message      string `json:"message"`
}

func (g *GrafanaOncallClient) CreateAlert(url string, a *Alert) error {
	return g.CreateAlertWithContext(context.Background(), url, a)
}

func (g *GrafanaOncallClient) CreateAlertWithContext(ctx context.Context, url string, a *Alert) error {
	return postJSON(ctx, g.client, url, a, nil)
}

func (g *GrafanaOncallClient) buildMessage(e Event) string {
	return buildGrafanaMessage(NormalizeEvent(e))
}

func buildGrafanaMessage(n Notification) string {
	if n.Kind == "eks" {
		return buildGrafanaEKSMessage(n)
	}
	return buildGrafanaCloudTrailMessage(n)
}

func buildGrafanaCloudTrailMessage(n Notification) string {
	requestObj := prettyPrintJson(n.RequestParams)
	return fmt.Sprintf("AWS configuration change detected in account `%s` \n- Service: `%s` \n- Username: %s \n- Action: %s \n- Region: %s \n- UserAgent: %s \n- Time: %s \n- Resource: ```%s```",
		n.AccountID,
		n.Source,
		n.UserName,
		n.Action,
		n.Region,
		n.UserAgent,
		n.Time.Format("2006-01-02 15:04:05"),
		requestObj,
	)
}

func buildGrafanaEKSMessage(n Notification) string {
	msg := fmt.Sprintf("EKS %s change detected in cluster `%s` \n- Username: %s \n- Name: %s \n- Namespace: %s \n- URI: `%s` \n- Time: %s",
		n.ObjectResource,
		n.ClusterName,
		n.Actor,
		n.ObjectName,
		n.Namespace,
		n.Resource,
		n.Time.Format("2006-01-02 15:04:05"),
	)

	if n.RequestObject != nil {
		msg += fmt.Sprintf("\nRequest:\n```%s```", prettyPrintJson(n.RequestObject))
	}
	if n.ResponseObject != nil {
		msg += fmt.Sprintf("\nResponse:\n```%s```", prettyPrintJson(n.ResponseObject))
	}
	return msg
}

func prettyPrintJson(d interface{}) string {
	return jsonPretty(d, "  ")
}
