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

// Phase 4: Discord adapter and secret-config validation.

func TestDiscordNotifier_Payloads(t *testing.T) {
	cases := []struct {
		fixture       string
		title         string
		service       string
		action        string
		wantField     discordField
		description   string
		noDescription bool
	}{
		{
			fixture: "ec2_sg.json",
			title:   "AWS configuration change detected in account '123456789012'",
			service: "ec2.amazonaws.com", action: "CreateSecurityGroup",
			wantField:   discordField{Name: "User ARN", Value: "arn:aws:iam::123456789012:user/example"},
			description: "**Request Parameters:**",
		},
		{
			fixture: "iam_create_role.json",
			title:   "AWS configuration change detected in account '123456789012'",
			service: "iam.amazonaws.com", action: "CreateRole",
			wantField:   discordField{Name: "User ARN", Value: "arn:aws:iam::123456789012:user/admin"},
			description: "**Request Parameters:**",
		},
		{
			fixture: "sso_create_token.json",
			title:   "AWS configuration change detected in account '123456789012'",
			service: "sso.amazonaws.com", action: "CreateToken",
			wantField:   discordField{Name: "User ARN", Value: "N/A"},
			description: "**Request Parameters:**",
		},
		{
			fixture: "eks_audit.json",
			title:   "EKS configmaps change detected in cluster `example-eks`",
			service: "EKS", action: "patch",
			wantField:   discordField{Name: "Username", Value: "arn:aws:iam::123456789012:user/example"},
			description: "**Request:**",
		},
		{
			fixture: "eks_create_secret.json",
			title:   "EKS secrets change detected in cluster `example-eks`",
			service: "EKS", action: "create",
			wantField:   discordField{Name: "Name", Value: "example-secret", Inline: true},
			description: "**Response:**",
		},
		{
			fixture: "eks_delete_deployment.json",
			title:   "EKS deployments change detected in cluster `example-eks`",
			service: "EKS", action: "delete",
			wantField:     discordField{Name: "Source IP", Value: "N/A", Inline: true},
			noDescription: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			var got discordWebhookPayload
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/webhook", r.URL.Path)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &got))
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(server.Close)

			notifier := &DiscordNotifier{doer: server.Client(), webhookURL: server.URL + "/webhook"}
			assert.Equal(t, "discord", notifier.Type())
			require.NoError(t, notifier.Send(context.Background(),
				Destination{Type: "discord", SecretRef: "discord_webhook"},
				NormalizeEvent(eventFromFixture(t, tc.fixture))))
			assert.Equal(t, 1, requests)

			require.Len(t, got.Embeds, 1)
			embed := got.Embeds[0]
			assert.Equal(t, tc.title, embed.Title)
			assert.Equal(t, discordAlertColor, embed.Color)
			assert.LessOrEqual(t, len(embed.Title), discordTitleLimit)
			assert.LessOrEqual(t, len(embed.Fields), discordMaxFields)
			assert.Contains(t, embed.Fields, discordField{Name: "Service", Value: tc.service, Inline: true})
			assert.Contains(t, embed.Fields, discordField{Name: "Action", Value: tc.action, Inline: true})
			assert.Contains(t, embed.Fields, tc.wantField)
			for _, f := range embed.Fields {
				assert.LessOrEqual(t, len(f.Name), discordFieldNameLimit)
				assert.LessOrEqual(t, len(f.Value), discordFieldValueLimit)
				assert.NotEmpty(t, f.Value)
			}
			if tc.noDescription {
				assert.Empty(t, embed.Description)
			} else {
				assert.Contains(t, embed.Description, tc.description)
				assert.LessOrEqual(t, len(embed.Description), discordDescriptionLimit)
			}
		})
	}
}

func TestDiscordNotifier_NoRetries(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	notifier := &DiscordNotifier{doer: server.Client(), webhookURL: server.URL + "/webhook"}
	err := notifier.Send(context.Background(), Destination{Type: "discord"},
		NormalizeEvent(eventFromFixture(t, "ec2_sg.json")))
	require.Error(t, err)
	assert.Equal(t, 1, requests)
}

func TestHandler_DiscordSecretGuards(t *testing.T) {
	cases := []struct {
		name           string
		dest           Destination
		secrets        *fakeSecretStore
		wantPosts      int
		wantLogMessage string
	}{
		{
			name: "valid secret-ref",
			dest: Destination{Type: "discord", Enabled: true, Sources: []string{"*"}, SecretRef: "discord_webhook"},
			secrets: &fakeSecretStore{values: map[string]string{
				secret_slack_token: "xoxb-legacy", "discord_webhook": "https://discord.com/api/webhooks/1/abc",
			}},
			wantPosts: 1,
		},
		{
			name: "missing secret-ref",
			dest: Destination{Type: "discord", Enabled: true, Sources: []string{"*"}},
			secrets: &fakeSecretStore{values: map[string]string{
				secret_slack_token: "xoxb-legacy",
			}},
			wantPosts:      0,
			wantLogMessage: "requires secret-ref",
		},
		{
			name: "empty secret value",
			dest: Destination{Type: "discord", Enabled: true, Sources: []string{"*"}, SecretRef: "discord_webhook"},
			secrets: &fakeSecretStore{values: map[string]string{
				secret_slack_token: "xoxb-legacy", "discord_webhook": "",
			}},
			wantPosts:      0,
			wantLogMessage: "empty secret value",
		},
		{
			name: "typo in config field",
			dest: Destination{Type: "discord", Enabled: true, Sources: []string{"*"}, SecretRef: "discord_webhook",
				Extra: map[string]any{"secret_ref": "discord_webhook"}},
			secrets: &fakeSecretStore{values: map[string]string{
				secret_slack_token: "xoxb-legacy", "discord_webhook": "https://discord.com/api/webhooks/1/abc",
			}},
			wantPosts:      0,
			wantLogMessage: "unknown config field",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts++
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(server.Close)

			if tc.dest.SecretRef == "discord_webhook" {
				for k, v := range tc.secrets.values {
					if k == "discord_webhook" && v != "" {
						tc.secrets.values[k] = server.URL + "/webhook"
					}
				}
			}

			cfg := &MockConfigClient{
				LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
					return &AppConfig{Subscribers: []Subscriber{{
						Name:                   "Team Discord",
						ConfiguredDestinations: []Destination{tc.dest},
					}}}, nil
				},
			}
			var slackCalls []slackCall
			deps := handlerDeps{
				config:   cfg,
				secrets:  tc.secrets,
				newSlack: slackClientFactoryForTest(t, &slackCalls, `{"ok":true}`),
				doer:     server.Client(),
				registry: Registry,
			}

			originalFormatter := log.StandardLogger().Formatter
			log.SetFormatter(&log.JSONFormatter{})
			t.Cleanup(func() { log.SetFormatter(originalFormatter) })
			logs := captureLogOutput(t)

			require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
			assert.Equal(t, tc.wantPosts, posts)
			assert.Empty(t, slackCalls)
			if tc.wantLogMessage != "" {
				assert.Contains(t, logs.String(), tc.wantLogMessage)
				assert.Contains(t, logs.String(), `"NotificationFailures":1`)
			}
		})
	}
}
