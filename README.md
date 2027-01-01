# nina-camera-plugin

The device's camera for Nina, when the person allows it (its switch in her settings, off until turned on).

**Nina never sees a picture.** A still from the front camera goes to a Gemini model (her own key, its free tier), which
tells the scene in words: how many people, the place, the light, what happens. It never describes a face or says who
anyone is. Only those words reach her.

| tool | what it does | to her rules |
|---|---|---|
| `camera_scene` (her voice's read) | what the camera sees now, in words; the still is removed at once | a read |
| `camera_photo` | a photo kept in her album (its setting, `Nina Photos`; or an album named to her: a visitor's, the visitor form's setting), only after the person pictured said yes; a visitor's is named as their signed form (`visitor_form_<name>_<date>`) | a deed (add, record), her voice's own (`voice: true`): taken in her turn, admitted by her rules first, shown on her camera card |
| `camera_security` | security mode on or off (a routine: everybody left the office) | guarding begun or ended |
| `camera_forget` | a photo deleted from her album, when a person asks | a deed (remove, record) |
| `camera_album` | the photos kept, newest first: each its album, when and its file | a read |

**Security mode.** While it is on, when the motion watch (Nina Pocket's Sight, the same front camera) sees someone
come, a still goes to the album `security` and her world is told what it shows. At most one every few minutes (its
setting, default 10), and a still that tells the same scene as the last one within the hour is not kept. The album
keeps at most 300 stills, the oldest security ones going first.

Stills stay in the plugin's own data folder on the device. Nothing is sent anywhere but to Gemini, to be told in words.

## Needs

Nina Pocket with nina-live 22ddf07 or later (Nina-Timeout: a later one; an older Nina ignores it): the host facility `camera`, a request's body from a data file
(`Nina-Body-File`), her Gemini key and her tasks' models for plugins (`token gemini`, `token gemini models`), wasmplug/ABI.md.

## Build and test

    CGO_ENABLED=0 go test ./...
    tinygo build -target=wasip1 -buildmode=c-shared -no-debug -opt=z -o nina-camera.wasm ./cmd/nina-camera

A tag `vX.Y.Z` (equal to `version:` in plugin.yaml) releases `nina-camera.wasm`.

## Her voice, her card

`camera_scene` (a read) and `camera_photo` (`voice: true`) are her voice's own: she calls them in her turn and says
what became of them; a scene waits at most about ten seconds for its words (each Gemini model its share), a photo
asks no model. Its card is on her card contract (nina-live `docs/design/plugin-cards.md`, only her catalog's
elements): on her Home page collapsed, a thumbnail of the photo on the card and its album; opened large over her face
when `camera_photo` runs (upright; beside her pages, her Home page shows it), the photo with Delete and Upload. The
picture is served by her panel at `/plugin-shown/camera.jpg` to her household's screens only (it does not stay over a
restart); her events carry its file and album, never the picture.

A photo goes to her album (its setting, **Nina Photos**; or the album named to her, a visitor's: the visitor-form
plugin's setting, **visitors**), with its Dublin Core
record beside it (`FILE.dc.xml`, the simple DCMI elements as `oai_dc`: title, creator Nina, date, type StillImage,
format, identifier, the album, the person's consent): no model is asked and nothing says what it shows. On the card
the person decides over it: **Delete** removes it (and its record) from her album, so she can take another;
**Upload to Google Photos** puts it into her Google Photos album of the same title (made by her the first time: Google
lets an app add only to albums it made), on her own Google sign-in (`token google`), its record as the photo's
description. The picture goes to Google from her data folder as the request's body, never through the module or her
events. One ask is one photo: `camera_photo` is `once: true` in plugin.yaml, so her host gives a further call for
the same wish the first one's answer (nina-live wasmplug/ABI.md); each new ask is a new photo.
