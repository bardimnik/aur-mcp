package tools

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/validate"
)

// fakePkgInfo records calls and returns a canned result or error.
type fakePkgInfo struct {
	calls   []string
	results []rpc.Package
	err     error
}

func (f *fakePkgInfo) Search(_ context.Context, keyword, by string) ([]rpc.Package, error) {
	f.calls = append(f.calls, "search:"+keyword+"|"+by)
	return f.results, f.err
}

func (f *fakePkgInfo) Info(_ context.Context, names []string) ([]rpc.Package, error) {
	f.calls = append(f.calls, "info:"+strings.Join(names, ","))
	return f.results, f.err
}

func TestSearchHandlerDefaultsBy(t *testing.T) {
	fake := &fakePkgInfo{results: []rpc.Package{{Name: "yay"}, {Name: "paru"}}}
	_, out, err := searchHandler(fake)(context.Background(), nil, SearchInput{Keyword: "yay"})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if len(fake.calls) != 1 || fake.calls[0] != "search:yay|name-desc" {
		t.Errorf("calls = %v, want [\"search:yay|name-desc\"]", fake.calls)
	}
	if out.ResultCount != len(fake.results) {
		t.Errorf("ResultCount = %d, want %d", out.ResultCount, len(fake.results))
	}
	if len(out.Results) != len(fake.results) {
		t.Errorf("Results len = %d, want %d", len(out.Results), len(fake.results))
	}
}

func TestSearchHandlerValidates(t *testing.T) {
	cases := []struct {
		name string
		in   SearchInput
	}{
		{"short keyword", SearchInput{Keyword: "y"}},
		{"bogus field", SearchInput{Keyword: "yay", By: "bogus"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakePkgInfo{}
			_, _, err := searchHandler(fake)(context.Background(), nil, tc.in)
			if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("err = %v, want error wrapping validate.ErrInvalid", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("calls = %v, want none", fake.calls)
			}
		})
	}
}

func TestSearchHandlerClientError(t *testing.T) {
	boom := errors.New("boom")
	fake := &fakePkgInfo{err: boom}
	_, out, err := searchHandler(fake)(context.Background(), nil, SearchInput{Keyword: "yay"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %q", err, boom)
	}
	if !reflect.DeepEqual(out, SearchOutput{}) {
		t.Errorf("out = %+v, want zero SearchOutput", out)
	}
}

func TestSearchHandlerEmptyResultsNotNil(t *testing.T) {
	fake := &fakePkgInfo{results: nil}
	_, out, err := searchHandler(fake)(context.Background(), nil, SearchInput{Keyword: "yay"})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if out.ResultCount != 0 {
		t.Errorf("ResultCount = %d, want 0", out.ResultCount)
	}
	if out.Results == nil {
		t.Error("Results = nil, want empty slice")
	}
}

func TestInfoHandler(t *testing.T) {
	fake := &fakePkgInfo{results: []rpc.Package{{Name: "yay"}, {Name: "paru"}}}
	_, out, err := infoHandler(fake)(context.Background(), nil, InfoInput{Names: []string{"yay", "paru"}})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if len(fake.calls) != 1 || fake.calls[0] != "info:yay,paru" {
		t.Errorf("calls = %v, want [\"info:yay,paru\"]", fake.calls)
	}
	if out.ResultCount != 2 {
		t.Errorf("ResultCount = %d, want 2", out.ResultCount)
	}
	if len(out.Results) != 2 {
		t.Errorf("Results len = %d, want 2", len(out.Results))
	}
}

func TestInfoHandlerClientError(t *testing.T) {
	boom := errors.New("boom")
	fake := &fakePkgInfo{err: boom}
	_, out, err := infoHandler(fake)(context.Background(), nil, InfoInput{Names: []string{"yay"}})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %q", err, boom)
	}
	if !reflect.DeepEqual(out, InfoOutput{}) {
		t.Errorf("out = %+v, want zero InfoOutput", out)
	}
}

func TestInfoHandlerEmptyResultsNotNil(t *testing.T) {
	fake := &fakePkgInfo{results: nil}
	_, out, err := infoHandler(fake)(context.Background(), nil, InfoInput{Names: []string{"yay"}})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if out.Results == nil {
		t.Error("Results = nil, want empty slice")
	}
}

func TestInfoHandlerValidation(t *testing.T) {
	tooMany := make([]string, 101)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("pkg%d", i)
	}
	cases := []struct {
		name  string
		names []string
	}{
		{"empty", nil},
		{"too many", tooMany},
		{"bad name", []string{"Bad Name"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakePkgInfo{}
			_, _, err := infoHandler(fake)(context.Background(), nil, InfoInput{Names: tc.names})
			if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("err = %v, want error wrapping validate.ErrInvalid", err)
			}
			if len(fake.calls) != 0 {
				t.Errorf("calls = %v, want none", fake.calls)
			}
		})
	}
}
