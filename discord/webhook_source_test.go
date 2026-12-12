package discord

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/bwmarrin/discordgo"
)

// A line relayed with source "site" is read by the chat page as "a member
// typed this on the site, and the name is theirs": it is drawn as that
// member's name, role colour and profile link included. A webhook picks its
// own display name per message, so only the site's own webhooks may carry that
// source. Every other webhook in the guild — an integration, anybody with
// Manage Webhooks, a leaked URL — is a Discord voice, or it could post as any
// member, staff included.

// noLinks answers that no Discord account is linked to a site account, which
// is true of every webhook author: a webhook message's author id is the
// webhook's own.
type noLinks struct{ LinkStore }

func (noLinks) GetDiscordLinkByDiscordID(context.Context, string) (*Link, error) { return nil, nil }

func webhookBot(t *testing.T, configured string, lookup func(id string) (*discordgo.Webhook, error)) (*DiscordBotService, *discordgo.Session) {
	t.Helper()
	settings := newFakeSettings()
	settings.m["webhook"] = configured
	d := &DiscordBotService{discordLinks: noLinks{}, settings: settings, webhookLookup: lookup}
	s := newState(t, &discordgo.Channel{ID: "c1", GuildID: guildID, Name: "general", Type: discordgo.ChannelTypeGuildText})
	s.State.User = &discordgo.User{ID: "bot"}
	return d, s
}

func relayed(webhookID, name string) *discordgo.Message {
	return &discordgo.Message{ID: "m1", ChannelID: "c1", Content: "hello", WebhookID: webhookID,
		Author: &discordgo.User{ID: "author-" + webhookID, Username: name}}
}

func TestOnlyTheSitesOwnWebhooksSpeakAsTheSite(t *testing.T) {
	lookups := map[string]int{}
	d, s := webhookBot(t, "https://discord.com/api/webhooks/9001/secret-token", func(id string) (*discordgo.Webhook, error) {
		lookups[id]++
		switch id {
		case "9002": // created by this bot, for a channel
			return &discordgo.Webhook{ID: id, User: &discordgo.User{ID: "bot"}}, nil
		case "9003": // somebody else's
			return &discordgo.Webhook{ID: id, User: &discordgo.User{ID: "a-member"}}, nil
		case "9004": // in a channel the bot may not manage
			return nil, &discordgo.RESTError{Response: &http.Response{StatusCode: http.StatusForbidden}}
		}
		return nil, errors.New("connection reset")
	})
	for _, tc := range []struct {
		hook, want, why string
	}{
		{"9001", "site", "the operator-configured chat webhook"},
		{"9002", "site", "a webhook this bot created"},
		{"9003", "discord", "a webhook somebody else created"},
		{"9004", "discord", "a webhook the bot may not read"},
		{"9005", "discord", "a webhook whose lookup failed"},
		{"", "discord", "a message that is not a webhook's"},
	} {
		for round := 1; round <= 2; round++ {
			cm, ok := d.buildChatMessage(context.Background(), s, relayed(tc.hook, "a-staff-name"), guildID)
			if !ok {
				t.Fatalf("%s: the message was dropped", tc.why)
			}
			if cm.Source != tc.want {
				t.Errorf("%s (round %d): source %q, want %q", tc.why, round, cm.Source, tc.want)
			}
			if cm.Author != "a-staff-name" || cm.Role != "" {
				t.Errorf("%s: author %q role %q, want the name it gave and no role", tc.why, cm.Author, cm.Role)
			}
		}
	}
	// The configured webhook is known from its URL; a settled answer is asked
	// for once; a failure is asked for again rather than remembered.
	for id, want := range map[string]int{"9001": 0, "9002": 1, "9003": 1, "9004": 1, "9005": 2} {
		if lookups[id] != want {
			t.Errorf("webhook %s looked up %d times, want %d", id, lookups[id], want)
		}
	}
}

// webhookFor records the hooks it creates or adopts, so the site's own
// per-channel hooks are known without a lookup.
func TestARememberedWebhookNeedsNoLookup(t *testing.T) {
	d, s := webhookBot(t, "", func(id string) (*discordgo.Webhook, error) {
		t.Errorf("looked up %s, which was already known", id)
		return nil, errors.New("unexpected")
	})
	d.rememberWebhook("9007", true)
	if !d.ownWebhook(context.Background(), s, "9007") {
		t.Error("a webhook this bot created is not the site's")
	}
}

// With no lookup injected, a session discordgo.New did not build must not be
// asked to make a REST call: that panics, and this runs in the message handler.
func TestWebhookLookupOnABareSessionIsNotOurs(t *testing.T) {
	d, s := webhookBot(t, "", nil)
	if d.ownWebhook(context.Background(), s, "9008") {
		t.Error("an unverifiable webhook was taken for the site's")
	}
}

func TestWebhookIDFromURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://discord.com/api/webhooks/111/tok":                  "111",
		"https://discordapp.com/api/v10/webhooks/222/tok?wait=true": "222",
		" https://discord.com/api/webhooks/333/tok ":                "333",
		"https://discord.com/api/webhooks/":                         "",
		"":                                                          "",
		"not a url":                                                 "",
	} {
		if got := webhookIDFromURL(raw); got != want {
			t.Errorf("webhookIDFromURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
