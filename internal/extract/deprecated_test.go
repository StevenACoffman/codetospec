package extract_test

import (
	"slices"
	"testing"

	"github.com/StevenACoffman/codetospec/internal/extract"
)

// TestDeprecatedAPITypes: only API types declared deprecated, each name
// once, sorted; another kind with the attribute is not one.
func TestDeprecatedAPITypes(t *testing.T) {
	apiType := func(name, deprecated string) extract.Fact {
		return extract.Fact{
			Kind: extract.KindAPIType,
			ID:   "api_type." + name,
			Attrs: map[string]string{
				extract.AttrName: name, extract.AttrDeprecated: deprecated,
			},
		}
	}
	facts := []extract.Fact{
		apiType("MobileNavigation", extract.True),
		apiType("Assignment", "false"),
		apiType("HomepageNavigation", extract.True),
		apiType("HomepageNavigation", extract.True),
		{Kind: "symbol", ID: "symbol.x", Attrs: map[string]string{
			extract.AttrName: "x", extract.AttrDeprecated: extract.True,
		}},
	}
	got := extract.DeprecatedAPITypes(facts)
	if want := []string{"HomepageNavigation", "MobileNavigation"}; !slices.Equal(got, want) {
		t.Errorf("DeprecatedAPITypes = %q, want %q", got, want)
	}
}
