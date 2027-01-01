// Package camera is nina-camera-plugin: the device's camera for Nina, allowed by the person in its settings.
//
// Nina never sees a picture. A still is taken with the device's front camera (Nina Pocket's, the same one its motion
// watch uses), sent to a Gemini model that tells the scene in words (how many people, the place, what happens: never a
// face, never who), and only those words reach her. A still is kept only where it is meant to be:
//
//   - camera_scene: the words alone; the still is removed at once.
//   - camera_photo: a photo for her album (friends, visitors, ...), taken only when the person pictured has said yes:
//     a deed her rules admit first (ontology.yaml), never one she takes by herself. A visitor's is named as their
//     signed form is (visitor_form_<name>_<date>).
//   - security mode (its setting, or camera_security from a routine: everybody has left): when the motion watch sees
//     someone come, a still is kept in the album "security" (at most one every few minutes, and one that tells the
//     same scene as the last is not kept), and her world is told what the camera saw.
package camera

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// G is the plugin: its settings, the security watch's state.
type G struct {
	H        Host
	Gemini   string // Gemini's REST ("": Google's; tests: a fake's)
	Photos   string // Google Photos' Library API ("": Google's; tests: a fake's)
	allowed  bool   // the person turned the camera on in its settings
	security bool   // security mode on
	every    time.Duration
	model    string // its setting: a model tried before hers ("" none)
	shown    string // the photo on her camera card ("" none)
	myAlbum  string // its setting: her album's name, here and in Google Photos ("Nina Photos")
	photoAt  time.Time
	lastFile string // the last camera_photo's, and when

	lastLook  time.Time // the motion watch last asked
	handled   int64     // the motion watch's change already looked at (unix ms)
	keptAt    time.Time // the last security still kept
	keptScene string    // and what it showed
}

const (
	maxAlbum  = 300 // stills in the index at most; the oldest security stills go first
	sceneFile = "scene.jpg"
	newFile   = "security-new.jpg"
)

// New is the plugin, its settings read (NINA_PLUGIN_CONFIG: camera, security, security_every, model).
func New(h Host) *G {
	g := &G{H: h, every: 10 * time.Minute, myAlbum: "Nina Photos"}
	if c := h.Env("NINA_PLUGIN_CONFIG"); c != "" && c != "null" {
		d := doc{h, []byte(c)}
		g.allowed = yes(d.s("camera"))
		g.security = yes(d.s("security"))
		if m, err := strconv.Atoi(strings.TrimSpace(d.s("security_every"))); err == nil && m >= 1 {
			g.every = time.Duration(m) * time.Minute
		}
		if m := strings.TrimSpace(d.s("model")); m != "" {
			g.model = m
		}
		if a := oneLine(d.s("album")); a != "" && fileWord(a) != "" {
			g.myAlbum = a
		}
	}
	if n, _ := h.DataGet("security", valBuf[:]); n > 0 { // set by a routine since (camera_security): kept over a restart
		g.security = string(valBuf[:n]) == "on"
	}
	return g
}

func yes(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "on" || s == "true" || s == "yes" || s == "1"
}

// Start: its health told (the camera allowed or not).
func (g *G) Start() error {
	if !g.allowed {
		g.health("unset", "the camera is off", "turn it on in the camera plugin's settings")
	} else {
		g.health("well", "", "")
	}
	return nil
}

func (g *G) health(link, why, fix string) {
	g.H.Tell("plugin_health", obj("link", link, "why", why, "fix", fix))
}

// Tick: in security mode, the motion watch looked at every 2 s.
func (g *G) Tick(now time.Time) {
	if !g.allowed || !g.security || now.Sub(g.lastLook) < 2*time.Second {
		return
	}
	g.lastLook = now
	b, err := g.query("camera")
	if err != nil {
		return
	}
	d := doc{g.H, b}
	if d.s("present") != "true" {
		return
	}
	changed := d.i("changed_at")
	if changed <= g.handled { // the same arrival
		return
	}
	at, _ := g.clock()
	if !g.keptAt.IsZero() && at.Sub(g.keptAt) < g.every {
		return // one still every few minutes at most: the arrival is not looked at again
	}
	g.handled = changed
	g.securityShot(at)
}

// securityShot: a still of who came; kept unless it shows the scene the last one showed (within the hour).
func (g *G) securityShot(at time.Time) {
	if _, err := g.query("camera shot " + newFile); err != nil {
		g.H.Log("security: no still: " + err.Error())
		return
	}
	scene, err := g.describe(newFile, 0)
	if err != nil {
		g.H.Log("security: " + err.Error())
		scene = "" // kept all the same: what it shows is not known
	}
	if scene != "" && same(scene, g.keptScene) && at.Sub(g.keptAt) < time.Hour {
		g.query("camera drop " + newFile)
		return
	}
	name := "security__" + at.Format("2006-01-02_150405") + ".jpg"
	if _, err := g.query("camera keep " + newFile + " " + name); err != nil {
		g.H.Log("security: not kept: " + err.Error())
		return
	}
	g.keptAt, g.keptScene = at, scene
	g.index(name, "security", at, scene)
	line := "The camera saw someone come at " + at.Format("15:04") + " (security mode)"
	if scene != "" {
		line += ": " + oneLine(scene)
	}
	g.H.Tell("observe", obj("key", "camera.security", "line", line))
	g.H.Tell("plugin_event", obj("kind", "camera_security", "data=", string(obj("file", name, "at", at.Format(time.RFC3339), "scene", scene))))
}

// same: two scenes told alike (their words, case and punctuation aside).
func same(a, b string) bool { return a != "" && words(a) == words(b) }

func words(s string) string {
	var b strings.Builder
	sp := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if sp && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			sp = false
		} else {
			sp = true
		}
	}
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Tool: her tasks' tools.
func (g *G) Tool(name string, args []byte) (string, error) {
	d := doc{g.H, args}
	var s string
	var err error
	switch name {
	case "camera_scene":
		s, err = g.scene()
	case "camera_photo":
		s, err = g.photo(d.s("album"), d.s("name"), d.s("again") == "true")
	case "camera_security":
		s, err = g.setSecurity(d.s("mode"))
	case "camera_album":
		s, err = g.album(d.s("album"))
	case "camera_forget":
		s, err = g.forget(d.s("file"))
	default:
		return "", errors.New("no tool " + name)
	}
	if err != nil {
		g.H.Log(name + ": " + err.Error())
		return "", errors.New(name + ": " + err.Error())
	}
	return s, nil
}

var errOff = errors.New("the camera is off: the person turns it on in the camera plugin's settings")

// scene: what the camera sees now, in words; the still removed at once.
func (g *G) scene() (string, error) {
	if !g.allowed {
		return "", errOff
	}
	if _, err := g.query("camera shot " + sceneFile); err != nil {
		return "", err
	}
	s, err := g.describe(sceneFile, voiceWait)
	g.query("camera drop " + sceneFile)
	if err != nil {
		return "", err
	}
	return "What the camera sees now (no picture kept): " + oneLine(s), nil
}

// photo: a photo kept in her album (the user, 2027-01-01: "Nina Photos", or "visitors" for a visitor's form; its name
// given: a visitor's form's; else the time), with its Dublin Core record beside it (dcRecord): no model asked, no words
// of what it shows ("no description needed, just use the standard DCMI format"). Her rules have admitted it: the person
// pictured said yes. again: the person asked for another one; without it a second call for the same album within
// repeatWithin takes none (one ask, one photo).
func (g *G) photo(album, name string, again bool) (string, error) {
	if !g.allowed {
		return "", errOff
	}
	title := oneLine(album) // the album as named: hers (its setting) unless another is named (a visitor's: the visitor form's)
	if fileWord(title) == "" || strings.EqualFold(title, "album") {
		title = g.myAlbum
	}
	album = fileWord(title)
	at, _ := g.clock()
	if !again && g.lastFile != "" && strings.HasPrefix(g.lastFile, album+"__") && at.Sub(g.photoAt) >= 0 && at.Sub(g.photoAt) < repeatWithin {
		return "A photo was taken just now (" + g.lastFile + "), it is on your camera card: no other taken. If the person asks for another, call camera_photo with again: true", nil
	}
	base := fileWord(name)
	if base == "" {
		base = at.Format("2006-01-02_150405")
	}
	file := album + "__" + base + ".jpg"
	if len(file) > 64 {
		file = album + "__" + at.Format("2006-01-02_150405") + ".jpg"
	}
	if _, err := g.query("camera shot " + file); err != nil {
		return "", err
	}
	if err := g.H.DataSet(file+dcExt, dcRecord(file, title, at)); err != nil {
		g.H.Log("camera_photo: its record not kept: " + err.Error())
	}
	shown := g.show(file)
	g.index(file, title, at, "")
	g.photoAt, g.lastFile = at, file
	g.H.Tell("plugin_event", obj("kind", "camera_photo", "data=", string(obj("file", file, "album", title)))) // her panel streams data's fields
	s := "The photo is taken and kept in your album \"" + title + "\" as " + file
	if shown {
		s += "; it is on your camera card now, where the person can delete it or upload it to Google Photos"
	}
	return s + ". One photo is taken: call camera_photo again only if the person asks for another (again: true)", nil
}

// setSecurity: security mode on or off (a routine's: everybody has left the office).
func (g *G) setSecurity(mode string) (string, error) {
	on := yes(mode)
	if !on && strings.ToLower(strings.TrimSpace(mode)) != "off" && mode != "false" {
		return "", errors.New("mode is on or off")
	}
	if on && !g.allowed {
		return "", errOff
	}
	g.security = on
	v := "off"
	if on {
		v = "on"
	}
	if err := g.H.DataSet("security", []byte(v)); err != nil {
		return "", err
	}
	if on {
		at, _ := g.clock()
		g.handled = at.UnixMilli() // who is there as it is switched on is not an arrival
		return "Security mode is on: when the camera sees someone come, a picture goes to the album \"security\" and you are told what it shows", nil
	}
	return "Security mode is off", nil
}

// album: the stills kept, newest first, with what each shows (never a picture to her).
func (g *G) album(which string) (string, error) {
	which = fileWord(which)
	lines := g.entries()
	var b strings.Builder
	k := 0
	for i := len(lines) - 1; i >= 0 && k < 30; i-- {
		f := strings.SplitN(lines[i], "\t", 4)
		if len(f) < 4 || which != "" && fileWord(f[1]) != which {
			continue
		}
		b.WriteString(f[2] + " " + f[1] + ": " + f[0])
		if f[3] != "" {
			b.WriteString(" (" + f[3] + ")")
		}
		b.WriteByte('\n')
		k++
	}
	if k == 0 {
		return "No photo kept yet", nil
	}
	return b.String(), nil
}

// show: the photo just taken on her camera card (host camera show: her household's screens, never her log); false
// where her screens show none.
func (g *G) show(file string) bool {
	if _, err := g.query("camera show " + file); err != nil {
		g.H.Log("camera_photo: not on her card: " + err.Error())
		return false
	}
	g.shown = file
	return true
}

// forget: a photo deleted, the file and its line in her album (a person's "delete my photo": her rules admit it).
func (g *G) forget(file string) (string, error) {
	file = strings.TrimSpace(file)
	lines := g.entries()
	for i, l := range lines {
		if f, _, _ := strings.Cut(l, "\t"); f == file {
			if _, err := g.query("camera drop " + file); err != nil {
				return "", err
			}
			g.query("camera drop " + file + dcExt)
			if g.shown == file {
				g.query("camera show")
				g.shown = ""
			}
			lines = append(lines[:i], lines[i+1:]...)
			if err := g.H.DataSet("album.idx", []byte(strings.Join(lines, "\n"))); err != nil {
				return "", err
			}
			return "The photo " + file + " is deleted", nil
		}
	}
	return "", errors.New("no photo " + file + " in her album (camera_album lists them)")
}

// index: a kept still's line in album.idx (file, album, when, scene); past maxAlbum the oldest go, a security still's
// file with it.
func (g *G) index(file, album string, at time.Time, scene string) {
	lines := append(g.entries(), file+"\t"+album+"\t"+at.Format("2006-01-02 15:04")+"\t"+oneLine(strings.ReplaceAll(scene, "\t", " ")))
	for len(lines) > maxAlbum {
		drop := 0
		for i, l := range lines { // the oldest security still first; else the oldest of all
			if strings.HasPrefix(l, "security__") {
				drop = i
				break
			}
		}
		if f, _, ok := strings.Cut(lines[drop], "\t"); ok && strings.HasPrefix(f, "security__") {
			g.query("camera drop " + f)
			g.query("camera drop " + f + dcExt)
		}
		lines = append(lines[:drop], lines[drop+1:]...)
	}
	if err := g.H.DataSet("album.idx", []byte(strings.Join(lines, "\n"))); err != nil {
		g.H.Log("album: its index not written: " + err.Error())
	}
}

func (g *G) entries() []string {
	n, err := g.H.DataGet("album.idx", idxBuf[:])
	if err != nil || n == 0 {
		return nil
	}
	return strings.Split(string(idxBuf[:n]), "\n")
}

// prompt: what the model is asked of a still. Only words come back: no face, nothing of who.
const prompt = "You describe a camera picture for a home and office assistant that must never see or recognise people. " +
	"Answer in exactly two lines:\npeople: <how many people are visible, a number>\nscene: <one or two plain sentences: " +
	"the place, the light, what is happening, things that matter (a door open, a bag left, a light on)>.\n" +
	"Never describe faces, facial features, skin, hair, age, body, clothing that could identify someone, or guess " +
	"who anyone is. Say \"people: 0\" when nobody is visible."

// describe: a still's scene in words, from Gemini (her key: token gemini; the still as its body, never in this
// module). Her tasks' models in order (token gemini models: gemini-4-hydrogen, then the Flash ones), its own setting's
// first; one that refuses (busy, gone, no words) and the next is asked.
// describe: the still in words, tried on one model after another. within: the whole call's time (her voice waits
// for it: each model at most half of it and perModel, none begun with under minLeft left: hydrogen took all ten
// seconds of the tablet's first photo, 2026-12-31); 0: no bound (security mode's).
func (g *G) describe(file string, within time.Duration) (string, error) {
	n, err := g.H.Token("gemini", valBuf[:])
	if err != nil {
		return "", err
	}
	key := string(valBuf[:n])
	var models []string
	if g.model != "" {
		models = append(models, g.model)
	}
	if n, err := g.H.Token("gemini models", valBuf[:]); err == nil {
		for _, m := range strings.Split(string(valBuf[:n]), ",") {
			if m = strings.TrimSpace(m); m != "" && m != g.model {
				models = append(models, m)
			}
		}
	}
	if len(models) == 0 {
		models = []string{"gemini-3.5-flash"}
	}
	var last error
	start, _ := g.clock()
	for _, m := range models {
		each := perModel
		if within > 0 {
			now, _ := g.clock()
			left := within - now.Sub(start)
			if left < minLeft {
				g.H.Log("gemini: no time left for " + m + " (her voice waits)")
				break
			}
			each = min(each, left, within/2) // never all of it: the next model has its turn
		}
		s, err := g.describeWith(m, key, file, each)
		if err == nil {
			return s, nil
		}
		g.H.Log("gemini " + m + ": " + err.Error() + ": the next")
		last = err
	}
	if last == nil {
		last = errors.New("gemini: no model had the time")
	}
	return "", last
}

const (
	perModel = 15 * time.Second // a slow model must not take the call's whole time from the next
	minLeft  = 3 * time.Second
	// voiceWait: what her voice waits for words at most (camera_scene, camera_photo: called in her turn, she is
	// silent meanwhile); the still itself takes a second or two besides
	voiceWait = 10 * time.Second
)

func (g *G) describeWith(model, key, file string, each time.Duration) (string, error) {
	base := g.Gemini
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	body := `{"contents":[{"parts":[{"text":` + string(q(nil, prompt)) + `},{"inline_data":{"mime_type":"image/jpeg","data":"{{file}}"}}]}],` +
		`"generationConfig":{"temperature":0.2,"maxOutputTokens":300}}`
	status, b, err := g.get([]string{
		"POST " + base + "/v1beta/models/" + model + ":generateContent",
		"x-goog-api-key: " + key,
		"Content-Type: application/json",
		"Nina-Body-File: " + file,
		"Nina-Timeout: " + strconv.Itoa(max(1, int(each/time.Second))), // each model its share
	}, []byte(body))
	if err != nil {
		return "", errors.New("gemini: " + err.Error())
	}
	d := doc{g.H, b}
	if status != 200 {
		return "", errors.New("gemini: " + strconv.Itoa(status) + " " + d.s("error.message"))
	}
	s := strings.TrimSpace(d.s("candidates.0.content.parts.0.text"))
	if s == "" {
		return "", errors.New("gemini: no words for the picture (" + d.s("candidates.0.finishReason") + d.s("promptFeedback.blockReason") + ")")
	}
	return s, nil
}

// fileWord: a word of a file name: letters and digits (other scripts' letters as plain Latin), a dash kept, each run
// of anything else one "_", at most 40.
func fileWord(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.TrimSpace(s) {
		if r == '-' && b.Len() > 0 && !gap { // a date's dashes kept: visitor_form_Ada_2026-12-31
			b.WriteRune(r)
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}
			if r < 128 {
				b.WriteRune(r)
			} else {
				b.WriteRune(ascii(r))
			}
			gap = false
		} else {
			gap = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "_-")
}

// ascii: a letter as her data folder's names allow (ASCII only): its plain Latin letter where it has one, else x.
func ascii(r rune) rune {
	const from, to = "ăâîșşțţáàäéèëíìïóòöőúùüűçñ", "aaissttaaaeeeiiiooooouuuucn"
	fr, tr := []rune(from), []rune(to)
	l := unicode.ToLower(r)
	for i, c := range fr {
		if c == l {
			if unicode.IsUpper(r) {
				return unicode.ToUpper(tr[i])
			}
			return tr[i]
		}
	}
	return 'x'
}

// UI: her camera card's calls (plugin_call): its state (/ui/card), its Delete and Upload (/ui/delete, /ui/upload
// {"file"}); its album's list (/ui/album).
func (g *G) UI(method, path string, body []byte) (int, []byte) {
	switch path {
	case "/ui/album":
		s, _ := g.album("")
		return 200, obj("album", s)
	case "/ui/card":
		return 200, g.card("", "")
	case "/ui/delete", "/ui/upload":
		return g.cardChoice(path, body)
	}
	return 404, obj("error", "no such page")
}
