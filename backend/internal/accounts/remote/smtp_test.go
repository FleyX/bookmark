package remote

import (
	"context"
	"errors"
	"testing"
)

func TestSMTPValidationBeforeDial(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	mail := SMTP{Host: "127.0.0.1", Username: "sender@test.invalid"}
	if err := mail.Send(ctx, "invalid", "subject", "body"); err == nil || err.Error() != "邮件配置或地址无效" {
		t.Fatalf("invalid address: %v", err)
	}
	if err := mail.Send(ctx, "recipient@test.invalid", "subject", "body"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled request: %v", err)
	}
}
