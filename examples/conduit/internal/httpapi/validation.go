package httpapi

import (
	"errors"

	"github.com/skudra-go/ant/validate"
)

// fieldErrors collects what is wrong with a request, by field, in the shape
// the spec answers with.
type fieldErrors map[string][]string

func (f fieldErrors) add(field, message string) {
	f[field] = append(f[field], message)
}

// rule is a check from ant's validate package and the message the spec's
// clients see when it fails.
type rule struct {
	check   func(string) error
	message string
}

var (
	ruleRequired = rule{check: validate.Required[string](), message: "can't be blank"}
	ruleEmail    = rule{check: validate.Email, message: "is invalid"}

	rulePasswordMin = rule{
		check:   validate.MinLength(8),
		message: "is too short (minimum is 8 characters)",
	}

	// bcrypt reads at most 72 bytes, and counts bytes, not characters.
	rulePasswordMax = rule{
		check: func(v string) error {
			if len(v) > 72 {
				return errors.New("too long")
			}

			return nil
		},
		message: "is too long (maximum is 72 bytes)",
	}
)

// check runs the rules in order and records the first one that fails.
func (f fieldErrors) check(field, value string, rules ...rule) {
	for _, r := range rules {
		if r.check(value) != nil {
			f.add(field, r.message)

			return
		}
	}
}

// checkOptional is check for a field of an update, which may be absent. A
// field that is present may not be null: none of the ones that use this can be
// cleared.
func (f fieldErrors) checkOptional(field string, value optional[string], rules ...rule) {
	switch {
	case !value.Set:
		return
	case value.Null:
		f.add(field, ruleRequired.message)
	default:
		f.check(field, value.Value, rules...)
	}
}
