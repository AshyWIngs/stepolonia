package content

import (
	"math/big"
	"reflect"
	"slices"
)

func equalFieldRules(before, after Definition) bool {
	previous, previousErr := configFor(before)
	next, nextErr := configFor(after)
	if previous.MinLength != nil && *previous.MinLength == 0 {
		previous.MinLength = nil
	}
	if next.MinLength != nil && *next.MinLength == 0 {
		next.MinLength = nil
	}
	return previousErr == nil && nextErr == nil && reflect.DeepEqual(previous, next)
}

// FieldRulesEditable reports whether a registered field supports a backwards-
// compatible rule revision. The field's type and visibility remain stable.
func FieldRulesEditable(field Definition) bool {
	if field.Key == slugFieldKey {
		return false
	}
	switch field.Kind {
	case kindString, kindText, kindMarkdown, kindInteger, kindDecimal, kindEnum:
		return true
	default:
		return false
	}
}

func compatibleFieldRules(before, after Definition) bool {
	if !FieldRulesEditable(before) {
		return false
	}
	previous, previousErr := configFor(before)
	next, nextErr := configFor(after)
	if previousErr != nil || nextErr != nil || previous.Slug != next.Slug {
		return false
	}
	switch before.Kind {
	case kindString, kindText, kindMarkdown:
		return relaxedLowerLength(previous.MinLength, next.MinLength) &&
			(next.MaxLength == nil || previous.MaxLength != nil && *next.MaxLength >= *previous.MaxLength)
	case kindInteger, kindDecimal:
		return relaxedNumericBound(previous.Min, next.Min, false) && relaxedNumericBound(previous.Max, next.Max, true)
	case kindEnum:
		return len(next.Codes) >= len(previous.Codes) && slices.Equal(previous.Codes, next.Codes[:len(previous.Codes)])
	default:
		return false
	}
}

func relaxedLowerLength(previous, next *int) bool {
	return next == nil || *next == 0 || previous != nil && *next <= *previous
}

func relaxedNumericBound(previous, next *string, upper bool) bool {
	if next == nil {
		return true
	}
	if previous == nil {
		return false
	}
	oldValue, oldOK := new(big.Rat).SetString(*previous)
	newValue, newOK := new(big.Rat).SetString(*next)
	if !oldOK || !newOK {
		return false
	}
	comparison := newValue.Cmp(oldValue)
	if upper {
		return comparison >= 0
	}
	return comparison <= 0
}
