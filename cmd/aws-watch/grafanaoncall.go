package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
)

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type GrafanaOncallClient struct {
	client HTTPClient
}

func NewGrafanaOncallClient() *GrafanaOncallClient {
	return &GrafanaOncallClient{
		client: &http.Client{},
	}
}

// GrafanaOncallNotifier adapts a Notification to the Grafana Oncall webhook.
type GrafanaOncallNotifier struct {
	doer HTTPClient
}

func (n *GrafanaOncallNotifier) Type() string { return "grafana-oncall" }

func (n *GrafanaOncallNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	client := &GrafanaOncallClient{client: n.doer}
	alert := &Alert{
		UID:     uuid.NewString(),
		Title:   "Audit Event (" + ev.Source + ")",
		State:   "alerting",
		Message: buildGrafanaMessage(ev),
	}
	return client.CreateAlertWithContext(ctx, dest.WebhookURL, alert)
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
	jsonStr, err := json.Marshal(a)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonStr))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("failed to create alert. StatusCode: %d", resp.StatusCode)
	}

	return nil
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
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		log.WithError(err).Error("prettyPrintJson() failed to parse object")
	}
	return string(b)
}
