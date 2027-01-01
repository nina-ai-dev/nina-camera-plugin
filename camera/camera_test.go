package camera

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fake is Nina as the module sees her: a camera whose stills are named files, Gemini answering by a function, JSON
// by path, its data folder a map, her clock set by the test.
type fake struct {
	t        *testing.T
	files    map[string]string
	present  bool
	changed  int64
	shots    int
	scene    func() string  // what "Gemini" says of the next still
	refuse   map[string]int // a model's refusal (its status)
	asked    []string       // each Gemini request's head
	told     []string
	shown    string        // on her camera card (camera show)
	slow     time.Duration // each Gemini call's time
	timeouts []string      // each Gemini call's Nina-Timeout
	env      map[string]string
	now      time.Time
	key      string
	// Google Photos
	gforbid  bool              // the Photos service not granted (403)
	galbums  map[string]string // title → id
	gitems   []string          // album id + " " + file name
	gbodies  []string          // each upload's body file
	gdesc    []string          // each new item's description
}

func newFake(t *testing.T, cfg string) *fake {
	return &fake{t: t, files: map[string]string{}, env: map[string]string{"NINA_PLUGIN_CONFIG": cfg}, key: "AIza-test",
		now: time.Date(2026, 12, 31, 10, 0, 0, 0, time.FixedZone("EET", 7200)), scene: func() string { return "people: 0\nscene: an empty room" }}
}

func (f *fake) HTTP(req, out []byte) (int, int, error) {
	head, body, _ := strings.Cut(string(req), "\n\n")
	if strings.Contains(strings.SplitN(head, "\n", 2)[0], "https://photos.test/") {
		return f.photos(head, body, out)
	}
	if !strings.Contains(head, "Nina-Body-File: ") || !strings.Contains(body, `"data":"{{file}}"`) || !strings.Contains(head, "x-goog-api-key: "+f.key) {
		f.t.Errorf("a Gemini request without its still or key: %q", head)
	}
	file, _, _ := strings.Cut(head[strings.Index(head, "Nina-Body-File: ")+16:], "\n")
	if _, ok := f.files[file]; !ok {
		return 0, 0, errors.New("its file " + file + ": none")
	}
	f.asked = append(f.asked, strings.SplitN(head, "\n", 2)[0])
	if i := strings.Index(head, "Nina-Timeout: "); i >= 0 {
		v, _, _ := strings.Cut(head[i+14:], "\n")
		f.timeouts = append(f.timeouts, v)
	}
	f.now = f.now.Add(f.slow)
	for m, st := range f.refuse {
		if strings.Contains(head, "/models/"+m+":") {
			return st, copy(out, `{"error":{"message":"busy"}}`), nil
		}
	}
	b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": f.scene()}}}}}})
	return 200, copy(out, b), nil
}

// photos: a fake Google Photos Library API (albums, uploads, mediaItems:batchCreate) on the token ya29-test.
func (f *fake) photos(head, body string, out []byte) (int, int, error) {
	if !strings.Contains(head, "Authorization: Bearer ya29-test") {
		return 401, copy(out, `{"error":{"message":"no token"}}`), nil
	}
	if f.gforbid {
		return 403, copy(out, `{"error":{"message":"Request had insufficient authentication scopes."}}`), nil
	}
	if f.galbums == nil {
		f.galbums = map[string]string{}
	}
	line := strings.SplitN(head, "\n", 2)[0]
	switch {
	case strings.HasPrefix(line, "GET https://photos.test/albums"):
		var l []any
		for t, id := range f.galbums {
			l = append(l, map[string]any{"id": id, "title": t})
		}
		b, _ := json.Marshal(map[string]any{"albums": l})
		return 200, copy(out, b), nil
	case line == "POST https://photos.test/albums":
		var v struct{ Album struct{ Title string } }
		json.Unmarshal([]byte(body), &v)
		id := "alb-" + v.Album.Title
		f.galbums[v.Album.Title] = id
		return 200, copy(out, `{"id":"`+id+`"}`), nil
	case line == "POST https://photos.test/uploads":
		i := strings.Index(head, "Nina-Body-File: ")
		if i < 0 || body != "" || !strings.Contains(head, "X-Goog-Upload-Protocol: raw") {
			f.t.Errorf("an upload without its file as the body: %q", head)
		}
		file, _, _ := strings.Cut(head[i+16:], "\n")
		if _, ok := f.files[file]; !ok {
			return 0, 0, errors.New("its file " + file + ": none")
		}
		f.gbodies = append(f.gbodies, file)
		return 200, copy(out, "upl-"+file), nil
	case line == "POST https://photos.test/mediaItems:batchCreate":
		var v struct {
			AlbumID       string
			NewMediaItems []struct {
				Description     string
				SimpleMediaItem struct{ UploadToken, FileName string }
			}
		}
		json.Unmarshal([]byte(body), &v)
		f.gdesc = append(f.gdesc, v.NewMediaItems[0].Description)
		it := v.NewMediaItems[0].SimpleMediaItem
		if it.UploadToken != "upl-"+it.FileName {
			f.t.Errorf("batchCreate with a wrong token: %q", body)
		}
		f.gitems = append(f.gitems, v.AlbumID+" "+it.FileName)
		return 200, copy(out, `{"newMediaItemResults":[{"status":{"message":"Success"}}]}`), nil
	}
	return 404, copy(out, `{"error":{"message":"no such call"}}`), nil
}

func (f *fake) JSON(d []byte, path string, out []byte) (int, error) {
	var v any
	if err := json.Unmarshal(d, &v); err != nil {
		return 0, err
	}
	for _, p := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[p]
		case []any:
			i, _ := strconv.Atoi(p)
			if i >= len(x) {
				return 0, errors.New("missing")
			}
			v = x[i]
		default:
			return 0, errors.New("missing")
		}
		if v == nil {
			return 0, errors.New("missing")
		}
	}
	if s, ok := v.(string); ok {
		return copy(out, s), nil
	}
	b, _ := json.Marshal(v)
	return copy(out, b), nil
}

func (f *fake) Token(spec string, out []byte) (int, error) {
	if spec == "gemini models" {
		return copy(out, "gemini-4-hydrogen,gemini-3.5-flash,gemini-3.8-flash"), nil
	}
	if spec == "google" || spec == "google renew" {
		return copy(out, "ya29-test"), nil
	}
	if spec != "gemini" {
		return 0, errors.New("no sign-in " + spec)
	}
	return copy(out, f.key), nil
}

func (f *fake) Query(qs string, out []byte) (int, error) {
	a := strings.Fields(qs)
	var b []byte
	switch {
	case qs == "camera":
		b, _ = json.Marshal(map[string]any{"here": true, "present": f.present, "changed_at": f.changed})
	case len(a) == 3 && a[1] == "shot":
		f.shots++
		f.files[a[2]] = "jpeg " + strconv.Itoa(f.shots)
		b = obj("file", a[2])
	case len(a) == 4 && a[1] == "keep":
		f.files[a[3]] = f.files[a[2]]
		delete(f.files, a[2])
		b = obj("file", a[3])
	case len(a) == 3 && a[1] == "show":
		f.shown = a[2]
		b = obj("shown", "/plugin-shown/camera.jpg")
	case len(a) == 2 && a[1] == "show":
		f.shown = ""
		b = obj("shown", "")
	case len(a) == 3 && a[1] == "drop":
		delete(f.files, a[2])
		b = obj("file", a[2])
	default:
		return 0, errors.New("no query " + qs)
	}
	return copy(out, b), nil
}

func (f *fake) DataGet(name string, out []byte) (int, error) { return copy(out, f.files[name]), nil }
func (f *fake) DataSet(name string, in []byte) error         { f.files[name] = string(in); return nil }
func (f *fake) Tell(action string, arg []byte) error {
	f.told = append(f.told, action+" "+string(arg))
	return nil
}
func (f *fake) Clock(out []byte) (int, error) {
	return copy(out, f.now.Format(time.RFC3339)+" Europe/Bucharest"), nil
}
func (f *fake) Log(string)          {}
func (f *fake) Env(k string) string { return f.env[k] }

func TestOffUntilAllowed(t *testing.T) {
	f := newFake(t, `{}`)
	g := New(f)
	g.Start()
	for _, tool := range []string{"camera_scene", "camera_photo"} {
		if _, err := g.Tool(tool, []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "settings") {
			t.Errorf("%s with the camera off: %v", tool, err)
		}
	}
	if f.shots != 0 || !strings.Contains(strings.Join(f.told, "\n"), `"link":"unset"`) {
		t.Fatalf("shots %d, told %v", f.shots, f.told)
	}
}

func TestSceneKeepsNothing(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	f.scene = func() string { return "people: 1\nscene: a person at a desk, the lamp on" }
	g := New(f)
	s, err := g.Tool("camera_scene", []byte(`{}`))
	if err != nil || !strings.Contains(s, "people: 1") || !strings.Contains(s, "no picture kept") {
		t.Fatalf("%q %v", s, err)
	}
	if len(f.files) != 0 {
		t.Fatalf("kept: %v", f.files)
	}
	if !strings.Contains(f.asked[0], "/v1beta/models/gemini-4-hydrogen:generateContent") {
		t.Fatalf("asked %v", f.asked)
	}
}

func TestPhotoInHerAlbum(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	s, err := g.Tool("camera_photo", []byte(`{"album": "visitors", "name": "visitor_form_Ada_Example_2026-12-31"}`))
	if err != nil || !strings.Contains(s, "visitors__visitor_form_Ada_Example_2026-12-31.jpg") {
		t.Fatalf("%q %v", s, err)
	}
	if _, ok := f.files["visitors__visitor_form_Ada_Example_2026-12-31.jpg"]; !ok {
		t.Fatalf("files %v", f.files)
	}
	s, _ = g.Tool("camera_photo", []byte(`{"album": "Friends!"}`))
	if !strings.Contains(s, "Friends__2026-12-31_100000.jpg") {
		t.Fatalf("by time: %q", s)
	}
	l, _ := g.Tool("camera_album", []byte(`{"album": "visitors"}`))
	if !strings.Contains(l, "visitors: visitors__visitor_form_Ada_Example_2026-12-31.jpg\n") || strings.Contains(l, "Friends") {
		t.Fatalf("album: %q", l)
	}
	if s, _ := g.Tool("camera_photo", []byte(`{"album": "../x", "name": "Ștefan Pop"}`)); !strings.Contains(s, "x__Stefan_Pop.jpg") {
		t.Fatalf("names: %q", s)
	}
}

func TestSecurityMode(t *testing.T) {
	f := newFake(t, `{"camera": "on", "security_every": "5"}`)
	g := New(f)
	if s, err := g.Tool("camera_security", []byte(`{"mode": "on"}`)); err != nil || !strings.Contains(s, "on") || f.files["security"] != "on" {
		t.Fatalf("%q %v", s, err)
	}
	tick := func(d time.Duration) { f.now = f.now.Add(d); g.Tick(f.now) }
	tick(3 * time.Second) // nobody
	if f.shots != 0 {
		t.Fatal("a still with nobody there")
	}
	f.present, f.changed = true, f.now.UnixMilli()+1000
	f.scene = func() string { return "people: 1\nscene: someone at the door" }
	tick(3 * time.Second)
	kept := func() (n int) {
		for k := range f.files {
			if strings.HasPrefix(k, "security__") {
				n++
			}
		}
		return
	}
	if f.shots != 1 || kept() != 1 || !strings.Contains(strings.Join(f.told, "\n"), "The camera saw someone come at 10:00 (security mode): people: 1 scene: someone at the door") {
		t.Fatalf("shots %d kept %d told %v", f.shots, kept(), f.told)
	}
	tick(3 * time.Second) // the same arrival
	f.changed += 60_000   // another, a minute later: within its 5 minutes
	tick(time.Minute)
	if f.shots != 1 {
		t.Fatalf("shots %d: more than one in 5 minutes", f.shots)
	}
	f.changed = f.now.UnixMilli() + 10*60_000 // a new arrival after 10 minutes, the same scene: not kept
	tick(10 * time.Minute)
	if f.shots != 2 || kept() != 1 || f.files[newFile] != "" {
		t.Fatalf("the same scene: shots %d kept %d", f.shots, kept())
	}
	f.scene = func() string { return "people: 2\nscene: two people, a bag on the table" }
	f.changed = f.now.UnixMilli() + 6*60_000
	tick(6 * time.Minute)
	if f.shots != 3 || kept() != 2 {
		t.Fatalf("a new scene: shots %d kept %d", f.shots, kept())
	}
	g.Tool("camera_security", []byte(`{"mode": "off"}`))
	f.changed = f.now.UnixMilli() + 20*60_000
	tick(20 * time.Minute)
	if f.shots != 3 || New(f).security {
		t.Fatal("security off: still watching")
	}
}

func TestAlbumBounded(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	for i := 0; i < maxAlbum+5; i++ {
		g.index("security__"+strconv.Itoa(i)+".jpg", "security", f.now, "")
		f.files["security__"+strconv.Itoa(i)+".jpg"] = "x"
	}
	if n := len(g.entries()); n != maxAlbum {
		t.Fatalf("%d entries", n)
	}
	if _, ok := f.files["security__0.jpg"]; ok {
		t.Fatal("the oldest still kept")
	}
}

func TestTheNextModelWhenOneRefuses(t *testing.T) {
	f := newFake(t, `{"camera": "on", "model": "my-model"}`)
	f.refuse = map[string]int{"my-model": 404, "gemini-4-hydrogen": 429}
	g := New(f)
	s, err := g.Tool("camera_scene", nil)
	if err != nil || !strings.Contains(s, "an empty room") || len(f.asked) != 3 || !strings.Contains(f.asked[2], "gemini-3.5-flash:") {
		t.Fatalf("%q %v asked %v", s, err, f.asked)
	}
	f.refuse = map[string]int{"my-model": 500, "gemini-4-hydrogen": 500, "gemini-3.5-flash": 500, "gemini-3.8-flash": 503}
	if _, err := g.Tool("camera_scene", nil); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("all refused: %v", err)
	}
}

func TestForget(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	g.Tool("camera_photo", []byte(`{"album": "friends", "name": "Bo"}`))
	if _, err := g.Tool("camera_forget", []byte(`{"file": "friends__Nope.jpg"}`)); err == nil {
		t.Fatal("a photo not there deleted")
	}
	if s, err := g.Tool("camera_forget", []byte(`{"file": "friends__Bo.jpg"}`)); err != nil || !strings.Contains(s, "deleted") {
		t.Fatalf("%q %v", s, err)
	}
	if _, ok := f.files["friends__Bo.jpg"]; ok || strings.Contains(f.files["album.idx"], "friends__Bo.jpg") {
		t.Fatalf("still kept: %v", f.files)
	}
}

// The photo is on her camera card at once, its card told (no picture in the event), and her answer says so; deleted,
// it leaves the card. CONTROL: a scene is never shown.
func TestThePhotoIsOnHerCard(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	s, err := g.Tool("camera_photo", []byte(`{"album": "friends", "name": "Bo"}`))
	if err != nil || f.shown != "friends__Bo.jpg" || !strings.Contains(s, "on your camera card") {
		t.Fatalf("%q %v shown %q", s, err, f.shown)
	}
	told := strings.Join(f.told, "\n")
	if !strings.Contains(told, `"kind":"camera_photo","data":{"file":"friends__Bo.jpg","album":"friends"}`) || strings.Contains(told, "jpeg ") {
		t.Fatalf("told: %s", told)
	}
	g.Tool("camera_forget", []byte(`{"file": "friends__Bo.jpg"}`))
	if f.shown != "" {
		t.Fatalf("still on her card: %q", f.shown)
	}
	g.Tool("camera_scene", nil)
	if f.shown != "" {
		t.Fatal("a scene shown")
	}
}

// Her voice waits for the words at most voiceWait (the user, 2026-12-31: the photo in her turn): slow models are left
// once too little time is left, each asked to answer within its share. CONTROL: security mode's words wait unbounded.
func TestHerVoiceWaitsBounded(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	f.refuse = map[string]int{"gemini-4-hydrogen": 504, "gemini-3.5-flash": 504, "gemini-3.8-flash": 504}
	f.slow = 6 * time.Second
	g := New(f)
	if _, err := g.Tool("camera_scene", nil); err == nil || len(f.asked) != 2 || strings.Join(f.timeouts, " ") != "5 4" {
		t.Fatalf("%v asked %v", err, f.asked)
	}
	f.asked = nil
	f.files[sceneFile] = "jpeg"
	if _, err := g.describe(sceneFile, 0); err == nil || len(f.asked) < 3 {
		t.Fatalf("unbounded: %v asked %v", err, f.asked)
	}
}

// Her camera card's choice (the user, 2027-01-01: "delete this photo and take another one, or upload it to album"):
// Upload puts the photo it shows into her Google Photos album of the same name (made the first time, found after),
// the picture as the request's body from her data folder; Delete removes it from her album and from the card.
// CONTROL: a photo not on the card is refused; without the Photos permission the card says what to switch on.
func TestHerCardDeletesOrUploads(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	g.Photos = "https://photos.test"
	if _, err := g.Tool("camera_photo", []byte(`{"album": "friends", "name": "Bo"}`)); err != nil {
		t.Fatal(err)
	}
	if st, b := g.UI("POST", "/ui/upload", []byte(`{"file": "friends__Al.jpg"}`)); st != 409 || !strings.Contains(string(b), "no longer on the card") {
		t.Fatalf("another photo uploaded: %d %s", st, b)
	}
	f.gforbid = true // Google's refusal told as it is: no second permission asked of the person
	if st, b := g.UI("POST", "/ui/upload", []byte(`{"file": "friends__Bo.jpg"}`)); st != 502 || !strings.Contains(string(b), "403") || strings.Contains(string(b), "switch on") {
		t.Fatalf("refused: %d %s", st, b)
	}
	f.gforbid = false
	st, b := g.UI("POST", "/ui/upload", []byte(`{"file": "friends__Bo.jpg"}`))
	if st != 200 || !strings.Contains(string(b), `"uploaded":true`) || strings.Join(f.gitems, ",") != "alb-friends friends__Bo.jpg" || strings.Join(f.gbodies, ",") != "friends__Bo.jpg" {
		t.Fatalf("upload: %d %s items %v", st, b, f.gitems)
	}
	g.UI("POST", "/ui/upload", []byte(`{"file": "friends__Bo.jpg"}`)) // twice: once in Google Photos
	if len(f.gitems) != 1 || len(f.galbums) != 1 {
		t.Fatalf("uploaded again: %v %v", f.gitems, f.galbums)
	}
	if g2 := New(f); g2.shown != "" { // the user, 2027-01-01: the card does not remember its photo over a restart
		t.Fatalf("her card's photo kept over a restart: %q", g2.shown)
	}
	if told := strings.Join(f.told, "\n"); !strings.Contains(told, `"kind":"camera_card","data":{"file":"friends__Bo.jpg","album":"friends","uploaded":true`) {
		t.Fatalf("her card not told its state in data: %s", told)
	}
	st, b = g.UI("POST", "/ui/delete", []byte(`{"file": "friends__Bo.jpg"}`))
	if st != 200 || f.shown != "" || strings.Contains(f.files["album.idx"], "friends__Bo.jpg") || !strings.Contains(string(b), "Deleted") {
		t.Fatalf("delete: %d %s shown %q", st, b, f.shown)
	}
	if _, ok := f.files["friends__Bo.jpg"]; ok {
		t.Fatal("its file kept")
	}
}

// One "take my photo", one photo (2027-01-01: three calls, two photos, the third refused and "not taken" said): a
// second call within repeatWithin takes none and says the first is on the card. CONTROL: later, another is taken.
func TestOnePhotoNotThree(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	s, _ := g.Tool("camera_photo", []byte(`{"album": "friends"}`))
	if !strings.Contains(s, "again only if the person asks for another (again: true)") {
		t.Fatalf("no word against a repeat: %q", s)
	}
	f.now = f.now.Add(5 * time.Second)
	s, err := g.Tool("camera_photo", []byte(`{"album": "friends"}`))
	if err != nil || f.shots != 1 || !strings.Contains(s, "taken just now") {
		t.Fatalf("a second photo: %q %v shots %d", s, err, f.shots)
	}
	f.now = f.now.Add(repeatWithin)
	if _, err := g.Tool("camera_photo", []byte(`{"album": "friends"}`)); err != nil || f.shots != 2 {
		t.Fatalf("another later: %v shots %d", err, f.shots)
	}
}

// A photo for "Nina Photos" by default, with its Dublin Core record beside it, and no model asked: no words of what it
// shows (the user, 2027-01-01: "no description needed, just use the standard DCMI format"). Uploaded, its record is
// the Google Photos description, in the album "Nina Photos". Deleted, its record goes with it.
func TestNinaPhotosWithDublinCore(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	g.Photos = "https://photos.test"
	s, err := g.Tool("camera_photo", []byte(`{}`))
	file := "Nina_Photos__2026-12-31_100000.jpg"
	if err != nil || !strings.Contains(s, `album "Nina Photos" as `+file) || len(f.asked) != 0 || f.shown != file {
		t.Fatalf("%q %v asked %v shown %q", s, err, f.asked, f.shown)
	}
	dc := f.files[file+".dc.xml"]
	for _, w := range []string{`xmlns:dc="http://purl.org/dc/elements/1.1/"`, "<dc:creator>Nina</dc:creator>", "<dc:type>StillImage</dc:type>",
		"<dc:format>image/jpeg</dc:format>", "<dc:date>2026-12-31T10:00:00+02:00</dc:date>", "<dc:identifier>" + file + "</dc:identifier>",
		"<dc:relation>Nina Photos</dc:relation>"} {
		if !strings.Contains(dc, w) {
			t.Fatalf("its record has no %s:\n%s", w, dc)
		}
	}
	if strings.Contains(dc, "description") || strings.Contains(dc, "empty room") {
		t.Fatalf("words of what it shows: %s", dc)
	}
	if st, b := g.UI("POST", "/ui/upload", []byte(`{"file": "`+file+`"}`)); st != 200 || !strings.Contains(string(b), `"album":"Nina Photos"`) {
		t.Fatalf("upload: %d %s", st, b)
	}
	if _, ok := f.galbums["Nina Photos"]; !ok || len(f.gdesc) != 1 || !strings.Contains(f.gdesc[0], "dc:creator=Nina; dc:date=2026-12-31T10:00:00+02:00") {
		t.Fatalf("albums %v descriptions %v", f.galbums, f.gdesc)
	}
	g.UI("POST", "/ui/delete", []byte(`{"file": "`+file+`"}`))
	if _, ok := f.files[file+".dc.xml"]; ok {
		t.Fatal("its record kept")
	}
	// a visitor's: the album "visitors"
	if s, _ := g.Tool("camera_photo", []byte(`{"album": "visitors", "name": "visitor_form_Ada_2027-01-01"}`)); !strings.Contains(s, `album "visitors"`) {
		t.Fatalf("visitor: %q", s)
	}
}

// again: the person asked for another photo right after one (her rules admit the repeat, the tool's parameter says
// it): taken. CONTROL: without it, within repeatWithin, none taken and she is told how to ask for another.
func TestAgainTakesAnother(t *testing.T) {
	f := newFake(t, `{"camera": "on"}`)
	g := New(f)
	g.Tool("camera_photo", []byte(`{}`))
	f.now = f.now.Add(3 * time.Second)
	if s, _ := g.Tool("camera_photo", []byte(`{}`)); f.shots != 1 || !strings.Contains(s, "again: true") {
		t.Fatalf("a repeat taken: %q shots %d", s, f.shots)
	}
	f.now = f.now.Add(time.Second)
	if s, err := g.Tool("camera_photo", []byte(`{"again": true}`)); err != nil || f.shots != 2 || !strings.Contains(s, "Nina_Photos__2026-12-31_100004.jpg") {
		t.Fatalf("another asked: %q %v shots %d", s, err, f.shots)
	}
}

// Her album is the person's setting (the user, 2027-01-01: "settings card for camera for user to choose the folder
// where to store the Nina photos"): a photo with no album named goes there, in Google Photos under the same title;
// one named (a visitor's, the visitor form's setting) goes to its own.
func TestHerAlbumIsTheSetting(t *testing.T) {
	f := newFake(t, `{"camera": "on", "album": "Family photos"}`)
	g := New(f)
	g.Photos = "https://photos.test"
	s, _ := g.Tool("camera_photo", []byte(`{}`))
	file := "Family_photos__2026-12-31_100000.jpg"
	if !strings.Contains(s, `album "Family photos" as `+file) {
		t.Fatalf("%q", s)
	}
	if st, b := g.UI("POST", "/ui/upload", []byte(`{"file": "`+file+`"}`)); st != 200 || !strings.Contains(string(b), `"album":"Family photos"`) {
		t.Fatalf("%d %s", st, b)
	}
	if _, ok := f.galbums["Family photos"]; !ok {
		t.Fatalf("albums %v", f.galbums)
	}
	if s, _ := g.Tool("camera_photo", []byte(`{"album": "Reception visitors", "name": "visitor_form_Ada_2027-01-01"}`)); !strings.Contains(s, `album "Reception visitors" as Reception_visitors__visitor_form_Ada_2027-01-01.jpg`) {
		t.Fatalf("a named album: %q", s)
	}
	if l, _ := g.Tool("camera_album", []byte(`{"album": "Family photos"}`)); !strings.Contains(l, "Family photos: "+file) || strings.Contains(l, "visitor") {
		t.Fatalf("its album: %q", l)
	}
}
