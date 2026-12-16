package ratelimit

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/valkey-io/valkey-go"
)

//go:embed limit.lua
var limitScript string

var take = valkey.NewLuaScript(limitScript)

func OpenValkey(address, password string) (valkey.Client, error) {
	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{address}, Password: password, ForceSingleClient: true,
		DisableCache: true, DisableRetry: true, ConnWriteTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to Valkey: %w", err)
	}
	if err := client.Do(context.Background(), client.B().Ping().Build()).Error(); err != nil {
		client.Close()
		return nil, fmt.Errorf("ping Valkey: %w", err)
	}
	return client, nil
}

func (l *Limiter) Email(ctx context.Context, email string) error {
	return l.takeShared(ctx, "email:"+strings.ToLower(email), 0, EmailQuotas...)
}

func (l *Limiter) LoginFailure(ctx context.Context, identifier string) error {
	return l.takeShared(ctx, loginKey(identifier), 2*time.Minute, Quota{15, 5 * time.Minute})
}

func loginKey(identifier string) string { return "login:" + strings.ToLower(identifier) }

func (l *Limiter) LoginSuccess(ctx context.Context, identifier string) error {
	if l == nil {
		return nil
	}
	if l.shared == nil {
		return errors.New("missing Valkey client")
	}
	if err := l.shared.Do(ctx, l.shared.B().Del().Key(l.KeyPrefix+loginKey(identifier)).Build()).Error(); err != nil {
		return fmt.Errorf("clear login failures: %w", err)
	}
	return nil
}

func (l *Limiter) takeShared(ctx context.Context, key string, cooldown time.Duration, quotas ...Quota) error {
	if l == nil {
		return nil
	}
	if l.shared == nil {
		return errors.New("missing Valkey client")
	}
	args := []string{"", strconv.FormatInt(cooldown.Microseconds(), 10)}
	if l.Clock != nil {
		args[0] = strconv.FormatInt(l.Clock().UnixMicro(), 10)
	}
	for _, q := range quotas {
		args = append(args, strconv.Itoa(q.Limit), strconv.FormatInt(q.Window.Microseconds(), 10))
	}
	retry, err := take.Exec(ctx, l.shared, []string{l.KeyPrefix + key}, args).ToInt64()
	if err != nil {
		return fmt.Errorf("check shared rate limit: %w", err)
	}
	if retry > 0 {
		return &pkg.RateLimitError{RetryAfter: time.Duration(retry) * time.Microsecond}
	}
	return nil
}
