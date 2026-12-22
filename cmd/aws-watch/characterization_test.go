package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadFixture(t *testing.T, name string) events.CloudwatchLogsEvent {
	t.Helper()
	data, err := os.ReadFile("../../testdata/" + name)
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))
	return event
}

func eventFromFixture(t *testing.T, name string) Event {
	t.Helper()
	parsed, err := loadFixture(t, name).AWSLogs.Parse()
	require.NoError(t, err)

	var event Event
	if strings.HasPrefix(parsed.LogStream, cloudwatch_eks_audit_log_prefix) {
		require.NotEmpty(t, parsed.LogEvents)
		eks, err := parseEKSEvent(parsed.LogEvents[0])
		require.NoError(t, err)
		eks.ClusterName = getEKSClusterName(parsed.LogGroup)
		event.EventSource = "EKS"
		event.EKS = eks
	} else {
		require.NotEmpty(t, parsed.LogEvents)
		ct, err := parseCloudtrailEvent(parsed.LogEvents[0])
		require.NoError(t, err)
		event.EventSource = ct.EventSource
		event.Cloudtrail = ct
	}
	return event
}

func collectTexts(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if s, ok := x["text"].(string); ok {
			*out = append(*out, s)
		}
		for _, val := range x {
			collectTexts(val, out)
		}
	case []any:
		for _, val := range x {
			collectTexts(val, out)
		}
	}
}

func slackBlockTexts(t *testing.T, blocks string) []string {
	t.Helper()
	var decoded any
	require.NoError(t, json.Unmarshal([]byte(blocks), &decoded))
	var texts []string
	collectTexts(decoded, &texts)
	return texts
}

var characterizationCases = []struct {
	name     string
	fixture  string
	source   string
	header   string
	contains []string
}{
	{
		name:    "EC2 CreateSecurityGroup",
		fixture: "ec2_sg.json",
		source:  "ec2.amazonaws.com",
		header:  "AWS configuration change detected in account '123456789012'",
		contains: []string{
			"*Service:*\nec2.amazonaws.com",
			"*Action:*\nCreateSecurityGroup",
			"*Time:*\n2023-05-07 00:28:03",
			"*User ARN:*\n```arn:aws:iam::123456789012:user/example```",
		},
	},
	{
		name:    "IAM CreateRole",
		fixture: "iam_create_role.json",
		source:  "iam.amazonaws.com",
		header:  "AWS configuration change detected in account '123456789012'",
		contains: []string{
			"*Service:*\niam.amazonaws.com",
			"*Action:*\nCreateRole",
			"*Time:*\n2025-12-21 09:00:00",
			"*User ARN:*\n```arn:aws:iam::123456789012:user/admin```",
		},
	},
	{
		name:    "SSO CreateToken (Identity CenterUser)",
		fixture: "sso_create_token.json",
		source:  "sso.amazonaws.com",
		header:  "AWS configuration change detected in account '123456789012'",
		contains: []string{
			"*Service:*\nsso.amazonaws.com",
			"*Action:*\nCreateToken",
			"*Region:*\nus-east-1",
			// Current behavior: Identity Center events lack userIdentity.arn.
			"*User ARN:*\n```N/A```",
		},
	},
	{
		name:    "EKS patch configmap",
		fixture: "eks_audit.json",
		source:  "EKS",
		header:  "EKS configmaps change detected in cluster `example-eks`",
		contains: []string{
			"*Service:*\nEKS",
			"*Action:*\npatch",
			"*Username:*\narn:aws:iam::123456789012:user/example",
		},
	},
	{
		name:    "EKS create secret",
		fixture: "eks_create_secret.json",
		source:  "EKS",
		header:  "EKS secrets change detected in cluster `example-eks`",
		contains: []string{
			"*Service:*\nEKS",
			"*Action:*\ncreate",
			"*Source IP:*\n203.0.113.40",
			"*Username:*\narn:aws:iam::123456789012:role/example-role",
		},
	},
	{
		name:    "EKS delete deployment (no source IPs)",
		fixture: "eks_delete_deployment.json",
		source:  "EKS",
		header:  "EKS deployments change detected in cluster `example-eks`",
		contains: []string{
			"*Service:*\nEKS",
			"*Action:*\ndelete",
			"*Source IP:*\nN/A",
		},
	},
}

func TestCharacterization_SlackPayloads(t *testing.T) {
	for _, tc := range characterizationCases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []slackCall
			newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
			secrets := &fakeSecretProvider{value: "xoxb-test"}

			err := invokeHandler(slackSubscriber("C-config-channel"), secrets, newSlack, loadFixture(t, tc.fixture))
			require.NoError(t, err)
			require.Len(t, calls, 1)
			assert.Equal(t, "xoxb-test", calls[0].token)
			assert.Equal(t, "C-config-channel", calls[0].channel)
			assert.Equal(t, []string{secret_slack_token}, secrets.calls)

			texts := slackBlockTexts(t, calls[0].blocks)
			assert.Contains(t, texts, tc.header)
			for _, want := range tc.contains {
				assert.Contains(t, texts, want)
			}
		})
	}
}

func TestCharacterization_GrafanaPayloads(t *testing.T) {
	const alertUID = "11111111-2222-4333-8444-555555555555"

	grafanaContains := map[string][]string{
		"ec2_sg.json":                {"- Service: `ec2.amazonaws.com`", "- Username: example", "- Action: CreateSecurityGroup", "- Region: us-east-1"},
		"iam_create_role.json":       {"- Service: `iam.amazonaws.com`", "- Username: admin", "- Action: CreateRole"},
		"sso_create_token.json":      {"- Service: `sso.amazonaws.com`", "- Username: ", "- Action: CreateToken"},
		"eks_audit.json":             {"EKS configmaps change detected in cluster `example-eks`", "- Username: arn:aws:iam::123456789012:user/example", "- Name: example-configmap"},
		"eks_create_secret.json":     {"EKS secrets change detected in cluster `example-eks`", "- Name: example-secret", "Request:"},
		"eks_delete_deployment.json": {"EKS deployments change detected in cluster `example-eks`", "- Name: example-app"},
	}

	for _, tc := range characterizationCases {
		t.Run(tc.name, func(t *testing.T) {
			var got Alert
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/integrations/v1/formatted_webhook/test/", r.URL.Path)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &got))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`"Ok."`))
			}))
			t.Cleanup(server.Close)

			ev := eventFromFixture(t, tc.fixture)
			client := &GrafanaOncallClient{client: server.Client()}
			alert := &Alert{
				UID:     alertUID,
				Title:   "Audit Event (" + ev.EventSource + ")",
				State:   "alerting",
				Message: client.buildMessage(ev),
			}

			require.NoError(t, client.CreateAlert(server.URL+"/integrations/v1/formatted_webhook/test/", alert))
			assert.Equal(t, alertUID, got.UID)
			assert.Equal(t, "Audit Event ("+tc.source+")", got.Title)
			assert.Equal(t, "alerting", got.State)
			assert.Empty(t, got.ImageUrl)
			assert.Empty(t, got.UpstreamLink)
			for _, want := range grafanaContains[tc.fixture] {
				assert.Contains(t, got.Message, want)
			}
			if tc.fixture == "eks_delete_deployment.json" {
				assert.NotContains(t, got.Message, "Request:")
			}
		})
	}
}

func TestCharacterization_SubscriberFanout(t *testing.T) {
	makeConfig := func(subscribers []Subscriber) *MockConfigClient {
		return &MockConfigClient{
			LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
				return &AppConfig{Subscribers: subscribers}, nil
			},
		}
	}
	slackSub := func(name, channel string, sources []string) Subscriber {
		return Subscriber{
			Name: name,
			Notifiers: Notifiers{Slack: SlackConfig{
				Enabled:   true,
				Sources:   sources,
				ChannelId: channel,
			}},
		}
	}

	cfg := makeConfig([]Subscriber{
		slackSub("Team EC2", "C-EC2", []string{"ec2.amazonaws.com"}),
		slackSub("Team IAM", "C-IAM", []string{"iam.amazonaws.com"}),
		slackSub("Team All", "C-ALL", []string{"*"}),
	})
	var calls []slackCall
	newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	logs := captureLogOutput(t)

	// IAM CreateRole should reach Team IAM and Team All, but not Team EC2.
	require.NoError(t, invokeHandler(cfg, secrets, newSlack, loadFixture(t, "iam_create_role.json")))
	require.Len(t, calls, 2)
	channels := []string{calls[0].channel, calls[1].channel}
	assert.ElementsMatch(t, []string{"C-IAM", "C-ALL"}, channels)
	assert.Contains(t, logs.String(), `msg="Evaluating Subscriber..." event_source=iam.amazonaws.com`)
	assert.Contains(t, logs.String(), `slack_sources="[ec2.amazonaws.com]"`)
	assert.Contains(t, logs.String(), `slack_sources="[*]"`)

	// SSO CreateToken (sso.amazonaws.com) matches only the wildcard subscriber today.
	calls = nil
	logs.Reset()
	require.NoError(t, invokeHandler(cfg, secrets, newSlack, loadFixture(t, "sso_create_token.json")))
	require.Len(t, calls, 1)
	assert.Equal(t, "C-ALL", calls[0].channel)
	assert.Contains(t, logs.String(), `msg="Evaluating Subscriber..." event_source=sso.amazonaws.com`)
}
