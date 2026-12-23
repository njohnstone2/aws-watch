package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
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

type handlerDeps struct {
	config     configProvider
	secrets    secretProvider
	newSlack   func(token string) slackPoster
	doer       HTTPDoer
	registry   map[string]NotifierFactory
	bucketName string
	filename   string
}

func (d handlerDeps) handle(ctx context.Context, request events.CloudwatchLogsEvent) error {
	log.WithFields(log.Fields{
		"data": request.AWSLogs.Data,
	}).Debug("payload")

	// Load Subscriber Configuration
	c, cErr := d.config.LoadConfig(ctx, d.bucketName, d.filename)
	if cErr != nil {
		log.WithError(cErr).Error("failed_to_load_config")
		return fmt.Errorf("load config: %w", cErr)
	}

	if len(c.Subscribers) == 0 {
		err := fmt.Errorf("one or more subscribers must be configured")
		log.WithError(err).Error("no_subscribers_configured")
		return err
	}

	// For now the Slack token is fetched once per invocation to preserve rotation behavior and existing failure semantics.
	slackToken, err := d.secrets.GetAwsSecret(ctx, secret_slack_token)
	if err != nil {
		log.WithError(err).Error("failed_to_get_slack_token")
		return fmt.Errorf("get slack token secret: %w", err)
	}

	registry := d.registry
	if registry == nil {
		registry = Registry
	}
	notifierDeps := NotifierDeps{
		NewSlack: d.newSlack,
		Token:    slackToken,
		Doer:     d.doer,
		Secrets:  d.secrets,
	}
	resolvedSecrets := resolveDestinationSecrets(ctx, d.secrets, c)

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

			notification := NormalizeEvent(event)

			// Iterate over configured subscribers and their destinations.
			for _, s := range c.Subscribers {
				log.WithFields(log.Fields{
					"team":           s.Name,
					"event_source":   event.EventSource,
					"oncall_sources": s.Notifiers.GrafanaOncall.Sources,
					"slack_sources":  s.Notifiers.Slack.Sources,
				}).Info("Evaluating Subscriber...")

				for _, dest := range s.Destinations() {
					if !dest.Enabled || !sliceContains(dest.Sources, event.EventSource) {
						continue
					}
					factory, ok := registry[dest.Type]
					if !ok {
						log.WithFields(log.Fields{
							"team": s.Name,
							"type": dest.Type,
						}).Warn("unknown_notifier_type")
						continue
					}
					depsForDest := notifierDeps
					if dest.SecretRef != "" {
						resolved, ok := resolvedSecrets[dest.SecretRef]
						if !ok || resolved.err != nil {
							secretErr := resolved.err
							if secretErr == nil {
								secretErr = fmt.Errorf("secret %q not resolved", dest.SecretRef)
							}
							logNotificationFailure(secretErr, s.Name, dest.Type, event.EventSource)
							continue
						}
						depsForDest.SecretValue = resolved.value
					}
					if err := validateDestination(dest, depsForDest.SecretValue); err != nil {
						logNotificationFailure(err, s.Name, dest.Type, event.EventSource)
						continue
					}
					if err := factory(depsForDest, dest).Send(ctx, dest, notification); err != nil {
						logNotificationFailure(err, s.Name, dest.Type, event.EventSource)
					}
				}
			}
		}
	}

	return nil
}

func main() {
	LOG_LEVEL := os.Getenv("LOG_LEVEL")
	AWS_REGION := os.Getenv("REGION")
	S3_BUCKET_NAME := os.Getenv("S3_BUCKET_NAME")
	S3_FILENAME := os.Getenv("S3_FILENAME")
	setLogger(LOG_LEVEL)

	log.WithFields(log.Fields{
		"log_level":  LOG_LEVEL,
		"aws_region": AWS_REGION,
	}).Info("inputs")
	ctx := context.Background()

	configClient, err := NewConfigClient(ctx, AWS_REGION)
	if err != nil {
		log.WithError(err).Fatal("failed_to_init_s3_client")
	}

	secretsClient, err := NewSecretsClient(ctx, AWS_REGION)
	if err != nil {
		log.WithError(err).Fatal("failed_to_init_secrets_client")
	}

	httpDoer := newHTTPClient()
	deps := handlerDeps{
		config:  configClient,
		secrets: secretsClient,
		newSlack: func(token string) slackPoster {
			return slack.New(token)
		},
		doer:       httpDoer,
		bucketName: S3_BUCKET_NAME,
		filename:   S3_FILENAME,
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
