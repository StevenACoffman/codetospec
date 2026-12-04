package extract

import "slices"

// DeprecatedAPITypes are the names of the API types facts declare
// deprecated (AttrDeprecated: every field they declare is): code a person
// may no longer need (DOMAIN_PLAN.md recommendation 21).
//
// Ensures: sorted, each name once.
func DeprecatedAPITypes(facts []Fact) []string {
	var names []string
	for i := range facts {
		f := &facts[i]
		if f.Kind == KindAPIType && f.Attrs[AttrDeprecated] == True && f.Attrs[AttrName] != "" {
			names = append(names, f.Attrs[AttrName])
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}
