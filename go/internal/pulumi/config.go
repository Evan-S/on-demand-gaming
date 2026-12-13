package pulumi

import (
	"context"
	"strings"
	"time"
)

type ConfigValue struct {
	Value  string
	Secret bool
}

func (p Stack) Config(ctx context.Context) (map[string]ConfigValue, error) {
	var values map[string]ConfigValue
	err := p.query(ctx, &values, "config")
	return values, err
}

// Use stdin to keep passwords out of process arguments. Array values are JSON
// strings, which Pulumi's Node.js Config.getObject parses in one read.
func (p Stack) SetConfig(ctx context.Context, key string, value *ConfigValue) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if value == nil {
		return p.command(ctx, "config", "rm", key).Run()
	}
	flag := "--plaintext"
	if value.Secret {
		flag = "--secret"
	}
	cmd := p.command(ctx, "config", "set", key, flag)
	cmd.Stdin = strings.NewReader(value.Value)
	return cmd.Run()
}
