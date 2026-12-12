package reports

import (
	"context"
	"strings"
	"testing"

	"github.com/the-loon-clan/loon/core"
)

// The reporter is drawn by the site's one name widget: role colour, worn name
// effect and profile link, the same as on every other page. Asserted on the
// widget's markup (pluginapi.BuildUserTag), with the role coming from core's
// user lookup — the report row itself carries only the name.
func TestReporterIsDrawnByTheNameWidget(t *testing.T) {
	prev := fxCore
	fxCore = &core.Core{Users: core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			if name == "reportermalware" {
				return &core.User{Username: name, Role: core.RoleMod}, nil
			}
			return nil, nil
		},
	})}
	t.Cleanup(func() { fxCore = prev })

	withDeps(t, []Report{sample(1, "malware"), sample(2, "broken")}, 2)
	c, _ := get(t, "/admin/p/reports")
	html, err := (&Plugin{}).render(c)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	got := string(html)
	for _, want := range []string{
		`<td class="fs-sm"><span class="user-tag user-tag--mod"><a class="user-tag__link" href="/u/reportermalware" title="Moderator">reportermalware</a></span></td>`,
		// A member the lookup does not know still gets the chip, member-coloured.
		`<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/reporterbroken" title="Member">reporterbroken</a></span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("reporter cell missing the name widget %s\n---\n%s", want, got)
		}
	}
}
