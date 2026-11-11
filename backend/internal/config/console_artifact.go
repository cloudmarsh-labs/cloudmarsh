package config

import (
	"os"
	"strings"
)

type ConsoleArtifactMinioConfig struct {
	PublicEndpoint string
	Bucket         string
	AccessKey      string
	SecretKey      string
	Region         string
}

func LoadConsoleArtifactMinio() ConsoleArtifactMinioConfig {
	return ConsoleArtifactMinioConfig{
		PublicEndpoint: strings.TrimRight(strings.TrimSpace(os.Getenv("MINIO_PUBLIC_ENDPOINT")), "/"),
		Bucket:         strings.TrimSpace(os.Getenv("MINIO_BUCKET")),
		AccessKey:      strings.TrimSpace(os.Getenv("MINIO_ACCESS_KEY")),
		SecretKey:      strings.TrimSpace(os.Getenv("MINIO_SECRET_KEY")),
		Region:         strings.TrimSpace(os.Getenv("MINIO_REGION")),
	}
}
