package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeEvent(t *testing.T) {
	tests := []struct {
		fixture     string
		kind        string
		source      string
		action      string
		actor       string
		userName    string
		accountID   string
		region      string
		time        time.Time
		sourceIP    string
		cluster     string
		resource    string
		objResource string
		objName     string
		hasRequest  bool
	}{
		{
			fixture: "ec2_sg.json", kind: "cloudtrail", source: "ec2.amazonaws.com",
			action: "CreateSecurityGroup", actor: "arn:aws:iam::123456789012:user/example",
			userName: "example", accountID: "123456789012", region: "us-east-1",
			time: time.Date(2023, 5, 7, 0, 28, 3, 0, time.UTC), sourceIP: "1.2.3.4",
			hasRequest: true,
		},
		{
			fixture: "iam_create_role.json", kind: "cloudtrail", source: "iam.amazonaws.com",
			action: "CreateRole", actor: "arn:aws:iam::123456789012:user/admin",
			userName: "admin", accountID: "123456789012", region: "us-east-1",
			time: time.Date(2025, 12, 21, 9, 0, 0, 0, time.UTC), sourceIP: "203.0.113.20",
			hasRequest: true,
		},
		{
			fixture: "sso_create_token.json", kind: "cloudtrail", source: "sso.amazonaws.com",
			action: "CreateToken", actor: "", userName: "", accountID: "123456789012",
			region: "us-east-1", time: time.Date(2025, 12, 21, 9, 10, 0, 0, time.UTC),
			sourceIP: "1.2.3.4", hasRequest: true,
		},
		{
			fixture: "eks_audit.json", kind: "eks", source: "EKS", action: "patch",
			actor: "arn:aws:iam::123456789012:user/example", userName: "arn:aws:iam::123456789012:user/example",
			cluster: "example-eks", time: time.Date(2026, 12, 8, 1, 23, 45, 123456000, time.UTC),
			resource:    "/api/v1/namespaces/default/configmaps/example-configmap?fieldManager=kubectl-edit",
			objResource: "configmaps", objName: "example-configmap", sourceIP: "203.0.113.10",
			hasRequest: true,
		},
		{
			fixture: "eks_create_secret.json", kind: "eks", source: "EKS", action: "create",
			actor: "arn:aws:iam::123456789012:role/example-role", userName: "arn:aws:iam::123456789012:role/example-role",
			cluster: "example-eks", time: time.Date(2025, 12, 21, 9, 20, 0, 0, time.UTC),
			resource:    "/api/v1/namespaces/default/secrets/example-secret",
			objResource: "secrets", objName: "example-secret", sourceIP: "203.0.113.40",
			hasRequest: true,
		},
		{
			fixture: "eks_delete_deployment.json", kind: "eks", source: "EKS", action: "delete",
			actor: "arn:aws:iam::123456789012:user/dev", userName: "arn:aws:iam::123456789012:user/dev",
			cluster: "example-eks", time: time.Date(2025, 12, 21, 9, 30, 0, 0, time.UTC),
			resource:    "/apis/apps/v1/namespaces/default/deployments/example-app",
			objResource: "deployments", objName: "example-app", sourceIP: "N/A",
			hasRequest: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.fixture, func(t *testing.T) {
			n := NormalizeEvent(eventFromFixture(t, tc.fixture))
			assert.Equal(t, tc.kind, n.Kind)
			assert.Equal(t, tc.source, n.Source)
			assert.Equal(t, tc.action, n.Action)
			assert.Equal(t, tc.actor, n.Actor)
			assert.Equal(t, tc.userName, n.UserName)
			assert.Equal(t, tc.accountID, n.AccountID)
			assert.Equal(t, tc.region, n.Region)
			assert.Equal(t, tc.time, n.Time)
			assert.Equal(t, tc.sourceIP, n.SourceIP)
			assert.Equal(t, tc.cluster, n.ClusterName)
			assert.Equal(t, tc.resource, n.Resource)
			assert.Equal(t, tc.objResource, n.ObjectResource)
			assert.Equal(t, tc.objName, n.ObjectName)
			if tc.kind == "eks" {
				assert.Nil(t, n.RequestParams)
				if tc.hasRequest {
					assert.NotNil(t, n.RequestObject)
					assert.NotNil(t, n.ResponseObject)
				} else {
					assert.Nil(t, n.RequestObject)
					assert.Nil(t, n.ResponseObject)
				}
			} else if tc.hasRequest {
				assert.NotNil(t, n.RequestParams)
			}
		})
	}
}

func TestSubscriberDestinations(t *testing.T) {
	cfg := &AppConfig{Subscribers: []Subscriber{
		{
			Id: "teamA", Name: "Team A",
			Destinations: []Destination{
				{Type: "slack", Enabled: true, Sources: []string{"ec2"}, ChannelID: "C-A", SecretRef: "slack_token"},
				{Type: "grafana-oncall", Enabled: true, Sources: []string{"*"}, SecretRef: "grafana_webhook"},
			},
		},
		{
			Id: "teamB", Name: "Team B",
			Destinations: []Destination{
				{Type: "slack", Enabled: false, Sources: []string{"*"}, ChannelID: "C-B", SecretRef: "slack_token"},
			},
		},
	}}

	dests := cfg.Destinations()
	require.Len(t, dests, 3)
	assert.Equal(t, Destination{
		Type: "slack", Enabled: true, Sources: []string{"ec2"}, ChannelID: "C-A", SecretRef: "slack_token",
		SubscriberID: "teamA", SubscriberName: "Team A",
	}, dests[0])
	assert.Equal(t, Destination{
		Type: "grafana-oncall", Enabled: true, Sources: []string{"*"}, SecretRef: "grafana_webhook",
		SubscriberID: "teamA", SubscriberName: "Team A",
	}, dests[1])
	assert.Equal(t, "teamB", dests[2].SubscriberID)
}

func TestSlackNotifier_Send(t *testing.T) {
	var calls []slackCall
	newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
	notifier := &SlackNotifier{newSlack: newSlack, token: "xoxb-test"}

	assert.Equal(t, "slack", notifier.Type())
	err := notifier.Send(context.Background(),
		Destination{ChannelID: "C-config-channel"},
		NormalizeEvent(eventFromFixture(t, "sso_create_token.json")))
	require.NoError(t, err)
	require.Len(t, calls, 1)
	assert.Equal(t, "xoxb-test", calls[0].token)
	assert.Equal(t, "C-config-channel", calls[0].channel)
	texts := slackBlockTexts(t, calls[0].blocks)
	assert.Contains(t, texts, "AWS configuration change detected in account '123456789012'")
	assert.Contains(t, texts, "*Service:*\nsso.amazonaws.com")
	assert.Contains(t, texts, "*Action:*\nCreateToken")
	assert.Contains(t, texts, "*User ARN:*\n```N/A```")
}

func TestGrafanaOncallNotifier_Send(t *testing.T) {
	var got Alert
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`"Ok."`))
	}))
	t.Cleanup(server.Close)

	notifier := &GrafanaOncallNotifier{doer: server.Client(), webhookURL: server.URL + "/hook"}
	assert.Equal(t, "grafana-oncall", notifier.Type())
	err := notifier.Send(context.Background(),
		Destination{Type: "grafana-oncall", SecretRef: "grafana_webhook"},
		NormalizeEvent(eventFromFixture(t, "eks_delete_deployment.json")))
	require.NoError(t, err)
	assert.NotEmpty(t, got.UID)
	assert.Equal(t, "Audit Event (EKS)", got.Title)
	assert.Equal(t, "alerting", got.State)
	assert.Contains(t, got.Message, "EKS deployments change detected in cluster `example-eks`")
	assert.NotContains(t, got.Message, "Request:")
}
