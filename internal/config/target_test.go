package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolve(t *testing.T) {
	saved := Context{DBAlias: "dev", SuperuserAlias: "default"}
	session := Context{DBAlias: "test", SuperuserAlias: "active"}
	for _, tc := range []struct {
		name                    string
		explicit, session, want Context
	}{
		{"saved fallback", Context{}, Context{}, saved},
		{"spaces are part of aliases", Context{DBAlias: " dev "}, session, Context{DBAlias: " dev "}},
		{"session overrides saved", Context{}, session, session},
		{"explicit DB matches saved only", Context{DBAlias: "DEV"}, session, Context{DBAlias: "DEV", SuperuserAlias: "default"}},
		{"explicit account overrides session", Context{SuperuserAlias: "explicit"}, session, Context{DBAlias: "test", SuperuserAlias: "explicit"}},
		{"other DB never inherits account", Context{DBAlias: "other"}, session, Context{DBAlias: "other"}},
		{"session DB without matching account", Context{}, Context{DBAlias: "other"}, Context{DBAlias: "other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Resolve(tc.explicit, tc.session, saved))
		})
	}
}

func TestValidateEmail(t *testing.T) {
	assert.NoError(t, ValidateEmail("test+bot@example.com"))
	for _, input := range []string{"", "invalid", "  ", "a@b@c", "A Name <name@example.com>"} {
		assert.Error(t, ValidateEmail(input), input)
	}
}
