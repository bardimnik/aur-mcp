package validate

import (
	"errors"
	"strings"
	"testing"
)

func repeatStrings(value string, count int) []string {
	out := make([]string, count)
	for i := range out {
		out[i] = value
	}
	return out
}

func TestPackageBase(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool // true if valid
	}{
		{"valid min length", "ab", true},
		{"valid simple", "yay", true},
		{"valid hyphen", "python-foo", true},
		{"valid digits hyphen", "lib32-glibc", true},
		{"valid at sign", "gtk4@example", true},
		{"valid underscore", "a_b", true},
		{"valid plus", "x+y", true},
		{"valid max length", strings.Repeat("a", 255), true},
		{"invalid empty", "", false},
		{"invalid too short", "a", false},
		{"invalid uppercase", "Yay", false},
		{"invalid leading hyphen", "-yay", false},
		{"invalid leading dot", ".yay", false},
		{"invalid space", "yay foo", false},
		{"invalid semicolon", "yay;rm", false},
		{"invalid newline", "yay\n", false},
		{"invalid too long", strings.Repeat("a", 256), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := PackageBase(tt.value)
			if tt.want && err != nil {
				t.Fatalf("PackageBase(%q): got error %v, want nil", tt.value, err)
			}
			if !tt.want {
				if err == nil {
					t.Fatalf("PackageBase(%q): got nil, want error wrapping ErrInvalid", tt.value)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("PackageBase(%q): error %v does not wrap ErrInvalid", tt.value, err)
				}
			}
		})
	}
}

func TestComment(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"valid simple", "outdated", true},
		{"valid spaces", "a b c", true},
		{"valid apostrophe", "it's broken", true},
		{"valid unicode", "ümlaut ok", true},
		{"valid min length", "abc", true},
		{"valid max length", strings.Repeat("a", 1000), true},
		{"invalid too short", "ab", false},
		{"invalid trimmed too short", "  a  ", false},
		{"invalid newline", "abc\nboom", false},
		{"invalid null byte", "abc\x00def", false},
		{"invalid too long", strings.Repeat("a", 1001), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Comment(tt.value)
			if tt.want && err != nil {
				t.Fatalf("Comment(%q): got error %v, want nil", tt.value, err)
			}
			if !tt.want {
				if err == nil {
					t.Fatalf("Comment(%q): got nil, want error wrapping ErrInvalid", tt.value)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Comment(%q): error %v does not wrap ErrInvalid", tt.value, err)
				}
			}
		})
	}
}

func TestKeywords(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{"valid nil", nil, true},
		{"valid empty", []string{}, true},
		{"valid multiple", []string{"audio", "music"}, true},
		{"valid single char", []string{"x"}, true},
		{"valid max element length", []string{strings.Repeat("a", 64)}, true},
		{"valid max count", repeatStrings("ok", 20), true},
		{"invalid empty element", []string{""}, false},
		{"invalid space", []string{"has space"}, false},
		{"invalid tab", []string{"tab\there"}, false},
		{"invalid element too long", []string{"ok", strings.Repeat("a", 65)}, false},
		{"invalid too many", repeatStrings("ok", 21), false},
		{"invalid newline", []string{"bad\nkey"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Keywords(tt.values)
			if tt.want && err != nil {
				t.Fatalf("Keywords(%q): got error %v, want nil", tt.values, err)
			}
			if !tt.want {
				if err == nil {
					t.Fatalf("Keywords(%q): got nil, want error wrapping ErrInvalid", tt.values)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Keywords(%q): error %v does not wrap ErrInvalid", tt.values, err)
				}
			}
		})
	}
}

func TestUsernames(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{"valid nil", nil, true},
		{"valid empty", []string{}, true},
		{"valid min element length", []string{"ab"}, true},
		{"valid multiple", []string{"alice", "bob_1", "a.b-c"}, true},
		{"valid max element length", []string{strings.Repeat("a", 32)}, true},
		{"valid max count", repeatStrings("alice", 20), true},
		{"invalid empty element", []string{""}, false},
		{"invalid too short", []string{"a"}, false},
		{"invalid leading hyphen", []string{"-alice"}, false},
		{"invalid space", []string{"alice bob"}, false},
		{"invalid slash", []string{"a/b"}, false},
		{"invalid element too long", []string{strings.Repeat("a", 33)}, false},
		{"invalid too many", repeatStrings("alice", 21), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Usernames(tt.values)
			if tt.want && err != nil {
				t.Fatalf("Usernames(%q): got error %v, want nil", tt.values, err)
			}
			if !tt.want {
				if err == nil {
					t.Fatalf("Usernames(%q): got nil, want error wrapping ErrInvalid", tt.values)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Usernames(%q): error %v does not wrap ErrInvalid", tt.values, err)
				}
			}
		})
	}
}

func TestSearchKeyword(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"valid simple", "yay", true},
		{"valid two runes", "ab", true},
		{"valid unicode", "ümlaut", true},
		{"valid max length", strings.Repeat("a", 200), true},
		{"invalid empty", "", false},
		{"invalid one rune", "ü", false},
		{"invalid too long", strings.Repeat("a", 201), false},
		{"invalid newline", "bad\nkey", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SearchKeyword(tt.value)
			if tt.want && err != nil {
				t.Fatalf("SearchKeyword(%q): got error %v, want nil", tt.value, err)
			}
			if !tt.want {
				if err == nil {
					t.Fatalf("SearchKeyword(%q): got nil, want error wrapping ErrInvalid", tt.value)
				}
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("SearchKeyword(%q): error %v does not wrap ErrInvalid", tt.value, err)
				}
			}
		})
	}
}

func TestSearchField(t *testing.T) {
	valid := []string{
		"name", "name-desc", "maintainer", "comaintainers", "depends",
		"makedepends", "optdepends", "checkdepends", "provides", "conflicts",
		"replaces", "groups", "submitter",
	}
	for _, field := range valid {
		t.Run("valid "+field, func(t *testing.T) {
			if err := SearchField(field); err != nil {
				t.Fatalf("SearchField(%q): got error %v, want nil", field, err)
			}
		})
	}

	invalid := []string{"", "name;", "Name", "bogus"}
	for _, field := range invalid {
		t.Run("invalid "+field, func(t *testing.T) {
			err := SearchField(field)
			if err == nil {
				t.Fatalf("SearchField(%q): got nil, want error wrapping ErrInvalid", field)
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("SearchField(%q): error %v does not wrap ErrInvalid", field, err)
			}
		})
	}
}
