package bot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"on-demand-gaming/bot/internal/pulumi"
)

type setting struct {
	Name, Type, Description string
	Default                 any
	Secret, Required        bool
}

type providers map[string][]setting
type stackValues map[string]pulumi.ConfigValue

func loadProviders(dir string) (providers, error) {
	paths := map[string]string{"global": dir}
	for game := range games {
		paths[game] = filepath.Join(dir, "games", game)
	}
	result := providers{}
	for scope, path := range paths {
		file := filepath.Join(path, "config-provider.json")
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var list []setting
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if len(list) == 0 {
			return nil, fmt.Errorf("empty provider %s", file)
		}
		result[scope] = list
	}
	return result, nil
}

func (p providers) lookup(scope, name string) (setting, bool) {
	for _, item := range p[scope] {
		if item.Name == name {
			return item, true
		}
	}
	return setting{}, false
}

func configKey(scope, name string) string {
	if scope == "global" {
		scope = "gaming-vultr"
	}
	return scope + ":" + name
}

func (item setting) fallback() string {
	if item.Required {
		return "Unset (required)"
	}
	if item.Type == "string[]" {
		raw, _ := json.Marshal(item.Default)
		return string(raw)
	}
	return fmt.Sprint(item.Default)
}

func (p providers) display(scope string, item setting, values stackValues) string {
	if current, ok := values[configKey(scope, item.Name)]; ok {
		if item.Secret || current.Secret {
			return "******** [Configured, Secret]"
		}
		return current.Value + " [Configured]"
	}
	if scope != "global" && item.Default == "global:plan" {
		if plan, ok := values[configKey("global", "plan")]; ok {
			if plan.Secret {
				return "******** [Inherited from global, Secret]"
			}
			return plan.Value + " [Inherited from global]"
		}
		plan, _ := p.lookup("global", "plan")
		return plan.fallback() + " [Inherited from global default]"
	}
	if item.Required {
		return item.fallback()
	}
	if item.Secret {
		return "******** [Default, Secret]"
	}
	return item.fallback() + " [Default]"
}
