package main

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

type secretProvider interface {
	GetAwsSecret(ctx context.Context, name string) (string, error)
}

type resolvedSecret struct {
	value string
	err   error
}

// resolveDestinationSecrets fetches each distinct secret-ref once per
// invocation so all events and destinations share the resolved values.
func resolveDestinationSecrets(ctx context.Context, secrets SecretGetter, c *AppConfig) map[string]resolvedSecret {
	out := make(map[string]resolvedSecret)
	for _, s := range c.Subscribers {
		for _, dest := range s.Destinations() {
			if dest.SecretRef == "" {
				continue
			}
			if _, seen := out[dest.SecretRef]; seen {
				continue
			}
			value, err := secrets.GetAwsSecret(ctx, dest.SecretRef)
			out[dest.SecretRef] = resolvedSecret{value: value, err: err}
		}
	}
	return out
}

type SecretsManagerClientInterface interface {
	GetSecretValue(ctx context.Context, params *secretsmanager.GetSecretValueInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

type SecretsClient struct {
	client SecretsManagerClientInterface
}

func NewSecretsClient(ctx context.Context, region string) (*SecretsClient, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, err
	}

	// Create Secrets Manager client
	svc := secretsmanager.NewFromConfig(cfg)

	return &SecretsClient{
		client: svc,
	}, nil
}

func (c *SecretsClient) GetAwsSecret(ctx context.Context, secretName string) (string, error) {
	input := &secretsmanager.GetSecretValueInput{
		SecretId:     aws.String(secretName),
		VersionStage: aws.String("AWSCURRENT"),
	}

	result, err := c.client.GetSecretValue(ctx, input)
	if err != nil {
		return "", err
	}

	// Returns the decrypted secret
	return *result.SecretString, nil
}
