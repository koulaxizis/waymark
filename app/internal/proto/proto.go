// Package proto is the Waymark Remote wire protocol: the message envelope, the
// closed command list, the error codes, the roles and what each role may do.
//
// Every message travels as JSON inside the encrypted channel. A command carries
// an id and a rising seq; the Agent answers each one with "ok" or "error", and
// ignores a presentation command whose seq is not newer than the last one it ran
// for that peer, so a double tap or a late retransmission never skips two slides.
package proto

import (
	"encoding/json"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/relay"
)

// Version is the protocol version. Both sides check it at pairing.
const Version = 1

// Message types.
const (
	TCmd      = "cmd"       // Controller -> Agent
	TOK       = "ok"        // Agent -> Controller, answer to a cmd
	TError    = "error"     // Agent -> Controller, answer to a cmd
	TState    = "state"     // Agent -> all, on every change and every 5 s
	TEvent    = "event"     // Agent -> all, e.g. a new file from the secretariat
	TFileData = "file.data" // Agent -> one Controller, a download chunk
	TBye      = "bye"       // either side, closing on purpose
	TAddrs    = "addrs"     // Controller -> Agent, where else to reach it
	TRTC      = "rtc"       // Agent Lite <-> Controller, a WebRTC offer and its answer
)

// Commands. The Agent runs these and nothing else: no shell, no arbitrary files.
const (
	CmdPing        = "ping"
	CmdStateGet    = "state.get"
	CmdControlTake = "control.take"
	CmdControlFree = "control.release"
	CmdFileList    = "file.list"
	CmdFileOffer   = "file.offer"
	CmdFileChunk   = "file.chunk"
	CmdFileDone    = "file.done"
	CmdFileGet     = "file.get"
	CmdFileMkdir   = "file.mkdir"
	CmdFileRename  = "file.rename"
	CmdFileDelete  = "file.delete"
	CmdPresOpen    = "pres.open"
	CmdPresStart   = "pres.start"
	CmdPresNext    = "pres.next"
	CmdPresPrev    = "pres.prev"
	CmdPresGoto    = "pres.goto"
	CmdPresBlack   = "pres.black"
	CmdPresEnd     = "pres.end"
	CmdPresClose   = "pres.close"
	// CmdPresMedia plays, pauses, seeks or sets the volume of a video
	// (Proposal 17, 0.2.3). MediaArgs says what.
	CmdPresMedia = "pres.media"
	// CmdSlidePreview asks for a slide's picture and speaker notes (0.1.2):
	// the Controller shows the next slide and the notes of this one.
	CmdSlidePreview = "slide.preview"
	// CmdScreenShot asks for one picture of the Agent's screen (0.2): the
	// Controller asks again after each answer, 2 to 5 times a second, while
	// its Screen tab is open. The Agent shows who is watching.
	CmdScreenShot = "screen.shot"
	// CmdFileCheck checks a presentation on this laptop (0.2): fonts that
	// are missing, videos that are missing or will not play, hidden slides,
	// features of a newer PowerPoint, the slide size against the displays.
	// Every role may ask: the secretariat sees the result too.
	CmdFileCheck = "file.check"
	// CmdFileFix applies one fix that a check offered: install a missing font
	// found in the folder for this user, or relink missing videos in a copy
	// named "name (Waymark).pptx". The speaker's file is never changed.
	CmdFileFix = "file.fix"
)

// Error codes. The Controller shows each one as a sentence and what to do.
const (
	ErrAppNotFound  = "APP_NOT_FOUND"
	ErrAppClosed    = "APP_CLOSED" // the presentation window was closed on the Agent
	ErrAppBehind    = "APP_BEHIND" // the OS kept the presentation behind another window
	ErrPermission   = "PERMISSION_NEEDED"
	ErrUnsupported  = "UNSUPPORTED"
	ErrHashMismatch = "HASH_MISMATCH"
	ErrNotHolder    = "NOT_HOLDER"
	ErrNotAllowed   = "NOT_ALLOWED"
	ErrFileType     = "FILE_TYPE"
	ErrBusy         = "BUSY"
	ErrBadRequest   = "BAD_REQUEST"
	ErrNotFound     = "NOT_FOUND"
	ErrInUse        = "IN_USE"
	ErrStale        = "STALE"
	ErrUnknown      = "UNKNOWN_COMMAND"
	ErrIO           = "IO"
	ErrVersion      = "VERSION"
	ErrScreenOff    = "SCREEN_OFF" // the presenter turned screen viewing off
)

// Msg is the single envelope for everything on the channel.
type Msg struct {
	V    int             `json:"v"`
	T    string          `json:"t"`
	ID   string          `json:"id,omitempty"`
	Seq  uint64          `json:"seq,omitempty"`
	Cmd  string          `json:"cmd,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
	Code string          `json:"code,omitempty"`
	Err  string          `json:"err,omitempty"`
}

// Role is chosen at pairing. The Agent may lower it, never raise it.
type Role string

const (
	RoleSecretariat Role = "secretariat" // Γραμματεία
	RoleOperator    Role = "operator"    // Χειριστής
	RoleSupervisor  Role = "supervisor"  // Εποπτεία
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	return r == RoleSecretariat || r == RoleOperator || r == RoleSupervisor
}

// Rank orders roles so the Agent can only lower one.
func (r Role) Rank() int {
	switch r {
	case RoleSecretariat:
		return 1
	case RoleOperator:
		return 2
	case RoleSupervisor:
		return 3
	}
	return 0
}

// IsPres reports a command that drives the presentation.
func IsPres(cmd string) bool { return strings.HasPrefix(cmd, "pres.") }

// NeedsHolder reports a command that only the holder of the control key may run.
func NeedsHolder(cmd string) bool { return IsPres(cmd) }

// Allowed is the role table of the Doc ("Ενιαίο μοντέλο με ρόλους"). The Agent
// checks it on every command, not only the Controller UI.
func Allowed(r Role, cmd string) bool {
	switch cmd {
	case CmdPing, CmdStateGet, CmdFileList, CmdFileOffer, CmdFileChunk, CmdFileDone,
		CmdFileGet, CmdFileMkdir, CmdFileRename, CmdFileDelete:
		return r.Valid() // the secretariat may not rename or delete a file in use; the Agent checks that
	case CmdFileCheck:
		return r.Valid()
	case CmdControlTake, CmdControlFree, CmdSlidePreview, CmdScreenShot, CmdFileFix:
		return r == RoleOperator || r == RoleSupervisor
	}
	if IsPres(cmd) {
		return r == RoleOperator || r == RoleSupervisor
	}
	return false
}

// Presentation states.
const (
	StatusIdle    = "idle"
	StatusOpen    = "open"
	StatusShowing = "showing"
	StatusBlack   = "black"
)

// Peer is one connected Controller as the Agent sees it.
type Peer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
	Path string `json:"path,omitempty"` // network of the link now: wired, wifi, cell, other
	// Browser is a phone or browser Controller (flow B).
	Browser bool `json:"browser,omitempty"`
}

// Addr is one address of the Controller, with the kind of network it is on
// (wired, wifi, cell, other). The list is sent best first.
type Addr struct {
	IP   string `json:"ip"`
	Kind string `json:"kind"`
}

// AddrsData is the body of a TAddrs message: every address the Agent can
// try, so a reconnect can move from a cable to Wi-Fi and back.
type AddrsData struct {
	Port  int    `json:"port"`
	Addrs []Addr `json:"addrs"`
	// Relay is the Controller's relay, when it has one set: the Agent tries
	// it when no address answers.
	Relay *relay.Config `json:"relay,omitempty"`
	// BT is the Controller's Bluetooth link ("AA:BB:CC:DD:EE:FF/5", see
	// btlink), when it has an adapter: the last path (Proposal 14).
	BT string `json:"bt,omitempty"`
}

// State is what the Agent reports on every change and every 5 s.
type State struct {
	Device  string `json:"device"`
	Agent   string `json:"agent"` // Agent version
	OS      string `json:"os"`
	App     string `json:"app,omitempty"`  // powerpoint, impress, viewer, ...
	File    string `json:"file,omitempty"` // path inside the Agent folder
	FileSHA string `json:"fileSha,omitempty"`
	// FileNewer is a newer version of the open file that arrived since (Β4).
	FileNewer string `json:"fileNewer,omitempty"`
	Slide     int    `json:"slide"`  // 0 = unknown
	Slides    int    `json:"slides"` // 0 = unknown
	Status    string `json:"status"`
	// Kind of what is open (KindSlides, KindImages, KindVideo; "" from
	// Agents before 0.2.3 means slides), and where a video is.
	Kind   string `json:"kind,omitempty"`
	Media  *Media `json:"media,omitempty"`
	Holder *Peer  `json:"holder,omitempty"`
	Peers  []Peer `json:"peers"`
	// Waiting are Controllers whose link is lost and that are coming back.
	// A browser among them may show a code to type on the Agent.
	Waiting []Peer `json:"waiting,omitempty"`
	// Watching are Controllers that look at this screen now (0.2).
	Watching []Peer `json:"watching,omitempty"`
	Folder   string `json:"folder"` // display name of the Agent folder
}

// Entry is one file or folder in a listing. Path is relative to the Agent
// folder and always uses forward slashes.
type Entry struct {
	Path  string `json:"path"`
	Dir   bool   `json:"dir,omitempty"`
	Size  int64  `json:"size,omitempty"`
	MTime int64  `json:"mtime"`          // Unix seconds
	Open  bool   `json:"open,omitempty"` // the presentation in use
	// Versions (Proposal 15, Β4): a file sent again under the same name is
	// kept as "name (2).ext", "name (3).ext"... Newer names the newest of
	// them on every older one; Latest marks the newest when there are
	// several.
	Newer  string `json:"newer,omitempty"`
	Latest bool   `json:"latest,omitempty"`
}

// Arguments of the commands that take any.

type OfferArgs struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"` // hex
}

// OfferReply tells the sender where to resume.
type OfferReply struct {
	ID     string `json:"id"`
	Path   string `json:"path"` // final name, may carry " (2)"
	Offset int64  `json:"offset"`
}

type ChunkArgs struct {
	ID     string `json:"id"`
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"` // base64 in JSON
}

type DoneArgs struct {
	ID string `json:"id"`
}

type GetArgs struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
}

// GetReply starts a download; file.data messages follow with the same id.
type GetReply struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// FileData is one download chunk. Last marks the end.
type FileData struct {
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"`
	Last   bool   `json:"last,omitempty"`
}

type PathArgs struct {
	Path string `json:"path"`
}

type RenameArgs struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type OpenArgs struct {
	Path string `json:"path"`
	App  string `json:"app,omitempty"` // "" or "auto", or a driver name
}

type StartArgs struct {
	From int `json:"from,omitempty"`
}

type GotoArgs struct {
	Slide int `json:"slide"`
}

type BlackArgs struct {
	On bool `json:"on"`
}

// Media actions for CmdPresMedia.
const (
	MediaPlay   = "play"
	MediaPause  = "pause"
	MediaToggle = "toggle"
	MediaSeek   = "seek"   // to Sec from the start
	MediaSkip   = "skip"   // by Sec, back when negative
	MediaVolume = "volume" // Vol from 0 to 1
	MediaMute   = "mute"   // Mute on or off
)

// MediaArgs drives the video that is open (Proposal 17).
type MediaArgs struct {
	Act  string  `json:"act"`
	Sec  float64 `json:"sec,omitempty"`
	Vol  float64 `json:"vol,omitempty"`
	Mute bool    `json:"mute,omitempty"`
}

// Media is where the open video is: seconds played of all, playing or not,
// and the volume. Pos and Dur are 0 while unknown.
type Media struct {
	Pos     float64 `json:"pos"`
	Dur     float64 `json:"dur"`
	Playing bool    `json:"playing"`
	Vol     float64 `json:"vol"`
	Muted   bool    `json:"muted,omitempty"`
	// Full is false when the system player shows the video: only
	// play/pause reaches it and Pos/Dur stay unknown.
	Full bool `json:"full,omitempty"`
}

// What is open (State.Kind).
const (
	KindSlides = "slides" // a presentation or a PDF
	KindImages = "images" // the pictures of a folder, one by one
	KindVideo  = "video"
)

// SlideArgs names one slide, from 1.
type SlideArgs struct {
	Slide int `json:"slide"`
}

// Preview is one slide as the Controller shows it: a small picture (JPEG or
// PNG, Mime says which; empty when the application cannot make one) and the
// speaker notes (empty when there are none or the application cannot read
// them).
type Preview struct {
	Slide int    `json:"slide"`
	Image []byte `json:"image,omitempty"` // base64 in JSON
	Mime  string `json:"mime,omitempty"`
	Notes string `json:"notes,omitempty"`
}

// ScreenArgs asks for one display, from 0, at most Width pixels wide.
type ScreenArgs struct {
	Display int `json:"display,omitempty"`
	Width   int `json:"width,omitempty"`
}

// Screen is one picture of an Agent display.
type Screen struct {
	Image    []byte `json:"image"` // JPEG, base64 in JSON
	Mime     string `json:"mime"`
	W        int    `json:"w"`
	H        int    `json:"h"`
	Display  int    `json:"display"`
	Displays int    `json:"displays"`
}

// Screen sizes the Agent sends: the Controller may ask for less.
const (
	ScreenMaxWidth = 1600
	ScreenMinGap   = 190 // ms between two pictures for one Controller: 5 fps at most
)

// PreviewWidth is the width in pixels of a preview picture.
const PreviewWidth = 480

type PingArgs struct {
	T0 int64 `json:"t0"`
}

// Event is pushed by the Agent.
type Event struct {
	Kind string `json:"kind"` // file.new, control.taken, disconnect
	Path string `json:"path,omitempty"`
	By   *Peer  `json:"by,omitempty"`
}

// ChunkSize is the transfer unit.
const ChunkSize = 64 << 10

// CheckArgs names the file to check, or to fix with the fix of one item.
type CheckArgs struct {
	Path string `json:"path"`
	Item string `json:"item,omitempty"`
}

// Check levels, from fine to will not work.
const (
	CheckOK   = "ok"
	CheckInfo = "info"
	CheckWarn = "warn"
	CheckBad  = "bad"
)

// Fixes a check item can offer.
const (
	FixInstallFont = "install" // a font file with that name is in the folder
	FixRelink      = "relink"  // the missing videos are in the folder: relink them in a copy
)

// CheckItem is one finding. Code and Args become a sentence on the
// Controller, in its language; Level never goes without the words.
type CheckItem struct {
	ID    string   `json:"id"`
	Level string   `json:"level"`
	Code  string   `json:"code"`
	Args  []string `json:"args,omitempty"`
	Fix   string   `json:"fix,omitempty"`
}

// Check is the result of a check of one file on this laptop.
type Check struct {
	Path  string      `json:"path"`
	Kind  string      `json:"kind"` // pptx, ppt, key, odp, pdf
	Items []CheckItem `json:"items"`
	// Fixed names what a fix did: the copy it wrote, or the font it installed.
	Fixed string `json:"fixed,omitempty"`
}

// OpenableExt is the closed list of types the Agent opens. Transfer accepts any
// type; the Agent never executes a file. A folder opens too: its pictures,
// one by one (Proposal 17).
var OpenableExt = map[string]bool{".pptx": true, ".ppt": true, ".key": true, ".odp": true, ".pdf": true,
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
	".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true, ".avi": true, ".wmv": true}

// ImageExt are the pictures a folder shows, one by one.
var ImageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}

// VideoExt are the videos the Agent opens. The built-in player plays
// BuiltinVideoExt; the rest open in the system's player.
var VideoExt = map[string]bool{".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true, ".avi": true, ".wmv": true}

// BuiltinVideoExt are the videos the built-in player plays (H.264/AAC or VP8/VP9).
var BuiltinVideoExt = map[string]bool{".mp4": true, ".m4v": true, ".webm": true}

// MaxFileSize per file.
const MaxFileSize = 2 << 30
