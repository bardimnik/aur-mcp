// Package validate provides pure input validation for aur-mcp.
//
// Every function returns nil for valid input, or an error wrapping
// ErrInvalid for invalid input. Lengths are counted in runes.
package validate

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalid is wrapped by every error returned from this package.
var ErrInvalid = errors.New("invalid value")

var (
	packageBasePattern = regexp.MustCompile(`^[a-z0-9@_+][a-z0-9@._+-]*$`)
	usernamePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// searchFields lists the RPC search fields accepted by SearchField.
var searchFields = []string{
	"name",
	"name-desc",
	"maintainer",
	"comaintainers",
	"depends",
	"makedepends",
	"optdepends",
	"checkdepends",
	"provides",
	"conflicts",
	"replaces",
	"groups",
	"submitter",
}

// PackageBase validates an AUR package base name: 2..255 runes matching
// ^[a-z0-9@_+][a-z0-9@._+-]*$.
func PackageBase(name string) error {
	if n := utf8.RuneCountInString(name); n < 2 || n > 255 {
		return fmt.Errorf("%w: package base %q must be 2..255 runes long", ErrInvalid, name)
	}
	if !packageBasePattern.MatchString(name) {
		return fmt.Errorf("%w: package base %q must match ^[a-z0-9@_+][a-z0-9@._+-]*$", ErrInvalid, name)
	}
	return nil
}

// Comment validates a comment (for example, an out-of-date flag comment):
// after trimming surrounding whitespace it must be 3..1000 runes long and
// contain no control characters.
func Comment(comment string) error {
	trimmed := strings.TrimSpace(comment)
	if n := utf8.RuneCountInString(trimmed); n < 3 || n > 1000 {
		return fmt.Errorf("%w: comment must be 3..1000 runes long after trimming", ErrInvalid)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: comment must not contain control characters", ErrInvalid)
		}
	}
	return nil
}

// Keywords validates a list of keywords: at most 20 entries, each 1..64
// runes long and containing no whitespace or control characters.
func Keywords(keywords []string) error {
	if len(keywords) > 20 {
		return fmt.Errorf("%w: at most 20 keywords allowed, got %d", ErrInvalid, len(keywords))
	}
	for _, keyword := range keywords {
		if n := utf8.RuneCountInString(keyword); n < 1 || n > 64 {
			return fmt.Errorf("%w: keyword %q must be 1..64 runes long", ErrInvalid, keyword)
		}
		for _, r := range keyword {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return fmt.Errorf("%w: keyword %q must not contain whitespace or control characters", ErrInvalid, keyword)
			}
		}
	}
	return nil
}

// Usernames validates a list of usernames: at most 20 entries, each
// 2..32 runes matching ^[A-Za-z0-9][A-Za-z0-9._-]*$.
func Usernames(names []string) error {
	if len(names) > 20 {
		return fmt.Errorf("%w: at most 20 usernames allowed, got %d", ErrInvalid, len(names))
	}
	for _, name := range names {
		if n := utf8.RuneCountInString(name); n < 2 || n > 32 {
			return fmt.Errorf("%w: username %q must be 2..32 runes long", ErrInvalid, name)
		}
		if !usernamePattern.MatchString(name) {
			return fmt.Errorf("%w: username %q must match ^[A-Za-z0-9][A-Za-z0-9._-]*$", ErrInvalid, name)
		}
	}
	return nil
}

// SearchKeyword validates a search keyword: 2..200 runes long and
// containing no control characters.
func SearchKeyword(keyword string) error {
	if n := utf8.RuneCountInString(keyword); n < 2 || n > 200 {
		return fmt.Errorf("%w: search keyword %q must be 2..200 runes long", ErrInvalid, keyword)
	}
	for _, r := range keyword {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: search keyword %q must not contain control characters", ErrInvalid, keyword)
		}
	}
	return nil
}

// SearchField validates a search field against the supported RPC fields.
func SearchField(by string) error {
	for _, field := range searchFields {
		if by == field {
			return nil
		}
	}
	return fmt.Errorf("%w: unknown search field %q", ErrInvalid, by)
}
