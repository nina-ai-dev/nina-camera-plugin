# nina-camera-plugin

The device's camera for Nina, when the person allows it (its switch in her settings, off until turned on).

**Nina never sees a picture.** A still from the front camera goes to a Gemini model (her own key, its free tier), which
tells the scene in words: how many people, the place, the light, what happens. It never describes a face or says who
anyone is. Only those words reach her.

| tool | what it does | to her rules |
|---|---|---|
| `camera_scene` (her voice's read) | what the camera sees now, in words; the still is removed at once | a read |
| `camera_photo` | a photo kept in her album (`friends`, `visitors`, …), only after the person pictured said yes; a visitor's is named as their signed form (`visitor_form_<name>_<date>`) | a deed (add, record), her voice's own (`voice: true`): taken in her turn, admitted by her rules first, shown on her camera card |
| `camera_security` | security mode on or off (a routine: everybody left the office) | guarding begun or ended |
| `camera_forget` | a photo deleted from her album, when a person asks | a deed (remove, record) |
| `camera_album` | the photos kept, newest first, each with what it shows in words | a read |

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
what became of them, waiting at most about ten seconds for the words (each Gemini model its share). The photo just
taken is on her camera card (`web/`), served by her panel at `/plugin-shown/camera.jpg` to her household's screens
only; her events carry its file, album and words, never the picture. Needs nina-live with voice deeds and `camera
show` (ce03fe7, cea3f5a).

On the card the person decides over the photo: **Delete** removes it from her album (and the card), so she can take
another; **Upload to Google Photos** puts it into her Google Photos album of the same name (made by her the first
time: Google lets an app add only to albums it made), on her own Google sign-in (`token google`; the Photos service
switched on in her Google card). The picture goes to Google from her data folder as the request's body, never
through the module or her events. One "take my photo" is one photo: a second `camera_photo` for the same album within
15 s takes none and says the first is on the card.
