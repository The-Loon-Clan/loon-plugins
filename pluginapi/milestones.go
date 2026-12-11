package pluginapi

import (
	"html/template"

	"github.com/gin-gonic/gin"
	"github.com/the-loon-clan/loon/core"
)

// The achievements plugin's milestone track, as a piece another plugin can
// draw inside its own card: one badge series as a line, a stop per badge,
// filled as far as the viewer has come. The daily reward card draws the login
// streak's track this way (operator, 2026-12-11: "we should combine" the two
// home cards), so the streak and its milestones read as one thing.

// MilestoneTrackName is where the achievements plugin registers its
// MilestoneTrack.
const MilestoneTrackName = "achievements.track"

// MilestoneTrack renders the signed-in viewer's track for the badges on one
// metric, without card chrome. Empty when the series has no badges or there
// is no viewer.
type MilestoneTrack func(gc *gin.Context, metric string) (template.HTML, error)

// LookupMilestoneTrack resolves it; absent on a host without achievements.
func LookupMilestoneTrack(c *core.Core) (MilestoneTrack, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(MilestoneTrackName)
	if !ok {
		return nil, false
	}
	f, ok := v.(MilestoneTrack)
	return f, ok
}
