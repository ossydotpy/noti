package providers

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
)

func redactSecrets(text string, secretValues ...string) string {
	if text == "" {
		return text
	}
	values := make([]string, 0, len(secretValues))
	for _, value := range secretValues {
		if value != "" {
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool {
		return len(values[i]) > len(values[j])
	})
	redacted := text
	for _, value := range values {
		redacted = strings.ReplaceAll(redacted, value, "***")
	}
	return redacted
}

func isRequestTimeout(err error) bool {
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}
