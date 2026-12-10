package tracker

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"

	"github.com/the-loon-clan/loon/bencode"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

const testAnnounce = "https://amenzb.example/api/tracker/announce/PASSKEY"

// publicTorrent builds a .torrent as a public site serves it: an announce, an
// announce-list with a duplicate, a credentialled URL and a magnet that must
// all be filtered, and an info dict whose hash the test can compute.
func publicTorrent(private bool) (raw []byte, hash string) {
	info := "d6:lengthi12345e4:name8:show.mkv12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaa"
	if private {
		info += "7:privatei1e"
	}
	info += "e"
	var al bencode.Writer
	al.BeginList()
	al.BeginList()
	al.Str("http://nyaa.tracker.wf:7777/announce")
	al.End()
	al.BeginList()
	al.Str("udp://open.stealth.si:80/announce")
	al.Str("http://nyaa.tracker.wf:7777/announce") // duplicate of tier 1
	al.Str("http://user:pw@evil.example/announce") // credentials
	al.Str("magnet:?xt=urn:btih:abc")              // not a tracker
	al.End()
	al.End()
	raw = bencode.BuildOuterDict([]bencode.OuterField{
		{Key: "announce", Str: "http://nyaa.tracker.wf:7777/announce"},
		{Key: "announce-list", Raw: al.Out()},
		{Key: "comment", Str: "https://nyaa.si/view/1"},
		{Key: "info", Raw: []byte(info)},
	})
	sum := sha1.Sum([]byte(info))
	return raw, hex.EncodeToString(sum[:])
}

func TestPublicTrackersOfFiltersAndKeepsTiers(t *testing.T) {
	raw, _ := publicTorrent(false)
	got := PublicTrackersOf(raw)
	want := [][]string{
		{"http://nyaa.tracker.wf:7777/announce"},
		{"udp://open.stealth.si:80/announce"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tiers = %v, want %v", got, want)
	}
}

func TestPublicTrackersOfFallsBackToAnnounce(t *testing.T) {
	raw := bencode.BuildOuterDict([]bencode.OuterField{
		{Key: "announce", Str: "udp://tracker.example:1337/announce"},
		{Key: "info", Raw: []byte("d4:name1:x6:lengthi1ee")},
	})
	got := PublicTrackersOf(raw)
	if len(got) != 1 || len(got[0]) != 1 || got[0][0] != "udp://tracker.example:1337/announce" {
		t.Fatalf("tiers = %v", got)
	}
}

func TestImportStoresPublicTorrentAndDownloadKeepsSwarm(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore()
	raw, hash := publicTorrent(false)

	m, err := importer{store}.Import(ctx, pluginapi.TorrentImport{ReleaseID: 42, Raw: raw, InfoHash: hash})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if m.InfoHash != hash || m.DownloadHref != "/tracker/download/"+hash {
		t.Fatalf("mirror = %+v", m)
	}
	stored, _ := store.Torrent(ctx, hash)
	if stored == nil || stored.NzbID == nil || *stored.NzbID != 42 || stored.Size != 12345 {
		t.Fatalf("stored = %+v", stored)
	}

	blob := buildDownload(stored, testAnnounce)
	// The swarm identity must survive: same info hash as the source file.
	h, err := bencode.InfoHash(blob)
	if err != nil || hex.EncodeToString(h[:]) != hash {
		t.Fatalf("download hashes to %x (err %v), want %s", h, err, hash)
	}
	top, err := bencode.ScanTopDict(blob)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := top["private"]; ok {
		t.Fatal("an imported public torrent must not be marked private")
	}
	if _, ok := top["comment"]; ok {
		t.Fatal("source metadata other than trackers should be dropped")
	}
	ann, _ := bencode.DecodeString(blob, top["announce"])
	if string(ann) != testAnnounce {
		t.Fatalf("announce = %q, want ours", ann)
	}
	// announce-list: ours first, then the public tiers.
	var tiers [][]string
	outer, _ := bencode.DecodeList(blob, top["announce-list"])
	for _, ts := range outer {
		inner, _ := bencode.DecodeList(blob, ts)
		var tier []string
		for _, s := range inner {
			b, _ := bencode.DecodeString(blob, s)
			tier = append(tier, string(b))
		}
		tiers = append(tiers, tier)
	}
	want := [][]string{{testAnnounce}, {"http://nyaa.tracker.wf:7777/announce"}, {"udp://open.stealth.si:80/announce"}}
	if !reflect.DeepEqual(tiers, want) {
		t.Fatalf("announce-list = %v, want %v", tiers, want)
	}
}

// A torrent this tracker made keeps the old shape: ours alone, private.
func TestDownloadOfOwnTorrentStaysPrivate(t *testing.T) {
	_, info := buildFakeTorrent()
	blob := buildDownload(&Torrent{InfoBytes: info}, testAnnounce)
	top, _ := bencode.ScanTopDict(blob)
	if _, ok := top["announce-list"]; ok {
		t.Fatal("own torrent grew an announce-list")
	}
	if _, ok := top["private"]; !ok {
		t.Fatal("own torrent lost its private flag")
	}
}

func TestImportRefusals(t *testing.T) {
	ctx := context.Background()
	pub, hash := publicTorrent(false)
	priv, privHash := publicTorrent(true)
	cases := []struct {
		name string
		in   pluginapi.TorrentImport
	}{
		{"wrong hash", pluginapi.TorrentImport{ReleaseID: 1, Raw: pub, InfoHash: "0000000000000000000000000000000000000000"}},
		{"private", pluginapi.TorrentImport{ReleaseID: 1, Raw: priv, InfoHash: privHash}},
		{"garbage", pluginapi.TorrentImport{ReleaseID: 1, Raw: []byte("<html>rate limited</html>"), InfoHash: hash}},
		{"empty", pluginapi.TorrentImport{ReleaseID: 1, Raw: nil, InfoHash: hash}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemStore()
			_, err := importer{store}.Import(ctx, tc.in)
			if !errors.Is(err, pluginapi.ErrTorrentRefused) {
				t.Fatalf("err = %v, want ErrTorrentRefused", err)
			}
			if got, _ := store.TorrentByNzbID(ctx, 1); got != nil {
				t.Fatal("a refused import stored a torrent")
			}
		})
	}
}

func TestReleaseTorrentIsGatedOnTheEntitlement(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore()
	raw, hash := publicTorrent(false)
	if _, err := (importer{store}).Import(ctx, pluginapi.TorrentImport{ReleaseID: 7, Raw: raw, InfoHash: hash}); err != nil {
		t.Fatal(err)
	}
	entitled := map[int64]bool{1: true}
	fn := releaseTorrent(store, Gate{Entitled: func(_ context.Context, id int64) bool { return entitled[id] }})

	if m, ok, err := fn(ctx, 1, 7); err != nil || !ok || m.DownloadHref == "" {
		t.Fatalf("member of the group: ok=%v err=%v m=%+v", ok, err, m)
	}
	if _, ok, _ := fn(ctx, 2, 7); ok {
		t.Fatal("a member without tracker.access was offered the torrent")
	}
	if _, ok, _ := fn(ctx, 1, 8); ok {
		t.Fatal("a release with no torrent answered ok")
	}
	if _, ok, _ := fn(ctx, 0, 7); ok {
		t.Fatal("an anonymous viewer answered ok")
	}
}
