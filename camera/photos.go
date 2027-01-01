package camera

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Her camera card's choice over the photo just taken (the user, 2027-01-01: "some delete button and upload button. So
// the user decide to delete this photo and take another one, or to upload it to album"): Delete removes it from her
// album (as camera_forget); Upload puts it into her Google Photos album of the same name (made by her when she has
// none: since 2025 the Photos Library API lets an app add to and read only what it made), on her own Google sign-in
// (token google; the Photos service switched on in her Google card: photoslibrary.appendonly). The picture goes from
// her data folder to Google as the request's body (Nina-Body-File), never through the module's memory or her events.

// repeatWithin: a second camera_photo this soon after one is not taken (2027-01-01: one "take my photo", three calls:
// two photos, then her rules refused the third and she said none was taken)
const repeatWithin = 15 * time.Second

// photosAPI: Google Photos' Library API ("" Google's; tests: a fake's)
func (g *G) photosAPI() string {
	if g.Photos != "" {
		return g.Photos
	}
	return "https://photoslibrary.googleapis.com/v1"
}

// google: one Google call on her token (a refused token renewed once); its status and answer.
func (g *G) google(head []string, body []byte) (int, []byte, error) {
	tok, err := g.gtoken("google")
	if err != nil {
		return 0, nil, err
	}
	with := func(tok string) []string { return append([]string{head[0], "Authorization: Bearer " + tok}, head[1:]...) }
	status, b, err := g.get(with(tok), body)
	if err == nil && status == 401 {
		if tok, err = g.gtoken("google renew"); err != nil {
			return 0, nil, err
		}
		status, b, err = g.get(with(tok), body)
	}
	return status, b, err
}

func (g *G) gtoken(spec string) (string, error) {
	n, err := g.H.Token(spec, valBuf[:])
	if err != nil {
		return "", errors.New(strings.TrimPrefix(err.Error(), "token: "))
	}
	if n == 0 {
		return "", errors.New("no Google sign-in yet")
	}
	return string(valBuf[:n]), nil
}

// gerr: Google's refusal in its words; a missing permission said as what the person does about it.
func (g *G) gerr(what string, status int, b []byte) error {
	m := doc{g.H, b}.s("error.message")
	return errors.New("google photos: " + what + ": " + strconv.Itoa(status) + " " + m)
}

// gAlbum: the id of her Google Photos album titled title, made when she has none.
func (g *G) gAlbum(title string) (string, error) {
	page := ""
	for i := 0; i < 10; i++ {
		u := g.photosAPI() + "/albums?pageSize=50&excludeNonAppCreatedData=true"
		if page != "" {
			u += "&pageToken=" + page
		}
		status, b, err := g.google([]string{"GET " + u}, nil)
		if err != nil {
			return "", err
		}
		if status >= 300 {
			return "", g.gerr("her albums", status, b)
		}
		d := doc{g.H, b}
		n, _ := strconv.Atoi(d.s("albums#"))
		for k := 0; k < n; k++ {
			if strings.EqualFold(d.s("albums."+strconv.Itoa(k)+".title"), title) {
				return d.s("albums." + strconv.Itoa(k) + ".id"), nil
			}
		}
		if page = d.s("nextPageToken"); page == "" {
			break
		}
	}
	status, b, err := g.google([]string{"POST " + g.photosAPI() + "/albums", "Content-Type: application/json"},
		[]byte(`{"album":{"title":`+string(q(nil, title))+`}}`))
	if err != nil {
		return "", err
	}
	if status >= 300 {
		return "", g.gerr("a new album", status, b)
	}
	return doc{g.H, b}.s("id"), nil
}

// upload: a photo of her album into her Google Photos album of the same name.
func (g *G) upload(file string) (string, error) {
	key, ok := g.kept(file)
	if !ok {
		return "", errors.New("no photo " + file + " in her album")
	}
	album := albumTitle(key)
	if g.uploaded(file) {
		return album, nil
	}
	id, err := g.gAlbum(album)
	if err != nil {
		return "", err
	}
	status, b, err := g.google([]string{"POST " + g.photosAPI() + "/uploads", "Content-Type: application/octet-stream",
		"X-Goog-Upload-Content-Type: image/jpeg", "X-Goog-Upload-Protocol: raw", "X-Goog-Upload-File-Name: " + file,
		"Nina-Body-File: " + file, "Nina-Timeout: 60"}, nil)
	if err != nil {
		return "", err
	}
	if status >= 300 {
		return "", g.gerr("the upload", status, b)
	}
	token := strings.TrimSpace(string(b))
	body := `{"albumId":` + string(q(nil, id)) + `,"newMediaItems":[{"simpleMediaItem":{"uploadToken":` + string(q(nil, token)) +
		`,"fileName":` + string(q(nil, file)) + `},"description":` + string(q(nil, g.dcLine(file, album))) + `}]}`
	status, b, err = g.google([]string{"POST " + g.photosAPI() + "/mediaItems:batchCreate", "Content-Type: application/json"}, []byte(body))
	if err != nil {
		return "", err
	}
	if status >= 300 {
		return "", g.gerr("the photo into the album", status, b)
	}
	d := doc{g.H, b}
	if c := d.s("newMediaItemResults.0.status.code"); c != "" && c != "0" {
		return "", errors.New("google photos: " + d.s("newMediaItemResults.0.status.message"))
	}
	g.markUploaded(file)
	return album, nil
}

// kept: the album of a photo in her album's index.
func (g *G) kept(file string) (string, bool) {
	for _, l := range g.entries() {
		if f, rest, _ := strings.Cut(l, "\t"); f == file {
			a, _, _ := strings.Cut(rest, "\t")
			return a, true
		}
	}
	return "", false
}

func (g *G) uploadedList() []string {
	n, err := g.H.DataGet("uploaded", valBuf[:])
	if err != nil || n == 0 {
		return nil
	}
	return strings.Split(string(valBuf[:n]), "\n")
}

func (g *G) uploaded(file string) bool {
	for _, f := range g.uploadedList() {
		if f == file {
			return true
		}
	}
	return false
}

func (g *G) markUploaded(file string) {
	l := append(g.uploadedList(), file)
	if len(l) > maxAlbum {
		l = l[len(l)-maxAlbum:]
	}
	if err := g.H.DataSet("uploaded", []byte(strings.Join(l, "\n"))); err != nil {
		g.H.Log("uploaded: not written: " + err.Error())
	}
}

// card: her camera card's state, told to her screens (plugin event camera_card) and answered: the photo on it, its
// album, whether it is in Google Photos, what became of the last choice.
func (g *G) card(msg, fail string) []byte {
	key, _ := g.kept(g.shown)
	album := ""
	if key != "" {
		album = albumTitle(key)
	}
	up := ""
	if g.shown != "" && g.uploaded(g.shown) {
		up = "true"
	}
	b := obj("kind", "camera_card", "file", g.shown, "album", album, "uploaded=", up, "msg", msg, "error", fail)
	// her panel streams a plugin event's data fields ({"ev":"plugin","plugin","event", ...data}): the state goes there
	g.H.Tell("plugin_event", obj("kind", "camera_card", "data=", string(obj("file", g.shown, "album", album, "uploaded=", up, "msg", msg, "error", fail, "state", "true"))))
	return b
}

// cardChoice: the card's Delete or Upload (POST /ui/delete, /ui/upload {"file"}): the photo it shows only.
func (g *G) cardChoice(path string, body []byte) (int, []byte) {
	file := strings.TrimSpace(doc{g.H, body}.s("file"))
	if file == "" || file != g.shown {
		return 409, g.card("", "That photo is no longer on the card")
	}
	if path == "/ui/delete" {
		if _, err := g.forget(file); err != nil {
			return 500, g.card("", err.Error())
		}
		g.H.Tell("observe", obj("key", "camera.photo", "line", "The person deleted the photo "+file+" on the camera card"))
		return 200, g.card("Deleted. Ask Nina for another photo if you like.", "")
	}
	album, err := g.upload(file)
	if err != nil {
		g.H.Log("upload: " + err.Error())
		return 502, g.card("", err.Error())
	}
	g.H.Tell("observe", obj("key", "camera.photo", "line", "The person uploaded the photo "+file+" to Google Photos, album "+album))
	return 200, g.card("In Google Photos, album \""+album+"\".", "")
}

// Her albums (the user, 2027-01-01): hers for a photo the person said yes to (its setting, "Nina Photos"), another
// when one is named (a visitor's: the album the visitor-form plugin's setting names, "visitors"); each the same title
// in her Google Photos. Its index keeps each photo's album as named.
const dcExt = ".dc.xml" // a photo's Dublin Core record beside it

// albumTitle: an album's title as kept in its index; an index line of 0.1.8 kept its file word ("Nina_Photos").
func albumTitle(kept string) string {
	if !strings.Contains(kept, " ") {
		return strings.ReplaceAll(kept, "_", " ")
	}
	return kept
}

// dcRecord: a photo's Dublin Core record (DCMI Metadata Terms, the simple Dublin Core elements in their XML, as OAI-PMH's
// oai_dc): what it is, who made it, when, where it is kept; never what it shows or who is in it.
func dcRecord(file, album string, at time.Time) []byte {
	x := func(s string) string {
		return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<oai_dc:dc xmlns:oai_dc="http://www.openarchives.org/OAI/2.0/oai_dc/" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <dc:title>` + x(album+", "+at.Format("2006-01-02 15:04")) + `</dc:title>
  <dc:creator>Nina</dc:creator>
  <dc:date>` + at.Format(time.RFC3339) + `</dc:date>
  <dc:type>StillImage</dc:type>
  <dc:format>image/jpeg</dc:format>
  <dc:identifier>` + x(file) + `</dc:identifier>
  <dc:relation>` + x(album) + `</dc:relation>
  <dc:rights>Taken with the consent of the person pictured</dc:rights>
</oai_dc:dc>
`)
}

// dcLine: its record in one line for Google Photos' description (at most 1000 characters there).
func (g *G) dcLine(file, album string) string {
	n, err := g.H.DataGet(file+dcExt, valBuf[:])
	if err != nil || n == 0 {
		return "dc:creator=Nina; dc:type=StillImage; dc:identifier=" + file + "; dc:relation=" + album
	}
	var b strings.Builder
	for _, l := range strings.Split(string(valBuf[:n]), "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "<dc:") {
			continue
		}
		k, rest, _ := strings.Cut(l[1:], ">")
		v, _, _ := strings.Cut(rest, "</")
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(k + "=" + v)
	}
	s := b.String()
	if len(s) > 1000 {
		s = s[:1000]
	}
	return s
}
