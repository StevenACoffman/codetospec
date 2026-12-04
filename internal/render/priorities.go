package render

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/StevenACoffman/codetospec/internal/graph"
	"github.com/StevenACoffman/codetospec/internal/locale"
	"github.com/StevenACoffman/codetospec/internal/priority"
)

// shownUnrankedDomains is how many domains the priorities line names: a
// service has hundreds, each with unranked rules until a person is done.
const shownUnrankedDomains = 5

// priorityLine counts the rules per MoSCoW tier and the unranked ones,
// naming the domains with the most unranked rules, and the priorities
// matching no rule; "" when nothing is ranked and nothing is unused, so an
// output no person ranks keeps its README.
func priorityLine(nodes []graph.Node, unused []string, text *locale.Text) string {
	c := priority.Counted(nodes)
	ranked := 0
	for _, n := range c.ByTier {
		ranked += n
	}
	if ranked == 0 && len(unused) == 0 {
		return ""
	}
	line := fmt.Sprintf(text.PrioritiesFmt,
		c.ByTier[priority.Must], c.ByTier[priority.Should],
		c.ByTier[priority.Could], c.ByTier[priority.Wont], c.Unranked)
	if c.Unranked > 0 {
		domains := slices.SortedFunc(maps.Keys(c.UnrankedByDomain), func(a, b string) int {
			return cmp.Or(
				cmp.Compare(c.UnrankedByDomain[b], c.UnrankedByDomain[a]),
				cmp.Compare(a, b),
			)
		})
		var named []string
		for _, d := range domains[:min(len(domains), shownUnrankedDomains)] {
			named = append(named, "`"+d+"` ("+strconv.Itoa(c.UnrankedByDomain[d])+")")
		}
		line += fmt.Sprintf(text.UnrankedDomainsFmt, strings.Join(named, ", "))
	}
	if len(unused) > 0 {
		line += fmt.Sprintf(text.UnusedPrioritiesFmt, len(unused))
	}
	return line + "\n"
}
