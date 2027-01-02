package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
)

// progSeq numbers the test's commands. time.Now alone is not enough: on
// Windows two calls in a row can read the same clock value, and the Agent
// ignores a command whose number is not higher than the last one.
var progSeq atomic.Uint64

func init() { progSeq.Store(uint64(time.Now().UnixNano())) }

func progCall(t *testing.T, a *Agent, p *peer, cmd string, args any) *proto.Msg {
	t.Helper()
	a.mu.Lock()
	p.progAt = time.Time{} // the test writes faster than ProgEvery
	a.mu.Unlock()
	b, _ := json.Marshal(args)
	return a.handle(p, p.conn, proto.Msg{V: 1, T: proto.TCmd, ID: "p", Seq: progSeq.Add(1), Cmd: cmd, Args: b})
}

func rowsOf(t *testing.T, r *proto.Msg) proto.Prog {
	t.Helper()
	if r == nil || r.T != proto.TOK {
		t.Fatalf("answer: %+v", r)
	}
	var p proto.Prog
	if err := json.Unmarshal(r.Data, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestProgramme: the secretariat writes the programme, every row says how
// ready its file is, the check runs by itself, and the programme stays in
// the folder for the next start.
func TestProgramme(t *testing.T) {
	a, op, _ := newTestAgent(t, quietUI{}, nil)
	a.mu.Lock()
	a.prog.every = 0
	a.mu.Unlock()
	root := a.store.Root()
	os.MkdirAll(filepath.Join(root, "Αίθουσα Α"), 0o755)
	os.WriteFile(filepath.Join(root, "Αίθουσα Α", "Talk.pdf"), []byte("%PDF-1.4 fake"), 0o644)
	sec := &peer{info: proto.Peer{ID: "sec", Name: "Γραμματεία", Role: proto.RoleSecretariat}, conn: &nullLink{}, stop: make(chan struct{})}
	a.mu.Lock()
	a.peers[sec.info.ID] = sec
	a.mu.Unlock()

	items := []proto.ProgItem{
		{Time: "09:00", Speaker: "Μαρία Π.", Title: "Άνοιγμα", File: "talk.pdf", Minutes: 15},
		{Time: "9:20", Speaker: "Γιώργος Κ.", File: "missing.pptx", Minutes: 20},
		{Speaker: "Διάλειμμα"},
		{}, // an empty row is dropped
	}
	got := rowsOf(t, progCall(t, a, sec, proto.CmdProgSet, proto.ProgArgs{Items: items}))
	if len(got.Items) != 3 || got.Current != -1 || got.Rev == 0 {
		t.Fatalf("set: %+v", got)
	}
	if r := got.Items[0]; r.Found != "Αίθουσα Α/Talk.pdf" {
		t.Fatalf("file by name in a subfolder: %+v", r)
	}
	if got.Items[1].Ready != proto.ReadyMissing || got.Items[2].Ready != proto.ReadyNoFile {
		t.Fatalf("missing / no file: %+v", got.Items)
	}
	// The first check reads the installed fonts once: on Windows that
	// takes several seconds.
	var first string
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); {
		first = rowsOf(t, progCall(t, a, sec, proto.CmdProgGet, nil)).Items[0].Ready
		if first != proto.ReadyChecking {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if first != proto.CheckOK && first != proto.CheckWarn {
		t.Fatalf("the automatic check gave %q", first)
	}
	st := a.State()
	if st.Ready == nil || st.Ready.Total != 3 || st.Ready.Missing != 2 || st.Ready.OK+st.Ready.Warn != 1 {
		t.Fatalf("ready count: %+v", st.Ready)
	}
	// The file list shows the check too.
	var l []proto.Entry
	json.Unmarshal(progCall(t, a, sec, proto.CmdFileList, nil).Data, &l)
	for _, e := range l {
		if e.Path == "Αίθουσα Α/Talk.pdf" && e.Check == "" {
			t.Fatalf("file list: %+v", e)
		}
	}

	// Bad programmes are refused whole.
	for _, bad := range [][]proto.ProgItem{
		{{Speaker: "x", Time: "25:00"}},
		{{Speaker: "x", Minutes: -1}},
		{{Speaker: "a\x07b"}},
		{{Speaker: strings.Repeat("α", proto.ProgMaxText+1)}},
		{{Speaker: "x", File: "../../etc/passwd"}},
		make([]proto.ProgItem, proto.ProgMaxItems+1),
	} {
		if r := progCall(t, a, sec, proto.CmdProgSet, proto.ProgArgs{Items: bad}); r == nil || r.Code != proto.ErrBadRequest {
			t.Fatalf("bad programme accepted: %+v", r)
		}
	}

	// Only the holder moves to a speaker.
	if r := progCall(t, a, sec, proto.CmdPresSpeaker, proto.SpeakerArgs{Index: 1}); r == nil || r.Code != proto.ErrNotAllowed {
		t.Fatalf("secretariat moved the speaker: %+v", r)
	}
	if r := progCall(t, a, op, proto.CmdPresSpeaker, proto.SpeakerArgs{Index: 7}); r == nil || r.Code != proto.ErrBadRequest {
		t.Fatalf("talk 8 of 3: %+v", r)
	}
	if r := progCall(t, a, op, proto.CmdPresSpeaker, proto.SpeakerArgs{Index: 1}); r == nil || r.T != proto.TOK {
		t.Fatalf("speaker: %+v", r)
	}
	if s := a.State().Speaker; s == nil || s.Index != 1 || s.Speaker != "Γιώργος Κ." || s.Minutes != 20 || s.At == 0 {
		t.Fatalf("speaker now: %+v", s)
	}

	// A new start on the same folder finds the programme and the speaker.
	store, _ := files.New(root)
	b := New("t2", "test", store, pres.NewManager(), quietUI{})
	defer b.Close()
	if p := b.progRows(); len(p.Items) != 3 || p.Current != 1 || p.Items[0].Speaker != "Μαρία Π." {
		t.Fatalf("after a restart: %+v", p)
	}
	// The programme file is not one of the presenter's files.
	for _, e := range l {
		if strings.Contains(e.Path, "programme") {
			t.Fatalf("listed: %s", e.Path)
		}
	}
	// Changing the programme so the talk now is another one clears it.
	got = rowsOf(t, progCall(t, a, sec, proto.CmdProgSet, proto.ProgArgs{Items: items[:1]}))
	if got.Current != -1 || a.State().Speaker != nil {
		t.Fatalf("talk now after the edit: %+v", got)
	}
}

// TestProgWriteLimit: one Controller cannot write the programme over and
// over; a big file in the folder is not read at start.
func TestProgWriteLimit(t *testing.T) {
	a, op, _ := newTestAgent(t, quietUI{}, nil)
	args, _ := json.Marshal(proto.ProgArgs{Items: []proto.ProgItem{{Speaker: "A"}}})
	m := proto.Msg{V: 1, T: proto.TCmd, ID: "p", Cmd: proto.CmdProgSet, Args: args}
	if r := a.handle(op, op.conn, m); r == nil || r.T != proto.TOK {
		t.Fatalf("first: %+v", r)
	}
	if r := a.handle(op, op.conn, m); r == nil || r.Code != proto.ErrBusy {
		t.Fatalf("second at once: %+v", r)
	}
	big := make([]byte, progMaxFile+1)
	os.WriteFile(a.progPath(), big, 0o600)
	store, _ := files.New(a.store.Root())
	b := New("t2", "test", store, pres.NewManager(), quietUI{})
	defer b.Close()
	if p := b.progRows(); len(p.Items) != 0 {
		t.Fatalf("a %d-byte programme was read", len(big))
	}
}

func TestFindFile(t *testing.T) {
	l := []proto.Entry{
		{Path: "a/talk.pptx", MTime: 1, Newer: "a/talk (2).pptx"},
		{Path: "a/talk (2).pptx", MTime: 2, Latest: true},
		{Path: "b/other.pdf", MTime: 5},
		{Path: "c/other.pdf", MTime: 9},
		{Path: "d", Dir: true},
	}
	for name, want := range map[string]string{
		"a/talk.pptx": "a/talk (2).pptx", "TALK.pptx": "a/talk (2).pptx",
		"other.pdf": "c/other.pdf", "b/other.pdf": "b/other.pdf", "d": "", "none.pdf": "", "../x": "",
	} {
		if got := findFile(name, l); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestProgClear: an empty programme and ClearProgramme leave no file with
// speaker names in the folder (Proposal 14).
func TestProgClear(t *testing.T) {
	a, op, _ := newTestAgent(t, quietUI{}, nil)
	item := proto.ProgItem{Time: "10:00", Speaker: "Μαρία Π.", Title: "Άνοιγμα", Minutes: 10}
	rowsOf(t, progCall(t, a, op, "prog.set", proto.ProgArgs{Items: []proto.ProgItem{item}}))
	if _, err := os.Stat(a.progPath()); err != nil {
		t.Fatalf("programme not kept: %v", err)
	}
	if !a.HasProgramme() {
		t.Fatal("HasProgramme is false with one talk")
	}
	if got := rowsOf(t, progCall(t, a, op, "prog.set", proto.ProgArgs{Items: nil})); len(got.Items) != 0 {
		t.Fatalf("items after clear: %d", len(got.Items))
	}
	if _, err := os.Stat(a.progPath()); !os.IsNotExist(err) {
		t.Fatalf("empty programme left a file: %v", err)
	}
	rowsOf(t, progCall(t, a, op, "prog.set", proto.ProgArgs{Items: []proto.ProgItem{item}}))
	if err := a.ClearProgramme(); err != nil {
		t.Fatal(err)
	}
	if a.HasProgramme() {
		t.Fatal("HasProgramme after ClearProgramme")
	}
	if _, err := os.Stat(a.progPath()); !os.IsNotExist(err) {
		t.Fatalf("ClearProgramme left a file: %v", err)
	}
}
