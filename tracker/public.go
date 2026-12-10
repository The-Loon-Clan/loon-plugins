package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/the-loon-clan/loon/bencode"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Imported public torrents.
//
// A torrent this tracker MADE (an upload, a mirror) is served with our announce
// URL alone and private=1: it exists only here. A torrent IMPORTED from a
// public source is the opposite case. Its swarm lives on the public trackers it
// was published with, so the download ADDS ours as the first tier and keeps
// theirs, and it is never marked private — private=1 sits inside the info dict,
// so setting it would change the info_hash and fork the member off the swarm
// they came for.

// maxImportBytes bounds a .torrent the import will read. A large season pack's
// .torrent is a few hundred kilobytes of piece hashes; ten megabytes refuses
// nothing real and keeps one bad source from parking a huge blob in the table.
const maxImportBytes = 10 << 20

// Limits on the public tracker list kept per torrent. Real torrents carry one
// to two dozen; the caps stop a hostile file from making every download huge.
const (
	maxTrackerTiers  = 20
	maxTrackersTotal = 40
	maxTrackerURLLen = 256
)

// ErrPrivateTorrent refuses a torrent flagged private=1. A private tracker's
// torrent carries that tracker's identity and is not ours to republish.
var ErrPrivateTorrent = fmt.Errorf("%w: private=1, and another tracker's torrent is not ours to republish", pluginapi.ErrTorrentRefused)

// PublicTrackersOf reads the announce and announce-list of a raw .torrent as
// BEP-12 tiers, keeping only plain http(s)/udp announce URLs without
// credentials, deduplicated, within the caps above.
//
// announce-list wins when present, as clients do; a bare announce becomes a
// single tier. Malformed entries are skipped rather than failing the import —
// the tracker list is a convenience, the info dict is the torrent.
func PublicTrackersOf(raw []byte) [][]string {
	top, err := bencode.ScanTopDict(raw)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	total := 0
	keep := func(span bencode.Span) (string, bool) {
		b, err := bencode.DecodeString(raw, span)
		if err != nil {
			return "", false
		}
		u := strings.TrimSpace(string(b))
		if !validPublicAnnounce(u) || seen[u] || total >= maxTrackersTotal {
			return "", false
		}
		seen[u] = true
		total++
		return u, true
	}

	var tiers [][]string
	if span, ok := top["announce-list"]; ok {
		if outer, err := bencode.DecodeList(raw, span); err == nil {
			for _, tierSpan := range outer {
				if len(tiers) >= maxTrackerTiers {
					break
				}
				inner, err := bencode.DecodeList(raw, tierSpan)
				if err != nil {
					continue
				}
				var tier []string
				for _, s := range inner {
					if u, ok := keep(s); ok {
						tier = append(tier, u)
					}
				}
				if len(tier) > 0 {
					tiers = append(tiers, tier)
				}
			}
		}
	}
	if len(tiers) == 0 {
		if span, ok := top["announce"]; ok {
			if u, ok := keep(span); ok {
				tiers = [][]string{{u}}
			}
		}
	}
	return tiers
}

// validPublicAnnounce accepts an absolute http, https or udp URL with a host
// and no userinfo, within the length cap. Anything else — a magnet, a
// relative path, a URL carrying credentials — is not a tracker a member's
// client should be handed by this site.
func validPublicAnnounce(u string) bool {
	if u == "" || len(u) > maxTrackerURLLen {
		return false
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || p.User != nil {
		return false
	}
	switch p.Scheme {
	case "http", "https", "udp":
		return true
	}
	return false
}

// BuildForUserPublic rebuilds an imported public torrent for one member: our
// announce URL as `announce` and as the first announce-list tier, the public
// tiers after it, the info dict unchanged, and NO private flag.
func BuildForUserPublic(infoBytes []byte, announceURL string, public [][]string) []byte {
	var w bencode.Writer
	w.BeginList()
	w.BeginList()
	w.Str(announceURL)
	w.End()
	for _, tier := range public {
		w.BeginList()
		for _, u := range tier {
			w.Str(u)
		}
		w.End()
	}
	w.End()
	return bencode.BuildOuterDict([]bencode.OuterField{
		{Key: "announce", Str: announceURL},
		{Key: "announce-list", Raw: w.Out()},
		{Key: "info", Raw: infoBytes},
	})
}

// buildDownload is the one place a stored torrent becomes the bytes a member
// downloads, so the download route and its tests cannot disagree about which
// shape a torrent gets.
func buildDownload(t *Torrent, announceURL string) []byte {
	if len(t.PublicTrackers) == 0 {
		return BuildForUser(t.InfoBytes, announceURL)
	}
	// Present, even as "[]", means imported: never private. An unreadable
	// list degrades to ours alone rather than to the private shape.
	var tiers [][]string
	_ = json.Unmarshal(t.PublicTrackers, &tiers)
	return BuildForUserPublic(t.InfoBytes, announceURL, tiers)
}

// DownloadPath is where this plugin serves a torrent's .torrent file. Exported
// for the same reason as TorrentPath: the route is registered here, so the
// path is built here.
func DownloadPath(infoHash string) string {
	if infoHash == "" {
		return ""
	}
	return "/tracker/download/" + infoHash
}

// importer implements pluginapi.TorrentImporter over the store.
type importer struct{ store Store }

var _ pluginapi.TorrentImporter = importer{}

func (im importer) Import(ctx context.Context, in pluginapi.TorrentImport) (pluginapi.TorrentMirror, error) {
	if in.ReleaseID <= 0 {
		return pluginapi.TorrentMirror{}, errors.New("import: no release id")
	}
	if len(in.Raw) == 0 || len(in.Raw) > maxImportBytes {
		return pluginapi.TorrentMirror{}, fmt.Errorf("%w: %d bytes is not a .torrent this tracker will store", pluginapi.ErrTorrentRefused, len(in.Raw))
	}
	s, err := Sanitize(in.Raw)
	if err != nil {
		return pluginapi.TorrentMirror{}, fmt.Errorf("%w: %v", pluginapi.ErrTorrentRefused, err)
	}
	want := strings.ToLower(strings.TrimSpace(in.InfoHash))
	if s.InfoHashHex != want {
		return pluginapi.TorrentMirror{}, fmt.Errorf("%w: hashes to %s, release expects %s", pluginapi.ErrTorrentRefused, s.InfoHashHex, want)
	}
	if s.Summary.Private {
		return pluginapi.TorrentMirror{}, ErrPrivateTorrent
	}
	if s.Summary.TotalSize <= 0 {
		return pluginapi.TorrentMirror{}, fmt.Errorf("%w: describes no data", pluginapi.ErrTorrentRefused)
	}

	var trackersJSON []byte
	if tiers := PublicTrackersOf(in.Raw); len(tiers) > 0 {
		trackersJSON, _ = json.Marshal(tiers)
	} else {
		// An empty list still marks the torrent as public, so the download
		// never sets the private flag on it. "[]" rather than NULL for that.
		trackersJSON = []byte("[]")
	}
	files := make([]torrentFile, 0, len(s.Summary.Files))
	for _, f := range s.Summary.Files {
		files = append(files, torrentFile{Path: f.Path, Length: f.Length})
	}
	filesJSON, _ := json.Marshal(files)
	nzbID := in.ReleaseID
	t := &Torrent{
		InfoHash: s.InfoHashHex, Name: s.Summary.Name, Size: s.Summary.TotalSize,
		PieceLength: s.Summary.PieceLength, FileCount: len(s.Summary.Files),
		FilesJSON: filesJSON, InfoBytes: s.InfoBytes, NzbID: &nzbID,
		PublicTrackers: trackersJSON,
	}
	if err := im.store.UpsertTorrent(ctx, t); err != nil {
		return pluginapi.TorrentMirror{}, err
	}
	stored, err := im.store.Torrent(ctx, s.InfoHashHex)
	if err != nil {
		return pluginapi.TorrentMirror{}, err
	}
	if stored == nil {
		return pluginapi.TorrentMirror{}, fmt.Errorf("import: torrent %s vanished after upsert", s.InfoHashHex)
	}
	return toMirror(stored), nil
}

// releaseTorrent builds the pluginapi.ReleaseTorrentFunc a release page calls.
// The entitlement check is the tracker's own Gate, the same one its pages and
// its download route use.
func releaseTorrent(store Store, gate Gate) pluginapi.ReleaseTorrentFunc {
	return func(ctx context.Context, viewerID, releaseID int64) (pluginapi.TorrentMirror, bool, error) {
		if viewerID <= 0 || releaseID <= 0 || !gate.Entitled(ctx, viewerID) {
			return pluginapi.TorrentMirror{}, false, nil
		}
		t, err := store.TorrentByNzbID(ctx, releaseID)
		if err != nil {
			return pluginapi.TorrentMirror{}, false, err
		}
		if t == nil {
			return pluginapi.TorrentMirror{}, false, nil
		}
		return toMirror(t), true, nil
	}
}
