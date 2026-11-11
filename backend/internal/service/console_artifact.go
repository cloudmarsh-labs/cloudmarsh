package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"lakehouse-platform/backend/internal/domain"
)

type ConsoleArtifactConfig struct {
	PublicEndpoint string
	Bucket         string
	AccessKey      string
	SecretKey      string
	Region         string
}

type ConsoleArtifactService struct {
	cfg     ConsoleArtifactConfig
	presign *s3.PresignClient
}

func NewConsoleArtifactService(cfg ConsoleArtifactConfig) (*ConsoleArtifactService, error) {
	if cfg.PublicEndpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("artifact MinIO 配置不完整")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	base := aws.Config{Region: cfg.Region, Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")}
	client := s3.NewFromConfig(base, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(strings.TrimRight(cfg.PublicEndpoint, "/"))
		options.UsePathStyle = true
	})
	return &ConsoleArtifactService{cfg: cfg, presign: s3.NewPresignClient(client)}, nil
}

func (s *ConsoleArtifactService) Presign(ctx context.Context, artifact domain.ConsoleArtifact, download bool) (string, error) {
	input := &s3.GetObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(artifact.ObjectKey)}
	if download {
		filename := strings.ReplaceAll(artifact.FileName, `"`, "")
		input.ResponseContentDisposition = aws.String(fmt.Sprintf(`attachment; filename="%s"`, filename))
	}
	result, err := s.presign.PresignGetObject(ctx, input, s3.WithPresignExpires(5*time.Minute))
	if err != nil {
		return "", err
	}
	return result.URL, nil
}
