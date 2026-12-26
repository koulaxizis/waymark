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
	// CmdPresPointer shows, moves or hides a laser dot on the slide in the
	// built-in viewer (Β3, 0.3b). PointerArgs says where. Pointer moves are
	// never sent again on a new link.
	CmdPresPointer = "pres.pointer"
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
	// Full control (0.3, Proposal 19). The holder asks with remote.ask; the
	// presenter answers on the Agent each time (Allow, View only, No). Then
	// remote.frame pulls the live picture, one answer per request, and
	// remote.input sends mouse and keys (only after Allow). remote.end, the
	// presenter's Stop button and Ctrl+Alt+Q end it.
	CmdRemoteAsk   = "remote.ask"
	CmdRemoteFrame = "remote.frame"
	CmdRemoteInput = "remote.input"
	CmdRemoteEnd   = "remote.end"
	// Shared clipboard (Proposal 19, idea 22): text only, during a
	// full-control session in full mode, and only when the presenter has
	// turned it on as well (off by default). Nothing is synced by itself:
	// remote.clip.set puts the Controller's text on the Agent's clipboard
	// and remote.clip.get reads the Agent's clipboard, each on a press.
	CmdRemoteClipSet = "remote.clip.set"
	CmdRemoteClipGet = "remote.clip.get"
	// CmdMsgSend sends a short message to everyone connected to this Agent
	// (Β6, 0.3b): the operator and the secretariat talk without a phone.
	// The Agent passes it on as an event "msg" and keeps no copy.
	CmdMsgSend = "msg.send"
	// The event programme (11, 0.3b): speakers, times and their files, kept
	// on the Agent in its folder. Every role reads it and the secretariat
	// prepares it; pres.speaker (holder only) moves to a speaker and opens
	// that speaker's file.
	CmdProgGet     = "prog.get"
	CmdProgSet     = "prog.set"
	CmdPresSpeaker = "pres.speaker"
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
	ErrRemoteOff    = "REMOTE_OFF" // full control is not allowed in the Agent's settings
	ErrDenied       = "DENIED"     // the presenter said no, or did not answer in time
	ErrNoGrant      = "NO_GRANT"   // ask for full control first, or the grant is view only
	ErrClipOff      = "CLIP_OFF"   // the presenter does not share the clipboard
	ErrTooBig       = "TOO_BIG"    // the text is over the clipboard limit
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

// IsRemote reports a full-control command (0.3).
func IsRemote(cmd string) bool { return strings.HasPrefix(cmd, "remote.") }

// Fleeting reports a command that is worth nothing late: pointer moves and
// full control. A Controller never sends one again on a new link.
func Fleeting(cmd string) bool { return IsRemote(cmd) || cmd == CmdPresPointer }

// NeedsHolder reports a command that only the holder of the control key may run.
func NeedsHolder(cmd string) bool { return IsPres(cmd) || IsRemote(cmd) }

// Allowed is the role table of the Doc ("Ενιαίο μοντέλο με ρόλους"). The Agent
// checks it on every command, not only the Controller UI.
func Allowed(r Role, cmd string) bool {
	switch cmd {
	case CmdPing, CmdStateGet, CmdFileList, CmdFileOffer, CmdFileChunk, CmdFileDone,
		CmdFileGet, CmdFileMkdir, CmdFileRename, CmdFileDelete:
		return r.Valid() // the secretariat may not rename or delete a file in use; the Agent checks that
	case CmdFileCheck, CmdMsgSend, CmdProgGet, CmdProgSet:
		return r.Valid()
	case CmdControlTake, CmdControlFree, CmdSlidePreview, CmdScreenShot, CmdFileFix,
		CmdRemoteAsk, CmdRemoteFrame, CmdRemoteInput, CmdRemoteEnd,
		CmdRemoteClipSet, CmdRemoteClipGet:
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
	// RemoteOK says the presenter allows requests for full control (0.3);
	// Remote is the session running now, if any. Every role sees it.
	RemoteOK bool    `json:"remoteOk,omitempty"`
	Remote   *Remote `json:"remote,omitempty"`
	// ClipOK says the presenter also shares the clipboard (text) during
	// full control (idea 22). Off by default.
	ClipOK bool `json:"clipOk,omitempty"`
	// The programme (11, 0.3b): the speaker now and how ready the files
	// are (Β5). Both are absent when there is no programme.
	Speaker *Speaker `json:"speaker,omitempty"`
	Ready   *Ready   `json:"ready,omitempty"`
}

// ProgItem is one talk of the programme.
type ProgItem struct {
	Time    string `json:"time,omitempty"` // "HH:MM", 24-hour clock
	Speaker string `json:"speaker"`
	Title   string `json:"title,omitempty"`
	File    string `json:"file,omitempty"`    // a path or a file name in the Agent folder
	Minutes int    `json:"minutes,omitempty"` // length of the talk, for the timer
}

// ProgArgs is the whole programme, as prog.set sends it.
type ProgArgs struct {
	Items []ProgItem `json:"items"`
}

// ProgRow is one talk with how ready its file is.
type ProgRow struct {
	ProgItem
	// Ready: nofile (no file named), missing (not in the folder yet),
	// checking, ok, warn or bad.
	Ready string `json:"ready"`
	Found string `json:"found,omitempty"` // the file in the folder it stands for
}

// Prog is the programme as prog.get answers it.
type Prog struct {
	Items   []ProgRow `json:"items"`
	Current int       `json:"current"` // index of the speaker now, -1 none
	Rev     int64     `json:"rev"`     // changes on every edit (Unix ms)
}

// Readiness words of a ProgRow.
const (
	ReadyNoFile   = "nofile"
	ReadyMissing  = "missing"
	ReadyChecking = "checking"
)

// Programme limits.
const (
	ProgMaxItems = 300
	ProgMaxText  = 200
)

// SpeakerArgs names the talk to move to.
type SpeakerArgs struct {
	Index int `json:"index"`
}

// Speaker is the talk going on now.
type Speaker struct {
	Index   int    `json:"index"`
	Speaker string `json:"speaker"`
	Title   string `json:"title,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	At      int64  `json:"at"` // when the operator moved to it (Unix ms)
}

// Ready counts the talks of the programme by how ready their files are.
type Ready struct {
	Total   int `json:"total"`
	OK      int `json:"ok"`
	Warn    int `json:"warn"`
	Bad     int `json:"bad"`
	Missing int `json:"missing"` // no file named, or not in the folder yet
	Waiting int `json:"waiting"` // being checked
}

// Full-control modes (0.3).
const (
	RemoteFull = "full" // picture, mouse and keys
	RemoteView = "view" // the live picture only
)

// Remote is the full-control session as everyone sees it.
type Remote struct {
	By    Peer   `json:"by"`
	Mode  string `json:"mode"`
	Since int64  `json:"since"` // Unix seconds
	// Limit says why a session the presenter allowed in full is view only:
	// ErrUnsupported (Linux Wayland, no display) or ErrPermission (macOS
	// Accessibility not given yet).
	Limit string `json:"limit,omitempty"`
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
	// Check is what the automatic check found (12, 0.3b): ok, warn or bad;
	// "" before it ran.
	Check string `json:"check,omitempty"`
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

// PointerArgs places the laser dot: X and Y from 0 to 1 across the slide
// as the Controller's preview shows it; On false hides it.
type PointerArgs struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	On bool    `json:"on"`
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

// FrameArgs asks for the next live picture of one display. Base is the Seq
// of the last frame the Controller drew in full, 0 for a fresh picture; the
// Agent then sends only the tiles that changed since Base.
type FrameArgs struct {
	Display int    `json:"display,omitempty"`
	Width   int    `json:"width,omitempty"`
	Base    uint64 `json:"base,omitempty"`
}

// Tile is one changed rectangle of a frame, in frame pixels.
type Tile struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Image []byte `json:"image"` // JPEG, base64 in JSON
}

// Frame is one live picture: a whole picture (Key) or the tiles that
// changed since Base. More says tiles are still left and the Controller
// should ask again at once. The pointer is drawn by the Controller from
// CX, CY (0..1 of the display, negative when it is on another display).
type Frame struct {
	Seq      uint64  `json:"seq"`
	Base     uint64  `json:"base"`
	Key      bool    `json:"key,omitempty"`
	W        int     `json:"w"`
	H        int     `json:"h"`
	Display  int     `json:"display"`
	Displays int     `json:"displays"`
	Tiles    []Tile  `json:"tiles,omitempty"`
	More     bool    `json:"more,omitempty"`
	CX       float64 `json:"cx"`
	CY       float64 `json:"cy"`
	// Paused is true while the presenter's own mouse or keys are in use:
	// input from the Controller waits (point 10 of Proposal 19).
	Paused bool   `json:"paused,omitempty"`
	Mode   string `json:"mode"`
}

// Input event kinds.
const (
	InMove  = "move"  // X, Y: 0..1 of the display
	InDown  = "down"  // button B down
	InUp    = "up"    // button B up
	InWheel = "wheel" // DX, DY in notches, down and right positive
	InKey   = "key"   // Code (KeyboardEvent.code) down or up
	InText  = "text"  // Text typed as characters, any layout
)

// Mouse buttons.
const (
	BtnLeft   = 0
	BtnMiddle = 1
	BtnRight  = 2
)

// InputEvent is one mouse or keyboard event from the Controller.
type InputEvent struct {
	K    string  `json:"k"`
	X    float64 `json:"x,omitempty"`
	Y    float64 `json:"y,omitempty"`
	B    int     `json:"b,omitempty"`
	DX   int     `json:"dx,omitempty"`
	DY   int     `json:"dy,omitempty"`
	Code string  `json:"code,omitempty"`
	Down bool    `json:"down,omitempty"`
	Text string  `json:"text,omitempty"`
}

// InputArgs is a batch of events for one display, in order.
type InputArgs struct {
	Display int          `json:"display,omitempty"`
	Events  []InputEvent `json:"events"`
}

// Limits of full control.
const (
	InputMaxEvents = 64  // events in one remote.input
	InputMaxText   = 256 // characters in one text event
	InputPerSecond = 120 // remote.input messages a second
	RemoteAskWait  = 30  // seconds the presenter has to answer
)

// ClipArgs is the text of remote.clip.set and the answer of remote.clip.get.
type ClipArgs struct {
	Text string `json:"text"`
}

// Clipboard limits: the size of the text in bytes (UTF-8), and the least
// time between two clipboard commands of one Controller.
const (
	ClipMaxBytes = 64 << 10
	ClipGapMs    = 500
)

// PreviewWidth is the width in pixels of a preview picture.
const PreviewWidth = 480

type PingArgs struct {
	T0 int64 `json:"t0"`
}

// Event is pushed by the Agent.
type Event struct {
	Kind string `json:"kind"` // file.new, control.taken, disconnect, remote.ended
	Path string `json:"path,omitempty"`
	By   *Peer  `json:"by,omitempty"`
	// Why full control ended (remote.ended): one of the RemoteEnd... words.
	Why string `json:"why,omitempty"`
	// Level of an automatic check (file.checked): ok, warn or bad.
	Level string `json:"level,omitempty"`
	// A message (msg): its text and when the Agent passed it on (Unix ms).
	Text string `json:"text,omitempty"`
	At   int64  `json:"at,omitempty"`
}

// MsgArgs is one short message (Β6).
type MsgArgs struct {
	Text string `json:"text"`
}

// Message limits: length in characters, and how many one Controller may
// send in a minute.
const (
	MsgMaxText   = 500
	MsgPerMinute = 30
)

// Why full control ended.
const (
	RemoteEndPresenter = "presenter" // the Stop button or Ctrl+Alt+Q on the Agent
	RemoteEndReleased  = "released"  // the Controller ended it or gave the key back
	RemoteEndTaken     = "taken"     // another Controller took the key
	RemoteEndOff       = "off"       // the presenter turned full control off
	RemoteEndLost      = "lost"      // the link stayed down too long
)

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
