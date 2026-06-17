package service

import (
	"errors"
	"strings"

	mongodbconnector "lakehouse-platform/backend/internal/connectors/mongodb"
	"lakehouse-platform/backend/internal/domain"
)

func normalizeMongoDBCreateInput(input CreateSourceInput) (CreateSourceInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.DatabaseName = strings.TrimSpace(input.DatabaseName)
	input.ConnectionURI = strings.TrimSpace(input.ConnectionURI)
	input.ConnectionOptions = strings.TrimSpace(input.ConnectionOptions)

	if input.ConnectionURI != "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(input.Host)), "mongodb") {
		rawURI := input.ConnectionURI
		if rawURI == "" {
			rawURI = input.Host
		}
		parsed, err := mongodbconnector.ParseConnectionURI(rawURI)
		if err != nil {
			return input, err
		}
		input.Protocol = parsed.Scheme
		input.Host = parsed.Hosts
		input.Port = 0
		input.Username = parsed.Username
		input.Password = parsed.Password
		input.ConnectionOptions = parsed.ConnectionOptions
		if input.DatabaseName == "" {
			input.DatabaseName = parsed.DatabaseNameHint
		}
	} else {
		input.Protocol = normalizeMongoDBProtocol(input.Protocol)
		input.Host = strings.TrimSpace(input.Host)
		input.Port = 0
		input.Username = strings.TrimSpace(input.Username)
		input.Password = strings.TrimSpace(input.Password)
		input.ConnectionOptions = mongodbconnector.NormalizeConnectionOptions(input.ConnectionOptions)
	}

	if input.Host == "" {
		return input, errors.New("MongoDB 数据源需要填写连接 URI 或 hosts")
	}
	if input.DatabaseName == "" {
		return input, errors.New("MongoDB 数据源需要填写探测数据库")
	}
	if input.Protocol == "" {
		input.Protocol = mongodbconnector.SchemeStandard
	}
	return input, nil
}

func normalizeMongoDBUpdateInput(existing domain.SourceInstance, input UpdateSourceInput) (UpdateSourceInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.DatabaseName = strings.TrimSpace(input.DatabaseName)
	input.ConnectionURI = strings.TrimSpace(input.ConnectionURI)
	input.ConnectionOptions = strings.TrimSpace(input.ConnectionOptions)
	if existing.Type != domain.SourceTypeMongoDB &&
		input.ConnectionURI == "" &&
		!strings.HasPrefix(strings.ToLower(strings.TrimSpace(input.Host)), "mongodb") {
		return input, errors.New("切换为 MongoDB 数据源时需要填写 MongoDB URI")
	}

	if input.ConnectionURI != "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(input.Host)), "mongodb") {
		rawURI := input.ConnectionURI
		if rawURI == "" {
			rawURI = input.Host
		}
		parsed, err := mongodbconnector.ParseConnectionURI(rawURI)
		if err != nil {
			return input, err
		}
		input.Protocol = parsed.Scheme
		input.Host = parsed.Hosts
		input.Port = 0
		input.Username = parsed.Username
		input.Password = parsed.Password
		input.ConnectionOptions = parsed.ConnectionOptions
		if input.DatabaseName == "" {
			input.DatabaseName = parsed.DatabaseNameHint
		}
	} else {
		input.Protocol = firstNonEmptyService(normalizeMongoDBProtocol(input.Protocol), existing.Protocol, mongodbconnector.SchemeStandard)
		input.Host = firstNonEmptyService(strings.TrimSpace(input.Host), existing.Host)
		input.Port = 0
		input.Username = firstNonEmptyService(strings.TrimSpace(input.Username), existing.Username)
		input.Password = strings.TrimSpace(input.Password)
		if input.Password == "" {
			input.Password = existing.Password
		}
		if input.ConnectionOptions == "" {
			input.ConnectionOptions = existing.ConnectionOptions
		} else {
			input.ConnectionOptions = mongodbconnector.NormalizeConnectionOptions(input.ConnectionOptions)
		}
		if input.DatabaseName == "" {
			input.DatabaseName = existing.DatabaseName
		}
	}

	if input.Host == "" {
		return input, errors.New("MongoDB 数据源需要填写连接 URI 或 hosts")
	}
	if input.DatabaseName == "" {
		return input, errors.New("MongoDB 数据源需要填写探测数据库")
	}
	return input, nil
}

func normalizeMongoDBProtocol(protocol string) string {
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	if protocol == mongodbconnector.SchemeSRV {
		return mongodbconnector.SchemeSRV
	}
	return mongodbconnector.SchemeStandard
}

func firstNonEmptyService(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
