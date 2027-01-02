package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/koulaxizis/waymark/app/internal/check"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
)

// The event programme (11), the readiness of its files (Β5) and the
// automatic check of every presentation that arrives (12), all of 0.3b.
//
// The programme lives in the Agent folder (.waymark/programme.json), so it
// travels with the files and needs no account or server. Check results stay
// in memory, keyed by the file's size and time, and are made again after a
// restart.

const progFile = "programme.json"

// checkMark is what the automatic check found for one version of a file.
type checkMark struct {
	mtime, size int64
	level       string
}

type progState struct {
	items     []proto.ProgItem
	current   int
	rev       int64
	speakerAt int64
	ready     *proto.Ready
	readyAt   time.Time
	every     time.Duration // how long a count is reused, ReadyEvery
}

// ReadyEvery is how long a readiness count is reused before the folder is
// read again.
const ReadyEvery = 5 * time.Second

func (a *Agent) progPath() string {
	return filepath.Join(a.store.Root(), files.InternalDir, progFile)
}

// progMaxFile bounds the programme file read at start: anyone can copy
// files into the folder.
const progMaxFile = 4 << 20

// ProgEvery is how often one Controller may write the programme.
const ProgEvery = time.Second

// loadProg reads the programme kept in the folder, if any.
func (a *Agent) loadProg() {
	if fi, err := os.Stat(a.progPath()); err != nil || fi.Size() > progMaxFile {
		return
	}
	b, err := os.ReadFile(a.progPath())
	if err != nil {
		return
	}
	var saved struct {
		proto.ProgArgs
		Current int   `json:"current"`
		Rev     int64 `json:"rev"`
	}
	if json.Unmarshal(b, &saved) != nil {
		return
	}
	items, ok := cleanProg(saved.Items)
	if !ok {
		return
	}
	a.mu.Lock()
	a.prog.items, a.prog.current, a.prog.rev = items, -1, saved.Rev
	if saved.Current >= 0 && saved.Current < len(items) {
		a.prog.current = saved.Current
	}
	a.mu.Unlock()
}

// saveProg writes the programme next to the files; mu must not be held.
func (a *Agent) saveProg() error {
	a.mu.Lock()
	v := struct {
		Items   []proto.ProgItem `json:"items"`
		Current int              `json:"current"`
		Rev     int64            `json:"rev"`
	}{a.prog.items, a.prog.current, a.prog.rev}
	a.mu.Unlock()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	p := a.progPath()
	if len(v.Items) == 0 {
		// An empty programme leaves nothing behind: speaker names are
		// personal data (Proposal 14).
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// HasProgramme says whether a programme is kept, for the question when the
// app closes.
func (a *Agent) HasProgramme() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.prog.items) > 0
}

// ClearProgramme forgets the programme and deletes its file from the
// folder (Proposal 14). Controllers see an empty programme.
func (a *Agent) ClearProgramme() error {
	a.mu.Lock()
	a.prog.items, a.prog.current, a.prog.rev = nil, -1, time.Now().UnixMilli()
	a.mu.Unlock()
	if err := a.saveProg(); err != nil {
		return err
	}
	a.ui.Log("the programme was deleted on this computer")
	a.progChanged(nil)
	return nil
}

// cleanProg trims and checks a programme sent by a Controller.
func cleanProg(in []proto.ProgItem) ([]proto.ProgItem, bool) {
	if len(in) > proto.ProgMaxItems {
		return nil, false
	}
	out := make([]proto.ProgItem, 0, len(in))
	for _, it := range in {
		var ok1, ok2, ok3, ok4 bool
		it.Speaker, ok1 = cleanLine(it.Speaker)
		it.Title, ok2 = cleanLine(it.Title)
		it.File, ok3 = cleanLine(it.File)
		it.Time, ok4 = cleanLine(it.Time)
		if !ok1 || !ok2 || !ok3 || !ok4 || it.Minutes < 0 || it.Minutes > 600 {
			return nil, false
		}
		if it.Time != "" && !validTime(it.Time) {
			return nil, false
		}
		if it.File != "" {
			if _, err := files.Clean(it.File); err != nil {
				return nil, false
			}
		}
		if it.Speaker == "" && it.Title == "" && it.File == "" {
			continue // an empty row
		}
		out = append(out, it)
	}
	return out, true
}

// cleanLine trims one field: valid text, no control characters, at most
// ProgMaxText characters.
func cleanLine(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > proto.ProgMaxText {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			return "", false
		}
	}
	return s, true
}

// validTime accepts "H:MM" and "HH:MM" on the 24-hour clock.
func validTime(s string) bool {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) < 1 || len(h) > 2 || len(m) != 2 {
		return false
	}
	n := func(d string) int {
		v := 0
		for _, c := range d {
			if c < '0' || c > '9' {
				return -1
			}
			v = v*10 + int(c-'0')
		}
		return v
	}
	return n(h) >= 0 && n(h) < 24 && n(m) >= 0 && n(m) < 60
}

// ---- Automatic check (12) ----

// queueCheck asks the checker to look at a file soon.
func (a *Agent) queueCheck(rel string) {
	if !proto.OpenableExt[strings.ToLower(path.Ext(rel))] {
		return
	}
	a.mu.Lock()
	if a.queued[rel] {
		a.mu.Unlock()
		return
	}
	a.queued[rel] = true
	a.mu.Unlock()
	select {
	case a.checkQ <- rel:
	default: // a full queue: the readiness view asks again later
		a.mu.Lock()
		delete(a.queued, rel)
		a.mu.Unlock()
	}
}

func (a *Agent) checkWorker() {
	for {
		select {
		case <-a.quit:
			return
		case rel := <-a.checkQ:
			a.autoCheck(rel)
			a.mu.Lock()
			delete(a.queued, rel)
			a.mu.Unlock()
		}
	}
}

// autoCheck checks one file unless this version was checked already.
func (a *Agent) autoCheck(rel string) {
	abs, err := a.store.OpenPath(rel)
	if err != nil {
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		return
	}
	if a.markOf(rel, fi) != "" {
		return
	}
	select {
	case a.checking <- struct{}{}:
	case <-a.quit:
		return
	}
	res, err := check.Run(abs, rel, a.checkEnv())
	<-a.checking
	if err != nil {
		return // a type the check does not read, or the file went away
	}
	a.remember(rel, fi, res)
}

// remember keeps a check result and tells everyone what it found.
func (a *Agent) remember(rel string, fi os.FileInfo, res proto.Check) {
	level := proto.CheckOK
	for _, it := range res.Items {
		switch {
		case it.Level == proto.CheckBad:
			level = proto.CheckBad
		case it.Level == proto.CheckWarn && level != proto.CheckBad:
			level = proto.CheckWarn
		}
	}
	a.mu.Lock()
	a.checks[rel] = checkMark{mtime: fi.ModTime().UnixNano(), size: fi.Size(), level: level}
	a.prog.readyAt = time.Time{}
	a.mu.Unlock()
	ev := proto.Event{Kind: "file.checked", Path: rel, Level: level}
	a.ui.Event(ev)
	a.broadcast(proto.Msg{V: proto.Version, T: proto.TEvent, Data: mustJSON(ev)})
	a.changed()
}

// markOf is the check level of this version of rel, "" if not checked.
func (a *Agent) markOf(rel string, fi os.FileInfo) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	m, ok := a.checks[rel]
	if !ok || m.mtime != fi.ModTime().UnixNano() || m.size != fi.Size() {
		return ""
	}
	return m.level
}

// markEntries fills Check on a file list.
func (a *Agent) markEntries(l []proto.Entry) {
	for i := range l {
		if l[i].Dir {
			continue
		}
		abs, err := a.store.Path(l[i].Path)
		if err != nil {
			continue
		}
		if fi, err := os.Stat(abs); err == nil {
			l[i].Check = a.markOf(l[i].Path, fi)
		}
	}
}

// ---- Programme and readiness (11, Β5) ----

// findFile is the file in the folder a programme row stands for: the path
// as written, else a file of that name anywhere; the newest version wins.
func findFile(name string, l []proto.Entry) string {
	rel, err := files.Clean(name)
	if err != nil {
		return ""
	}
	var byName []proto.Entry
	for _, e := range l {
		if e.Dir {
			continue
		}
		if strings.EqualFold(e.Path, rel) {
			if e.Newer != "" {
				return e.Newer
			}
			return e.Path
		}
		if strings.EqualFold(path.Base(e.Path), path.Base(rel)) {
			byName = append(byName, e)
		}
	}
	best := ""
	var at int64
	for _, e := range byName {
		if e.Newer != "" {
			return e.Newer
		}
		if best == "" || e.Latest || e.MTime > at {
			best, at = e.Path, e.MTime
		}
	}
	return best
}

// progRows is the programme with the readiness of each file; files found
// but not checked yet are queued.
func (a *Agent) progRows() proto.Prog {
	a.mu.Lock()
	items := append([]proto.ProgItem(nil), a.prog.items...)
	cur, rev := a.prog.current, a.prog.rev
	a.mu.Unlock()
	p := proto.Prog{Items: make([]proto.ProgRow, len(items)), Current: cur, Rev: rev}
	if len(items) == 0 {
		return p
	}
	l, _ := a.store.List()
	for i, it := range items {
		r := proto.ProgRow{ProgItem: it, Ready: proto.ReadyNoFile}
		if it.File != "" {
			r.Ready = proto.ReadyMissing
			if f := findFile(it.File, l); f != "" {
				r.Found = f
				r.Ready = proto.ReadyChecking
				if abs, err := a.store.Path(f); err == nil {
					if fi, err := os.Stat(abs); err == nil {
						if lv := a.markOf(f, fi); lv != "" {
							r.Ready = lv
						} else {
							a.queueCheck(f)
						}
					}
				}
			}
		}
		p.Items[i] = r
	}
	return p
}

func countReady(p proto.Prog) *proto.Ready {
	if len(p.Items) == 0 {
		return nil
	}
	r := &proto.Ready{Total: len(p.Items)}
	for _, it := range p.Items {
		switch it.Ready {
		case proto.CheckOK:
			r.OK++
		case proto.CheckWarn:
			r.Warn++
		case proto.CheckBad:
			r.Bad++
		case proto.ReadyChecking:
			r.Waiting++
		default:
			r.Missing++
		}
	}
	return r
}

// readySummary is the readiness count for the state, read again from the
// folder at most every ReadyEvery.
func (a *Agent) readySummary() *proto.Ready {
	a.mu.Lock()
	if len(a.prog.items) == 0 {
		a.mu.Unlock()
		return nil
	}
	if time.Since(a.prog.readyAt) < a.prog.every && a.prog.ready != nil {
		r := *a.prog.ready
		a.mu.Unlock()
		return &r
	}
	a.mu.Unlock()
	r := countReady(a.progRows())
	a.mu.Lock()
	a.prog.ready, a.prog.readyAt = r, time.Now()
	a.mu.Unlock()
	if r == nil {
		return nil
	}
	c := *r
	return &c
}

// speakerNow is the talk going on, for the state; mu is held.
func (a *Agent) speakerNow() *proto.Speaker {
	i := a.prog.current
	if i < 0 || i >= len(a.prog.items) {
		return nil
	}
	it := a.prog.items[i]
	return &proto.Speaker{Index: i, Speaker: it.Speaker, Title: it.Title, Minutes: it.Minutes, At: a.prog.speakerAt}
}

// progChanged drops the cached count and tells every Controller.
func (a *Agent) progChanged(by *proto.Peer) {
	a.mu.Lock()
	a.prog.readyAt = time.Time{}
	rev := a.prog.rev
	a.mu.Unlock()
	ev := proto.Event{Kind: "prog", By: by, At: rev}
	a.ui.Event(ev)
	a.broadcast(proto.Msg{V: proto.Version, T: proto.TEvent, Data: mustJSON(ev)})
	a.changed()
}

func (a *Agent) progSet(p *peer, m proto.Msg) *proto.Msg {
	var args proto.ProgArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return fail(m, proto.ErrBadRequest, err.Error())
	}
	a.mu.Lock()
	if time.Since(p.progAt) < ProgEvery {
		a.mu.Unlock()
		return fail(m, proto.ErrBusy, "the programme was just saved; try again in a moment")
	}
	p.progAt = time.Now()
	a.mu.Unlock()
	items, good := cleanProg(args.Items)
	if !good {
		return fail(m, proto.ErrBadRequest, "a programme has at most 300 talks; times are HH:MM, minutes 0 to 600, text up to 200 characters")
	}
	a.mu.Lock()
	old := a.prog.items
	cur := a.prog.current
	if cur >= len(items) || cur >= 0 && (cur >= len(old) || old[cur].Speaker != items[cur].Speaker) {
		cur = -1 // the talk going on is not the same one any more
	}
	a.prog.items, a.prog.current, a.prog.rev = items, cur, time.Now().UnixMilli()
	a.mu.Unlock()
	if err := a.saveProg(); err != nil {
		return fail(m, proto.ErrIO, "could not keep the programme in the folder: "+err.Error())
	}
	a.ui.Log("%s changed the programme (%d talks)", p.info.Name, len(items))
	a.progChanged(&p.info)
	return ok(m, a.progRows())
}

// speakerGo moves to a talk and opens its file, if it has one in the folder.
func (a *Agent) speakerGo(p *peer, m proto.Msg) error {
	var args proto.SpeakerArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return err
	}
	rows := a.progRows()
	if args.Index < 0 || args.Index >= len(rows.Items) {
		return pres.Errf(proto.ErrBadRequest, fmt.Sprintf("there is no talk %d in the programme", args.Index+1))
	}
	row := rows.Items[args.Index]
	if row.Found != "" {
		abs, err := a.store.OpenPath(row.Found)
		if err != nil {
			return err
		}
		if err := a.pres.Open(abs, ""); err != nil {
			return err
		}
		a.store.SetOpen(row.Found)
		go a.hashOpen(row.Found)
	}
	a.mu.Lock()
	a.prog.current, a.prog.speakerAt = args.Index, time.Now().UnixMilli()
	a.mu.Unlock()
	a.saveProg()
	a.ui.Log("%s moved to talk %d: %s", p.info.Name, args.Index+1, row.Speaker)
	a.progChanged(&p.info)
	return nil
}
