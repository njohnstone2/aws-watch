package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandler_SlackSecretRefOnly(t *testing.T) {
	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Slack",
				Destinations: []Destination{{
					Type: "slack", Enabled: true, Sources: []string{"*"},
					ChannelID: "C-CUSTOM", SecretRef: "custom_slack",
				}},
			}}}, nil
		},
	}
	secrets := &fakeSecretStore{values: map[string]string{"custom_slack": "xoxb-custom"}}
	var calls []slackCall
	newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
	deps := handlerDeps{
		config: cfg, secrets: secrets, newSlack: newSlack,
		doer: newHTTPClient(), registry: Registry,
	}

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	require.Len(t, calls, 1)
	assert.Equal(t, "xoxb-custom", calls[0].token)
	assert.Equal(t, "C-CUSTOM", calls[0].channel)
	assert.Equal(t, []string{"custom_slack"}, secrets.calls)
}

func TestHandler_GrafanaSecretRef(t *testing.T) {
	var got Alert
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/oncall", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`"Ok."`))
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Oncall",
				Destinations: []Destination{{
					Type: "grafana-oncall", Enabled: true, Sources: []string{"*"},
					SecretRef: "grafana_webhook",
				}},
			}}}, nil
		},
	}
	secrets := &fakeSecretStore{values: map[string]string{"grafana_webhook": server.URL + "/oncall"}}
	deps := handlerDeps{
		config: cfg, secrets: secrets,
		newSlack: slackClientFactoryForTest(t, &[]slackCall{}, `{"ok":true}`),
		doer:     server.Client(), registry: Registry,
	}

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	assert.Equal(t, "Audit Event (ec2.amazonaws.com)", got.Title)
	assert.Contains(t, got.Message, "CreateSecurityGroup")
	assert.Equal(t, []string{"grafana_webhook"}, secrets.calls)
}

func TestHandler_GrafanaMissingSecretRef(t *testing.T) {
	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Oncall",
				Destinations: []Destination{{
					Type: "grafana-oncall", Enabled: true, Sources: []string{"*"},
				}},
			}}}, nil
		},
	}
	deps := handlerDeps{
		config: cfg, secrets: &fakeSecretStore{},
		newSlack: slackClientFactoryForTest(t, &[]slackCall{}, `{"ok":true}`),
		doer:     newHTTPClient(), registry: Registry,
	}

	originalFormatter := log.StandardLogger().Formatter
	log.SetFormatter(&log.JSONFormatter{})
	t.Cleanup(func() { log.SetFormatter(originalFormatter) })
	logs := captureLogOutput(t)

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	assert.Contains(t, logs.String(), `destination type \"grafana-oncall\" requires secret-ref`)
	assert.Contains(t, logs.String(), `"NotificationFailures":1`)
}
