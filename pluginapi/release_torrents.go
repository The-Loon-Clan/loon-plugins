// release_torrents.go declares the two seams that put a release's REAL
// torrent on the tracker: the host hands over the .torrent it fetched from the
// release's public source, and a release page asks for the copy a member may
// download.
//
// Different from tracker.mirror.make, which BUILDS a torrent from a release
// description with placeholder piece hashes because an index holds no bytes.
// Most of this site's releases were made FROM a public torrent, and that
// torrent already exists, hashed by whoever made it, seeded by a public swarm.
// Importing it gives members a .torrent that works the moment they open it.
package pluginapi

import (
	"context"
	"errors"
)

// TorrentImporterName is where the tracker publishes the import. Absent means
// no tracker, or an idle one; the host's fetch job then does nothing.
const TorrentImporterName = "tracker.import"

// TorrentImport is one fetched .torrent and the release it belongs to.
type TorrentImport struct {
	// ReleaseID is the host's id for the release, stored as torrents.nzb_id.
	ReleaseID int64
	// Raw is the .torrent exactly as the source served it. The tracker keeps
	// the info dict byte-for-byte (its SHA-1 IS the swarm) and the public
	// tracker list; everything else is dropped.
	Raw []byte
	// InfoHash is the hash the HOST expects, from its own record of the
	// release. The import is refused when the bytes hash to anything else:
	// a source that served the wrong file must not attach a different torrent
	// to this release.
	InfoHash string
}

// ErrTorrentRefused wraps every refusal that is about the BYTES — they do not
// parse, hash to the wrong torrent, are private, describe nothing. A caller
// treats it as permanent (fetching the same file again cannot help); any other
// error from Import is the tracker's own trouble and worth a retry.
var ErrTorrentRefused = errors.New("torrent refused")

// TorrentImporter registers fetched torrents.
type TorrentImporter interface {
	// Import stores the torrent and returns it as a mirror.
	//
	// Idempotent: importing the same torrent twice updates nothing that
	// matters and returns the stored row. Refuses, with an error that says
	// why, bytes that do not parse, hash to something other than InfoHash, or
	// carry private=1 — a private tracker's torrent is not ours to republish.
	Import(ctx context.Context, in TorrentImport) (TorrentMirror, error)
}

// ReleaseTorrentName is where the tracker publishes the per-viewer read a
// release page makes.
const ReleaseTorrentName = "tracker.release.torrent"

// ReleaseTorrentFunc answers "may this viewer download a torrent for this
// release, and from where".
//
// ok is false when the viewer lacks tracker access OR the release has no
// torrent — the caller renders nothing either way, and must not be able to
// tell the two apart, because which releases have torrents is itself the
// tracker's catalogue. The ACCESS decision is the tracker's, made with the
// same gate its own pages use, so a host cannot show the button to somebody
// the download route would refuse.
//
// The mirror's DownloadHref is set; Href (the torrent's page) is set too.
type ReleaseTorrentFunc func(ctx context.Context, viewerID, releaseID int64) (m TorrentMirror, ok bool, err error)
