package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandler_RegistryDispatch(t *testing.T) {
	var grafanaAlerts []Alert
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/oncall", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var alert Alert
		require.NoError(t, json.Unmarshal(body, &alert))
		grafanaAlerts = append(grafanaAlerts, alert)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`"Ok."`))
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{
				{
					Name: "Team All",
					Notifiers: Notifiers{
						Slack:         SlackConfig{Enabled: true, Sources: []string{"*"}, ChannelId: "C-ALL"},
						GrafanaOncall: GrafanaOncallConfig{Enabled: true, Sources: []string{"*"}, WebhookUrl: server.URL + "/oncall"},
					},
				},
				{
					Name: "Team EC2",
					Notifiers: Notifiers{
						Slack: SlackConfig{Enabled: true, Sources: []string{"ec2.amazonaws.com"}, ChannelId: "C-EC2"},
					},
				},
			}}, nil
		},
	}
	var slackCalls []slackCall
	newSlack := slackClientFactoryForTest(t, &slackCalls, `{"ok":true}`)
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	deps := handlerDeps{
		config: cfg, secrets: secrets, newSlack: newSlack,
		doer: server.Client(), registry: Registry,
	}

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "iam_create_role.json")))
	require.Len(t, slackCalls, 1)
	assert.Equal(t, "C-ALL", slackCalls[0].channel)
	require.Len(t, grafanaAlerts, 1)
	assert.Equal(t, "Audit Event (iam.amazonaws.com)", grafanaAlerts[0].Title)
	assert.Contains(t, grafanaAlerts[0].Message, "CreateRole")

	slackCalls = nil
	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	channels := []string{slackCalls[0].channel, slackCalls[1].channel}
	assert.ElementsMatch(t, []string{"C-ALL", "C-EC2"}, channels)
	require.Len(t, grafanaAlerts, 2)
	assert.Equal(t, "Audit Event (ec2.amazonaws.com)", grafanaAlerts[1].Title)
	assert.Len(t, secrets.calls, 2)
}

func TestHandler_GenericDestinationConfig(t *testing.T) {
	var grafanaAlerts []Alert
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var alert Alert
		require.NoError(t, json.Unmarshal(body, &alert))
		grafanaAlerts = append(grafanaAlerts, alert)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`"Ok."`))
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Generic",
				ConfiguredDestinations: []Destination{
					{Type: "slack", Enabled: true, Sources: []string{"*"}, ChannelID: "C-GENERIC"},
					{Type: "grafana-oncall", Enabled: true, Sources: []string{"*"}, WebhookURL: server.URL + "/oncall"},
					{Type: "future-service", Enabled: true, Sources: []string{"*"}},
				},
			}}}, nil
		},
	}
	var slackCalls []slackCall
	newSlack := slackClientFactoryForTest(t, &slackCalls, `{"ok":true}`)
	deps := handlerDeps{
		config: cfg, secrets: &fakeSecretProvider{value: "xoxb-test"},
		newSlack: newSlack, doer: server.Client(), registry: Registry,
	}
	logs := captureLogOutput(t)

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "sso_create_token.json")))
	require.Len(t, slackCalls, 1)
	assert.Equal(t, "C-GENERIC", slackCalls[0].channel)
	require.Len(t, grafanaAlerts, 1)
	assert.Equal(t, "Audit Event (sso.amazonaws.com)", grafanaAlerts[0].Title)
	assert.Contains(t, logs.String(), "unknown_notifier_type")
}

func TestHandler_NotifierFailureIsNonFatal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team All",
				Notifiers: Notifiers{
					Slack:         SlackConfig{Enabled: true, Sources: []string{"*"}, ChannelId: "C-ALL"},
					GrafanaOncall: GrafanaOncallConfig{Enabled: true, Sources: []string{"*"}, WebhookUrl: server.URL + "/oncall"},
				},
			}}}, nil
		},
	}
	var slackCalls []slackCall
	newSlack := slackClientFactoryForTest(t, &slackCalls, `{"ok":true}`)
	deps := handlerDeps{
		config: cfg, secrets: &fakeSecretProvider{value: "xoxb-test"},
		newSlack: newSlack, doer: server.Client(), registry: Registry,
	}
	logs := captureLogOutput(t)

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	require.Len(t, slackCalls, 1)
	assert.Contains(t, logs.String(), "notification_failed")
}
