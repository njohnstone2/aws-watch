package main

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockSecretsManagerClient struct {
	getSecretValueFunc func(context.Context, *secretsmanager.GetSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

func (m *mockSecretsManagerClient) GetSecretValue(ctx context.Context, params *secretsmanager.GetSecretValueInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	return m.getSecretValueFunc(ctx, params, optFns...)
}

func TestGetAwsSecret(t *testing.T) {
	t.Run("returns the current secret value", func(t *testing.T) {
		client := &SecretsClient{client: &mockSecretsManagerClient{
			getSecretValueFunc: func(_ context.Context, params *secretsmanager.GetSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
				assert.Equal(t, "slack_token", aws.ToString(params.SecretId))
				assert.Equal(t, "AWSCURRENT", aws.ToString(params.VersionStage))
				return &secretsmanager.GetSecretValueOutput{SecretString: aws.String("xoxb-test")}, nil
			},
		}}

		value, err := client.GetAwsSecret("slack_token")

		require.NoError(t, err)
		assert.Equal(t, "xoxb-test", value)
	})

	t.Run("returns the AWS error", func(t *testing.T) {
		wantErr := errors.New("secret unavailable")
		client := &SecretsClient{client: &mockSecretsManagerClient{
			getSecretValueFunc: func(context.Context, *secretsmanager.GetSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
				return nil, wantErr
			},
		}}

		_, err := client.GetAwsSecret("slack_token")

		assert.ErrorIs(t, err, wantErr)
	})
}
