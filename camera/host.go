// Nina's facilities as the plugin sees them (nina-live wasmplug/ABI.md): HTTP with TLS (a still as its body: the
// header Nina-Body-File), JSON by path, her Gemini key (token gemini), the device's camera (host camera), its own
// data files, her clock, her actions, her log. It keeps to what TinyGo builds small: no encoding/json, fmt, net/http.
package camera

import (
	"strconv"
	"strings"
	"time"
)

// Host is Nina's facilities as the module uses them (the wasm imports; tests: a fake).
type Host interface {
	HTTP(req, out []byte) (status, n int, err error)
	JSON(doc []byte, path string, out []byte) (int, error)
	Token(spec string, out []byte) (int, error) // "gemini": her Gemini key
	Query(q string, out []byte) (int, error)    // host(query): "camera", "camera shot F", "camera keep F G", "camera drop F"
	DataGet(name string, out []byte) (int, error)
	DataSet(name string, in []byte) error
	Tell(action string, arg []byte) error
	Clock(out []byte) (int, error)
	Log(line string)
	Env(key string) string
}

// buffers made once: a model's answer, a value read from one, its album's index
var (
	ansBuf [256 << 10]byte
	valBuf [64 << 10]byte
	idxBuf [256 << 10]byte
)

// doc is a JSON document as Nina reads it (her json facility, by path).
type doc struct {
	h Host
	b []byte
}

// s: the value at path (a string unquoted, anything else its JSON; "" missing).
func (d doc) s(path string) string {
	n, err := d.h.JSON(d.b, path, valBuf[:])
	if err != nil {
		return ""
	}
	return string(valBuf[:n])
}

func (d doc) i(path string) int64 { v, _ := strconv.ParseInt(d.s(path), 10, 64); return v }

// q appends s as a JSON string.
func q(b []byte, s string) []byte {
	b = append(b, '"')
	for k := 0; k < len(s); k++ {
		c := s[k]
		switch {
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		case c == '\n':
			b = append(b, '\\', 'n')
		case c == '\r':
			b = append(b, '\\', 'r')
		case c == '\t':
			b = append(b, '\\', 't')
		case c < 0x20:
			const hex = "0123456789abcdef"
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
		default:
			b = append(b, c)
		}
	}
	return append(b, '"')
}

// obj builds a JSON object of strings (and raw values: a key ending in "=" takes its value as JSON), "" left out.
func obj(kv ...string) []byte {
	b := []byte{'{'}
	for k := 0; k+1 < len(kv); k += 2 {
		key, v := kv[k], kv[k+1]
		raw := strings.HasSuffix(key, "=")
		if v == "" {
			continue
		}
		if len(b) > 1 {
			b = append(b, ',')
		}
		b = append(q(b, strings.TrimSuffix(key, "=")), ':')
		if raw {
			b = append(b, v...)
		} else {
			b = q(b, v)
		}
	}
	return append(b, '}')
}

// strs: a JSON array of strings.
func strs(l []string) string {
	b := []byte{'['}
	for k, s := range l {
		if k > 0 {
			b = append(b, ',')
		}
		b = q(b, s)
	}
	return string(append(b, ']'))
}

// clock: her local time now (a FixedZone at her offset) and its zone's name.
func (g *G) clock() (time.Time, string) {
	n, err := g.H.Clock(valBuf[:])
	if err == nil {
		at, zone, _ := strings.Cut(string(valBuf[:n]), " ")
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			return t, zone
		}
	}
	return time.Now(), ""
}

// get: an HTTP request, its answer (a copy) and status. head: "METHOD URL", then header lines.
func (g *G) get(head []string, body []byte) (int, []byte, error) {
	req := []byte(strings.Join(head, "\n"))
	req = append(append(req, '\n', '\n'), body...)
	status, n, err := g.H.HTTP(req, ansBuf[:])
	if err != nil {
		return 0, nil, err
	}
	return status, append([]byte(nil), ansBuf[:n]...), nil
}

// query: a host query's answer (a copy), or why not.
func (g *G) query(q string) ([]byte, error) {
	n, err := g.H.Query(q, valBuf[:])
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), valBuf[:n]...), nil
}

var _ = strings.TrimSpace
var _ = time.Now
