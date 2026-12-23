package main

import (
	"time"

	log "github.com/sirupsen/logrus"
)

func logNotificationFailure(err error, team, destType, source string) {
	fields := notificationFailureMetric(destType)
	fields["team"] = team
	fields["type"] = destType
	fields["source"] = source
	log.WithError(err).WithFields(fields).Error("notification_failed")
}

// notificationFailureMetric returns CloudWatch Embedded Metric Format fields
// for a non-fatal notifier failure. In Lambda, setLogger uses JSONFormatter,
// so these fields become a metric in the aws-watch namespace that can be
// alarmed on without an additional AWS client or network call.
func notificationFailureMetric(destType string) log.Fields {
	return log.Fields{
		"_aws": map[string]any{
			"Timestamp": time.Now().UnixMilli(),
			"CloudWatchMetrics": []map[string]any{{
				"Namespace":  "aws-watch",
				"Dimensions": [][]string{{"DestinationType"}},
				"Metrics": []map[string]any{{
					"Name": "NotificationFailures",
					"Unit": "Count",
				}},
			}},
		},
		"DestinationType":      destType,
		"NotificationFailures": 1,
	}
}
