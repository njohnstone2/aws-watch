package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
)

const (
	secret_slack_token              = "slack_token"
	cloudwatch_eks_audit_log_prefix = "kube-apiserver-audit-"
)

type configProvider interface {
	LoadConfig(ctx context.Context, bucket, filename string) (*AppConfig, error)
}

type slackPoster interface {
	PostMessageContext(ctx context.Context, channelID string, options ...slack.MsgOption) (string, string, error)
}

var newConfigProvider = func(ctx context.Context, region string) (configProvider, error) {
	return NewConfigClient(ctx, region)
}

type handlerDeps struct {
	secrets  secretProvider
	newSlack func(token string) slackPoster
}

func (d handlerDeps) handle(ctx context.Context, request events.CloudwatchLogsEvent) error {
	LOG_LEVEL := os.Getenv("LOG_LEVEL")
	AWS_REGION := os.Getenv("REGION")
	S3_BUCKET_NAME := os.Getenv("S3_BUCKET_NAME")
	S3_FILENAME := os.Getenv("S3_FILENAME")
	setLogger(LOG_LEVEL)

	log.WithFields(log.Fields{
		"data":       request.AWSLogs.Data,
		"log_level":  LOG_LEVEL,
		"aws_region": AWS_REGION,
	}).Info("inputs")

	// Load Subscriber Configuration
	configClient, err := newConfigProvider(ctx, AWS_REGION)
	if err != nil {
		log.WithError(err).Error("failed_to_init_s3_client")
		return fmt.Errorf("init config client: %w", err)
	}

	c, cErr := configClient.LoadConfig(ctx, S3_BUCKET_NAME, S3_FILENAME)
	if cErr != nil {
		log.WithError(cErr).Error("failed_to_load_config")
		return fmt.Errorf("load config: %w", cErr)
	}

	if len(c.Subscribers) == 0 {
		err := fmt.Errorf("one or more subscribers must be configured")
		log.WithError(err).Error("no_subscribers_configured")
		return err
	}

	slackToken, err := d.secrets.GetAwsSecret(ctx, secret_slack_token)
	if err != nil {
		log.WithError(err).Error("failed_to_get_slack_token")
		return fmt.Errorf("get slack token secret: %w", err)
	}
	poster := d.newSlack(slackToken)

	oncallClient := NewGrafanaOncallClient()

	parsed, err := request.AWSLogs.Parse()
	if err != nil {
		log.WithError(err).Error("failed_to_parse_event")
		return err
	}

	log.WithField("count", len(parsed.LogEvents)).Info("events_received")
	if len(parsed.LogEvents) > 0 {
		for _, v := range parsed.LogEvents {
			log.WithField("data", v.Message).Debug("parsed_message")

			var event Event
			if strings.HasPrefix(parsed.LogStream, cloudwatch_eks_audit_log_prefix) {
				eksEvent, eksErr := parseEKSEvent(v)
				if eksErr != nil {
					return eksErr
				}

				event.EventSource = "EKS"
				event.EKS = eksEvent
				event.EKS.ClusterName = getEKSClusterName(parsed.LogGroup)

				log.WithFields(log.Fields{
					"source": event.EventSource,
					"uri":    event.EKS.RequestURI,
				}).Info("eks_event")
			} else {
				ctEvent, ctErr := parseCloudtrailEvent(v)
				if ctErr != nil {
					return ctErr
				}

				event.EventSource = ctEvent.EventSource
				event.Cloudtrail = ctEvent

				log.WithFields(log.Fields{
					"source": event.EventSource,
					"arn":    event.Cloudtrail.UserIdentity.Arn,
				}).Info("cloudtrail_event")
			}

			// Iterate over configured subscribers
			for _, s := range c.Subscribers {
				log.WithFields(log.Fields{
					"team":           s.Name,
					"event_source":   event.EventSource,
					"oncall_sources": s.Notifiers.GrafanaOncall.Sources,
					"slack_sources":  s.Notifiers.Slack.Sources,
				}).Info("Evaluating Subscriber...")
				if s.Notifiers.GrafanaOncall.Enabled && sliceContains(s.Notifiers.GrafanaOncall.Sources, event.EventSource) {
					msg := oncallClient.buildMessage(event)
					uid := uuid.New()
					alert := &Alert{
						UID:     uid.String(),
						Title:   fmt.Sprintf("Audit Event (%s)", event.EventSource),
						State:   "alerting",
						Message: msg,
					}
					log.WithFields(log.Fields{
						"team":        s.Name,
						"source":      event.EventSource,
						"alert_title": alert.Title,
					}).Info("Posting event to Grafana Oncall")
					log.WithFields(log.Fields{
						"team":   s.Name,
						"source": event.EventSource,
						"msg":    msg,
					}).Debug("grafana_oncall_message_payload")

					err := oncallClient.CreateAlert(s.Notifiers.GrafanaOncall.WebhookUrl, alert)
					if err != nil {
						log.WithError(err).WithFields(log.Fields{
							"team":   s.Name,
							"source": event.EventSource,
						}).Error("failed_post_to_grafana_oncall")
					} else {
						log.WithFields(log.Fields{
							"team":        s.Name,
							"source":      event.EventSource,
							"alert_title": alert.Title,
						}).Info("Message successfully sent to Grafana Oncall")
					}
				}

				if s.Notifiers.Slack.Enabled && sliceContains(s.Notifiers.Slack.Sources, event.EventSource) {
					log.WithFields(log.Fields{
						"team":   s.Name,
						"source": event.EventSource,
					}).Debug("Posting event to Slack")

					msg := buildMessage(event)
					pErr := postToSlack(ctx, poster, s.Notifiers.Slack.ChannelId, msg)
					if pErr != nil {
						log.WithFields(log.Fields{
							"channel_id": s.Notifiers.Slack.ChannelId,
						}).WithError(pErr).Error("failed_post_to_slack")
					}
				}
			}
		}
	}

	return nil
}

func main() {
	ctx := context.Background()
	region := os.Getenv("REGION")

	secretsClient, err := NewSecretsClient(ctx, region)
	if err != nil {
		log.Fatalf("failed_to_init_secrets_client: %v", err)
	}

	deps := handlerDeps{
		secrets: secretsClient,
		newSlack: func(token string) slackPoster {
			return slack.New(token)
		},
	}
	lambda.Start(deps.handle)
}

func parseEKSEvent(e events.CloudwatchLogsLogEvent) (*EKSEvent, error) {
	var event EKSEvent
	err := json.Unmarshal([]byte(e.Message), &event)
	if err != nil {
		return nil, err
	}

	return &event, nil
}

func parseCloudtrailEvent(e events.CloudwatchLogsLogEvent) (*CloudtrailEvent, error) {
	var event CloudtrailEvent
	err := json.Unmarshal([]byte(e.Message), &event)
	if err != nil {
		return nil, err
	}

	return &event, nil
}

func setLogger(level string) {
	log.SetFormatter(&log.JSONFormatter{})

	switch strings.ToUpper(level) {
	case "TRACE":
		log.SetLevel(log.TraceLevel)
	case "DEBUG":
		log.SetLevel(log.DebugLevel)
	case "INFO":
		log.SetLevel(log.InfoLevel)
	case "WARN":
		log.SetLevel(log.WarnLevel)
	case "ERROR":
		log.SetLevel(log.ErrorLevel)
	case "FATAL":
		log.SetLevel(log.FatalLevel)
	case "PANIC":
		log.SetLevel(log.PanicLevel)
	default:
		log.SetLevel(log.InfoLevel)
	}
}

func postToSlack(ctx context.Context, poster slackPoster, channelID string, msg slack.Message) error {
	postedChannel, timestamp, err := poster.PostMessageContext(
		ctx,
		channelID,
		slack.MsgOptionBlocks(msg.Blocks.BlockSet...),
		slack.MsgOptionAsUser(true),
	)
	if err != nil {
		return err
	}
	log.WithFields(log.Fields{
		"channel_id": postedChannel,
		"timestamp":  timestamp,
	}).Info("Message successfully sent to channel")

	return nil
}

// checks for a prefix match in a slice of strings or is a wildcard match
func sliceContains(s []string, e string) bool {
	for _, a := range s {
		if strings.HasPrefix(e, a) || a == "*" {
			return true
		}
	}
	return false
}

func getEKSClusterName(s string) string {
	clusterName := s
	clusterName = strings.TrimPrefix(clusterName, "/aws/eks/")
	clusterName = strings.TrimSuffix(clusterName, "/cluster")

	return clusterName
}
