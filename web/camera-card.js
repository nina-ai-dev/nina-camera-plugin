// nina-camera-card: the photo Nina just took (nina-camera-plugin), its album and what it shows in words, and the
// person's choice over it (the user, 2027-01-01: "delete this photo and take another one, or upload it to album"):
// Delete (gone from her album) or Upload (into her Google Photos album of the same name). The picture is her panel's
// /plugin-shown/camera.jpg (the host's camera show: her household's screens only, never a guest's); her stream's plugin
// events say what is on the card (camera_photo: a new one; camera_card: its state and what became of a choice),
// never the picture. It talks to the plugin's module through her panel (plugin_call to its /ui/...).
await customElements.whenDefined("nina-whatsapp-card"); // nina-cards.js loaded: window.Nina is there
const { Base, api, stream } = window.Nina;
const PLUGIN = "camera";
const call = (path, body) => api("/api/do", { action: "plugin_call", arg: JSON.stringify({ plugin: PLUGIN, path, body: body || {} }) });
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

class NinaCameraCard extends Base {
  get css() {
    return `
      img { width: 100%; max-height: 56vh; object-fit: contain; border-radius: 8px; background: #000; display: block; }
      img[hidden], .none[hidden], .acts[hidden] { display: none; }
      .none { text-align: center; padding: 30px 0; opacity: .7; }
      .what { margin: 8px 2px 0; } .file { opacity: .6; font-size: .85em; margin: 2px; }
      .acts { display: flex; gap: 10px; margin-top: 10px; } .acts button { flex: 1; }
      .msg { margin: 8px 2px 0; } .msg.err { color: var(--error-color, #e57373); }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame(null, 0, "mdi:camera", "Camera", "the photo just taken");
    el.innerHTML = `<img alt="the photo just taken" hidden><div class="none">No photo on the card yet.</div>
      <div class="what"></div><div class="file"></div>
      <div class="acts" hidden><button class="ghost del">Delete</button><button class="up">Upload to Google Photos</button></div>
      <div class="msg"></div>`;
    const q = (x) => this.root.querySelector(x);
    const img = q("img"), none = q(".none");
    img.addEventListener("load", () => { img.hidden = false; none.hidden = true; });
    img.addEventListener("error", () => { img.hidden = true; none.hidden = false; q(".acts").hidden = true; });
    q(".del").addEventListener("click", () => this.choose("/ui/delete", "Deleting…"));
    q(".up").addEventListener("click", () => this.choose("/ui/upload", "Uploading…"));
  }
  getCardSize() { return 9; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev !== "plugin" || e.plugin !== PLUGIN) return;
      const d = e.data || e; // her panel streams the event's data fields beside ev, plugin, event
      if (e.event === "camera_photo") { this.say("", false); this.take({ file: d.file, album: d.album }); this.show(d); }
      if (e.event === "camera_card") this.state(d);
    });
    this.show({});
    call("/ui/card").catch(() => {}); // its state comes back as camera_card
  }
  // a choice over the photo on the card: its answer comes back as camera_card (and, where her panel gives it, here)
  async choose(path, doing) {
    if (!this.file) return;
    this.busy(true);
    this.say(doing, false);
    const r = await call(path, { file: this.file }).catch((e) => ({ error: String(e) }));
    if (r && (r.kind === "camera_card" || r.error)) this.state(r);
  }
  busy(on) { this.root.querySelectorAll(".acts button").forEach((b) => { b.disabled = on; }); }
  say(t, err) { const m = this.root.querySelector(".msg"); m.textContent = t || ""; m.classList.toggle("err", !!err); }
  take(st) {
    const q = (x) => this.root.querySelector(x);
    this.file = st.file || "";
    q(".acts").hidden = !this.file;
    const up = q(".up");
    up.textContent = st.uploaded ? "In Google Photos" : "Upload to Google Photos";
    this.busy(false);
    up.disabled = !!st.uploaded;
  }
  state(st) {
    const had = this.file;
    this.take(st);
    if (st.error) this.say(st.error, true); else if (st.msg) this.say(st.msg, false);
    if (had && !this.file) { // deleted: off the card
      const q = (x) => this.root.querySelector(x);
      q("img").hidden = true; q(".none").hidden = false; q(".what").textContent = ""; q(".file").textContent = "";
    } else if (st.file && st.file !== had) {
      this.show({ file: st.file, album: st.album });
    }
  }
  // the picture again (never the browser's old copy), and its words where told
  show(e) {
    const q = (x) => this.root.querySelector(x);
    q("img").src = "/plugin-shown/camera.jpg?t=" + Date.now();
    if (e.file) {
      if (e.scene !== undefined) q(".what").innerHTML = e.scene ? esc(e.scene) : "";
      q(".file").textContent = `${e.album ? "Album " + e.album + ": " : ""}${e.file}`;
    }
  }
}
customElements.define("nina-camera-card", NinaCameraCard);
