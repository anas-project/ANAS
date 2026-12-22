package userinstance

import (
	"errors"
	"regexp"
)

var ErrEnrollmentLimit = errors.New("user instance registration limit reached")

var anchorPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidAnchor reports whether value is a permanent directory identity key in
// canonical form. The all-zero key never names a person.
func ValidAnchor(value string) bool {
	return anchorPattern.MatchString(value) && value != "00000000-0000-0000-0000-000000000000"
}

var instanceNumber = regexp.MustCompile(`^u-[0-9a-f]{32}$`)

// ValidID accepts only opaque, Core-generated instance numbers.
func ValidID(id string) bool { return instanceNumber.MatchString(id) }
