package cli

import (
	"context"
	"slices"

	"github.com/jiseop121/pbdash/internal/config"
	"sort"
	"strings"
)

var (
	topLevelCommands []string
	subcommands      = map[string][]string{}
	commandFlags     = map[string][]string{}
)

func init() {
	for _, c := range commands {
		root, sub, _ := strings.Cut(c.Path, " ")
		if !slices.Contains(topLevelCommands, root) {
			topLevelCommands = append(topLevelCommands, root)
		}
		if sub != "" {
			subcommands[root] = append(subcommands[root], sub)
		}
		for _, o := range c.Options {
			commandFlags[c.Path] = append(commandFlags[c.Path], o.Name)
		}
	}
}

func (d *Dispatcher) Complete(line string) []string {
	tokens, current := splitCompletionTokens(line)

	if len(tokens) == 0 {
		return filterPrefix(topLevelCommands, current)
	}

	if len(tokens) == 1 {
		if subs, ok := subcommands[tokens[0]]; ok {
			return filterPrefix(subs, current)
		}
		return filterPrefix(commandFlags[tokens[0]], current)
	}
	prev := tokens[len(tokens)-1]
	if strings.HasPrefix(prev, "--") {
		return filterPrefix(d.flagValueSuggestions(tokens, prev), current)
	}

	key := commandKey(tokens)
	if strings.HasPrefix(current, "--") || current == "" {
		if flags, ok := commandFlags[key]; ok {
			return filterPrefix(flags, current)
		}
	}

	return filterPrefix(d.flagValueSuggestions(tokens, ""), current)
}

func splitCompletionTokens(line string) ([]string, string) {
	trimmedRight := strings.TrimRight(line, " \t\n\r")
	if trimmedRight == "" {
		return nil, ""
	}
	hasTrailingSpace := len(trimmedRight) != len(line)
	fields := strings.Fields(trimmedRight)
	if hasTrailingSpace {
		return fields, ""
	}
	if len(fields) == 0 {
		return nil, ""
	}
	return fields[:len(fields)-1], fields[len(fields)-1]
}

func commandKey(tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	if len(tokens) == 1 || len(subcommands[tokens[0]]) == 0 {
		return tokens[0]
	}
	return tokens[0] + " " + tokens[1]
}

func (d *Dispatcher) flagValueSuggestions(tokens []string, activeFlag string) []string {
	if activeFlag == "" && len(tokens) > 0 {
		last := tokens[len(tokens)-1]
		if strings.HasPrefix(last, "--") {
			activeFlag = last
		}
	}

	switch activeFlag {
	case "--db":
		return d.dbAliases()
	case "--superuser":
		return d.superuserAliases(optionValue(tokens, "--db"))
	default:
		for _, c := range commands {
			if c.Path == commandKey(tokens) {
				for _, opt := range c.Options {
					if opt.Name == activeFlag {
						return opt.Values
					}
				}
			}
		}
		return nil
	}
}

func optionValue(tokens []string, flag string) string {
	for i := 0; i < len(tokens)-1; i++ {
		if value, ok := strings.CutPrefix(tokens[i], flag+"="); ok {
			return value
		}
		if tokens[i] == flag {
			return tokens[i+1]
		}
	}
	return ""
}

func (d *Dispatcher) dbAliases() []string {
	items, err := d.dbStore.List()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Alias)
	}
	return out
}

func (d *Dispatcher) superuserAliases(dbAlias string) []string {
	var all []config.Superuser
	err := d.store.View(context.Background(), func(tx *config.Tx) error {
		saved, _, err := tx.Context.Load()
		if err != nil && dbAlias == "" && d.sessionCtx.DBAlias == "" {
			return err
		}
		target := config.Resolve(config.Context{DBAlias: dbAlias}, d.sessionCtx, saved)
		if target.DBAlias != "" {
			all, err = tx.SU.ListByDB(target.DBAlias)
		} else {
			all, err = tx.SU.List()
		}
		return err
	})
	if err != nil {
		return nil
	}
	set := map[string]struct{}{}
	for _, it := range all {
		set[it.Alias] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for alias := range set {
		out = append(out, alias)
	}
	sort.Strings(out)
	return out
}

func filterPrefix(candidates []string, prefix string) []string {
	if len(candidates) == 0 {
		return nil
	}
	lowerPrefix := strings.ToLower(prefix)
	out := make([]string, 0, len(candidates))
	for _, item := range candidates {
		if strings.HasPrefix(strings.ToLower(item), lowerPrefix) {
			out = append(out, item)
		}
	}
	return out
}
