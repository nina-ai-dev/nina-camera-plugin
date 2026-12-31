# nina-camera-plugin

The device's camera for Nina, when the person allows it (its switch in her settings, off until turned on).

**Nina never sees a picture.** A still from the front camera goes to a Gemini model (her own key, its free tier), which
tells the scene in words: how many people, the place, the light, what happens. It never describes a face or says who
anyone is. Only those words reach her.

| tool | what it does | to her rules |
|---|---|---|
| `camera_scene` | what the camera sees now, in words; the still is removed at once | a read |
| `camera_photo` | a photo kept in her album (`friends`, `visitors`, …), only after the person pictured said yes; a visitor's is named as their signed form (`visitor_form_<name>_<date>`) | a deed (add, record): admitted by her rules first |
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
