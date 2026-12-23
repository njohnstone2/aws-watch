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

// Phase 5: shared alert rendering plus GoAlert and VictorOps adapters.

func TestBuildAlertMessage(t *testing.T) {
	seenDedup := map[string]bool{}
	cases := []struct {
		fixture       string
		title         string
		detailsFields []string
	}{
		{
			fixture:       "ec2_sg.json",
			title:         "AWS configuration change detected in account '123456789012'",
			detailsFields: []string{"Service: ec2.amazonaws.com", "Action: CreateSecurityGroup", "User ARN: arn:aws:iam::123456789012:user/example"},
		},
		{
			fixture:       "sso_create_token.json",
			title:         "AWS configuration change detected in account '123456789012'",
			detailsFields: []string{"Service: sso.amazonaws.com", "Action: CreateToken", "User ARN: N/A"},
		},
		{
			fixture:       "eks_create_secret.json",
			title:         "EKS secrets change detected in cluster `example-eks`",
			detailsFields: []string{"Cluster: example-eks", "Action: create", "Name: example-secret", "Request:"},
		},
		{
			fixture:       "eks_delete_deployment.json",
			title:         "EKS deployments change detected in cluster `example-eks`",
			detailsFields: []string{"Action: delete", "Source IP: N/A"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			alert := buildAlertMessage(NormalizeEvent(eventFromFixture(t, tc.fixture)))
			assert.Equal(t, tc.title, alert.Title)
			assert.Equal(t, "alerting", alert.State)
			assert.NotEmpty(t, alert.Dedup)
			assert.False(t, seenDedup[alert.Dedup], "dedup key should be unique per event")
			seenDedup[alert.Dedup] = true
			for _, want := range tc.detailsFields {
				assert.Contains(t, alert.Details, want)
			}
		})
	}
}

func TestGoAlertNotifier_Payloads(t *testing.T) {
	cases := []struct {
		fixture string
		summary string
		detail  string
	}{
		{"ec2_sg.json", "AWS configuration change detected in account '123456789012'", "Action: CreateSecurityGroup"},
		{"sso_create_token.json", "AWS configuration change detected in account '123456789012'", "Action: CreateToken"},
		{"eks_create_secret.json", "EKS secrets change detected in cluster `example-eks`", "Name: example-secret"},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			var got goalertPayload
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/api/v2/generic/incoming", r.URL.Path)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &got))
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(server.Close)

			notifier := &GoAlertNotifier{doer: server.Client(), baseURL: server.URL, token: "integration-key"}
			assert.Equal(t, "goalert", notifier.Type())
			require.NoError(t, notifier.Send(context.Background(),
				Destination{Type: "goalert", SecretRef: "goalert_token", Extra: map[string]any{"url": server.URL}},
				NormalizeEvent(eventFromFixture(t, tc.fixture))))
			assert.Equal(t, 1, requests)
			assert.Equal(t, "integration-key", got.Token)
			assert.Equal(t, tc.summary, got.Summary)
			assert.Contains(t, got.Details, tc.detail)
			assert.NotEmpty(t, got.Dedup)
		})
	}
}

func TestGoAlertNotifier_NoRetriesAndValidation(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	notifier := &GoAlertNotifier{doer: server.Client(), baseURL: server.URL, token: "integration-key"}
	require.Error(t, notifier.Send(context.Background(), Destination{Type: "goalert"},
		NormalizeEvent(eventFromFixture(t, "ec2_sg.json"))))
	assert.Equal(t, 1, requests)

	empty := &GoAlertNotifier{doer: server.Client(), baseURL: server.URL}
	require.Error(t, empty.Send(context.Background(), Destination{Type: "goalert"},
		NormalizeEvent(eventFromFixture(t, "ec2_sg.json"))))
	assert.Equal(t, 1, requests)
}

func TestVictorOpsNotifier_Payloads(t *testing.T) {
	cases := []struct {
		fixture string
		title   string
		detail  string
	}{
		{"ec2_sg.json", "AWS configuration change detected in account '123456789012'", "Action: CreateSecurityGroup"},
		{"sso_create_token.json", "AWS configuration change detected in account '123456789012'", "Action: CreateToken"},
		{"eks_delete_deployment.json", "EKS deployments change detected in cluster `example-eks`", "Action: delete"},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			var got victorOpsPayload
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/alert/api-key/routing-key", r.URL.Path)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &got))
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(server.Close)

			notifier := &VictorOpsNotifier{doer: server.Client(), endpoint: server.URL + "/alert/api-key/routing-key"}
			assert.Equal(t, "victorops", notifier.Type())
			require.NoError(t, notifier.Send(context.Background(),
				Destination{Type: "victorops", SecretRef: "victorops_endpoint"},
				NormalizeEvent(eventFromFixture(t, tc.fixture))))
			assert.Equal(t, 1, requests)
			assert.Equal(t, "CRITICAL", got.MessageType)
			assert.Equal(t, tc.title, got.EntityDisplayName)
			assert.Contains(t, got.StateMessage, tc.detail)
			assert.NotEmpty(t, got.EntityID)
			assert.Positive(t, got.Timestamp)
		})
	}
}

func TestVictorOpsNotifier_NoRetries(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	notifier := &VictorOpsNotifier{doer: server.Client(), endpoint: server.URL}
	require.Error(t, notifier.Send(context.Background(), Destination{Type: "victorops"},
		NormalizeEvent(eventFromFixture(t, "ec2_sg.json"))))
	assert.Equal(t, 1, requests)
}

func TestHandler_AlertingDestinationDispatch(t *testing.T) {
	var goalertCalls, victorOpsCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/generic/incoming":
			goalertCalls++
		case "/alert/api-key/routing-key":
			victorOpsCalls++
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Oncall",
				ConfiguredDestinations: []Destination{
					{Type: "goalert", Enabled: true, Sources: []string{"*"}, SecretRef: "goalert_token",
						Extra: map[string]any{"url": server.URL}},
					{Type: "victorops", Enabled: true, Sources: []string{"*"}, SecretRef: "victorops_endpoint"},
				},
			}}}, nil
		},
	}
	secrets := &fakeSecretStore{values: map[string]string{
		secret_slack_token:   "xoxb-legacy",
		"goalert_token":      "integration-key",
		"victorops_endpoint": server.URL + "/alert/api-key/routing-key",
	}}
	deps := handlerDeps{
		config:   cfg,
		secrets:  secrets,
		newSlack: slackClientFactoryForTest(t, &[]slackCall{}, `{"ok":true}`),
		doer:     server.Client(),
		registry: Registry,
	}

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "iam_create_role.json")))
	assert.Equal(t, 1, goalertCalls)
	assert.Equal(t, 1, victorOpsCalls)
}

func TestHandler_AlertingConfigValidation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request to %s", r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team Oncall",
				ConfiguredDestinations: []Destination{
					{Type: "goalert", Enabled: true, Sources: []string{"*"},
						SecretRef: "goalert_token", Extra: map[string]any{"url": "not-a-url"}},
					{Type: "victorops", Enabled: true, Sources: []string{"*"}},
				},
			}}}, nil
		},
	}
	secrets := &fakeSecretStore{values: map[string]string{
		secret_slack_token: "xoxb-legacy", "goalert_token": "integration-key",
	}}
	deps := handlerDeps{
		config:   cfg,
		secrets:  secrets,
		newSlack: slackClientFactoryForTest(t, &[]slackCall{}, `{"ok":true}`),
		doer:     server.Client(),
		registry: Registry,
	}

	originalFormatter := log.StandardLogger().Formatter
	log.SetFormatter(&log.JSONFormatter{})
	t.Cleanup(func() { log.SetFormatter(originalFormatter) })
	logs := captureLogOutput(t)

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	output := logs.String()
	assert.Contains(t, output, "goalert destination requires a valid http(s) url")
	assert.Contains(t, output, `destination type \"victorops\" requires secret-ref`)
	assert.Contains(t, output, `"NotificationFailures":1`)
}
