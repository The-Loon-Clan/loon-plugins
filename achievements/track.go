package achievements

import (
	"context"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// The milestone track (operator, 2026-12-10): one badge series drawn as a
// line, a stop at each badge, filled as far as the member has come.
//
//	== 7 === 30 ==== 100 ===== 365
//
// Each segment is longer than the one before it, as in that sketch, so a
// ladder whose steps grow (7, 30, 365) still reads as a ladder rather than a
// line with every stop crushed at the left. The fill is per segment, so the
// track shows "past the first stop and a third of the way to the next".
//
// The series is the operator's pick (admin settings), defaulting to the
// login streak's best run. A series with no enabled, visible badges draws
// nothing, so the card appears once the badges exist.

// settingStore is the operator's knobs.
type settingStore interface {
	Setting(ctx context.Context, key string) (string, error)
	SaveSetting(ctx context.Context, key, value string) error
}

const (
	trackMetricKey     = "track_metric"
	defaultTrackMetric = "dailyreward.best"
)

type trackStep struct {
	Name      string
	Threshold int64
	Tier      string
	Earned    bool
	// Fill is how much of the segment leading to this stop is done, 0-100.
	Fill int
	// Grow is the segment's relative length.
	Grow      int
	Icon      string
	ImagePath string
}

type trackVM struct {
	Label    string
	Units    string
	Progress int64
	// ProgressUnits and RemainingUnits are Units in the right number for
	// the figure beside them ("1 day", "6 days").
	ProgressUnits, RemainingUnits string
	Steps                         []trackStep
	Next                          *trackStep
	Remaining                     int64
	Href                          string
}

// buildTrack lays out one metric's series for a member. mine is the member's
// standing (Achievements); ok is false when the series has nothing to draw.
func buildTrack(defs []AchievementDef, mine []Achievement, metric string, lbl pluginapi.SourceLabel) (trackVM, bool) {
	var series []AchievementDef
	for _, d := range defs {
		if d.Metric == metric && d.Enabled && !d.Hidden && d.Threshold > 0 {
			series = append(series, d)
		}
	}
	if len(series) == 0 {
		return trackVM{}, false
	}
	sort.SliceStable(series, func(i, j int) bool { return series[i].Threshold < series[j].Threshold })

	earned := map[string]bool{}
	names := map[string]string{}
	var progress int64
	for _, a := range mine {
		if a.Metric != metric {
			continue
		}
		earned[a.Slug] = a.Earned()
		names[a.Slug] = a.Name
		if a.Progress > progress {
			progress = a.Progress
		}
	}

	vm := trackVM{Label: lbl.Label, Units: lbl.Units, Progress: progress}
	unitsFor := func(n int64) string {
		if n == 1 && lbl.Unit != "" {
			return lbl.Unit
		}
		return lbl.Units
	}
	vm.ProgressUnits = unitsFor(progress)
	if vm.Label == "" {
		vm.Label = metric
	}
	var prev int64
	for i, d := range series {
		tier := boardTiers[len(boardTiers)-1]
		if i < len(boardTiers) {
			tier = boardTiers[i]
		}
		st := trackStep{
			Name: d.Name, Threshold: d.Threshold, Tier: tier, Grow: i + 1,
			Earned: earned[d.Slug] || progress >= d.Threshold,
			Icon:   d.Icon, ImagePath: d.ImagePath,
		}
		if n := names[d.Slug]; n != "" {
			st.Name = n // the viewer's localized name, when the board resolved one
		}
		switch {
		case progress >= d.Threshold:
			st.Fill = 100
		case progress > prev:
			st.Fill = int((progress - prev) * 100 / (d.Threshold - prev))
		}
		vm.Steps = append(vm.Steps, st)
		prev = d.Threshold
	}
	for i := range vm.Steps {
		if !vm.Steps[i].Earned {
			vm.Next = &vm.Steps[i]
			vm.Remaining = vm.Steps[i].Threshold - progress
			vm.RemainingUnits = unitsFor(vm.Remaining)
			break
		}
	}
	vm.Href = "/p/achievements"
	if lbl.Group != "" {
		vm.Href += "?" + url.Values{"cat": {groupKey(lbl.Group)}}.Encode()
	}
	return vm, true
}

// trackMetric is the series the operator picked.
func (p *Plugin) trackMetric(ctx context.Context) string {
	if p.settings != nil {
		if v, err := p.settings.Setting(ctx, trackMetricKey); err == nil && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return defaultTrackMetric
}

func (p *Plugin) renderTrack(gc *gin.Context) (template.HTML, error) {
	if p.store == nil {
		return "", nil
	}
	return p.trackHTML(gc, p.trackMetric(gc.Request.Context()), "achievement_track.html")
}

// renderBareTrack is pluginapi.MilestoneTrack: the track for one metric with
// no card around it, for another plugin's card (the daily reward's).
func (p *Plugin) renderBareTrack(gc *gin.Context, metric string) (template.HTML, error) {
	return p.trackHTML(gc, metric, "achievement_track_bare.html")
}

// trackHTML draws the viewer's track for metric with the named template.
func (p *Plugin) trackHTML(gc *gin.Context, metric, tmpl string) (template.HTML, error) {
	u, ok := p.viewer(gc)
	if !ok || p.store == nil || p.tmpl == nil {
		return "", nil
	}
	ctx := gc.Request.Context()
	defs, err := p.store.ListAchievementDefs(ctx)
	if err != nil {
		return "", err
	}
	mine, err := p.store.Achievements(ctx, u.ID)
	if err != nil {
		return "", err
	}
	for i := range mine {
		mine[i].Name = p.localizedName(gc, mine[i])
	}
	vm, ok := buildTrack(defs, mine, metric, p.sourceLabels(ctx)[metric])
	if !ok {
		return "", nil
	}
	var sb strings.Builder
	if err := p.tmpl.ExecuteTemplate(&sb, tmpl, vm); err != nil {
		return "", err
	}
	return template.HTML(sb.String()), nil
}

// ── the setting ─────────────────────────────────────────────────────────

type trackOption struct{ Value, Label string }

type trackSettingsVM struct {
	Current   string
	Options   []trackOption
	CSRFToken string
	Msg       string
}

func (p *Plugin) renderTrackSettings(gc *gin.Context) (template.HTML, error) {
	ctx := gc.Request.Context()
	defs, err := p.store.ListAchievementDefs(ctx)
	if err != nil {
		return "", err
	}
	labels := p.sourceLabels(ctx)
	seen := map[string]bool{}
	vm := trackSettingsVM{Current: p.trackMetric(ctx), CSRFToken: pluginapi.CSRFToken(p.core, gc), Msg: gc.Query("msg")}
	for _, d := range defs {
		if d.Metric == "" || seen[d.Metric] {
			continue
		}
		seen[d.Metric] = true
		lbl := labels[d.Metric].Label
		if lbl == "" {
			lbl = d.Metric
		}
		vm.Options = append(vm.Options, trackOption{Value: d.Metric, Label: lbl})
	}
	// The current pick stays selectable even before any badge measures it,
	// or saving the form would silently move the track elsewhere.
	if !seen[vm.Current] {
		lbl := labels[vm.Current].Label
		if lbl == "" {
			lbl = vm.Current
		}
		vm.Options = append(vm.Options, trackOption{Value: vm.Current, Label: lbl + " (no badges yet)"})
	}
	sort.SliceStable(vm.Options, func(i, j int) bool { return vm.Options[i].Label < vm.Options[j].Label })
	var sb strings.Builder
	if err := p.tmpl.ExecuteTemplate(&sb, "achievement_track_settings.html", vm); err != nil {
		return "", err
	}
	return template.HTML(sb.String()), nil
}

func (p *Plugin) actionSaveTrack(gc *gin.Context) (template.HTML, error) {
	if v, ok := gc.GetPostForm(trackMetricKey); ok {
		if err := p.settings.SaveSetting(gc.Request.Context(), trackMetricKey, strings.TrimSpace(v)); err != nil {
			return "", err
		}
	}
	gc.Redirect(http.StatusSeeOther, "/admin/settings/achievements?msg=saved")
	return "", nil
}

func (p *Plugin) registerTrack(c *core.Core) error {
	if err := c.Register(pluginapi.MilestoneTrackName, pluginapi.MilestoneTrack(p.renderBareTrack)); err != nil {
		return err
	}
	if err := c.RegisterView(core.View{
		Slug: "achievement-track", Title: "Milestones", Slot: core.SlotSiteWidget,
		MinRole: core.RoleUser,
		Render:  p.renderTrack,
	}); err != nil {
		return err
	}
	return c.RegisterView(core.View{
		Slug: "achievements", Title: "Achievements", Slot: core.SlotAdminSettings,
		MinRole: core.RoleAdmin,
		Render:  p.renderTrackSettings,
		Actions: map[string]func(*gin.Context) (template.HTML, error){
			"save": p.actionSaveTrack,
		},
	})
}
