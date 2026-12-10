package pluginapi

import "context"

// SourceLabelsName is where the rewards plugin publishes its source catalogue
// as plain words — what a metric or event is CALLED, which group it belongs
// to, and what it counts — so another plugin can say "12 of 30 days claimed"
// instead of printing "dailyreward.claimed" at a member.
//
// The catalogue is configuration (rewards' reward_sources table, operator-
// edited), so this reads it live. Absence is normal: a consumer without it
// falls back to its own text.
const SourceLabelsName = "rewards.sources.labels"

// SourceLabel is one source's member-facing words.
type SourceLabel struct {
	Key   string // the metric or event name, e.g. "forum.post.created"
	Label string // "Forum posts"
	Group string // "Forum", "Account" — a heading to group by
	Unit  string // "post"  (singular)
	Units string // "posts" (plural)
}

// SourceLabelsFunc returns the enabled sources' labels.
type SourceLabelsFunc func(ctx context.Context) ([]SourceLabel, error)
