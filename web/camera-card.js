// nina-camera-card: the photo Nina just took (nina-camera-plugin), on her card contract (nina-live
// docs/design/plugin-cards.md: only her catalog's elements, no style of its own). On her Home page, collapsed: a
// thumbnail of the photo on the card and its album; opened large (her camera_photo tool brings it over her face, or
// beside her on her Home page; a tap on its icon): the photo, its album and file, and the person's choice over it (the
// user, 2027-01-01: "delete this photo and take another one, or upload it to album"): Delete, or Upload to Google
// Photos. The picture is her panel's /plugin-shown/camera.jpg (her household's screens only, never a guest's); her
// stream's plugin events say what is on the card (camera_photo: a new one; camera_card: its state, what became of a
// choice), never the picture. It talks to the plugin's module through her panel (plugin_call to its /ui/...).
await customElements.whenDefined("nina-whatsapp-card"); // nina-cards.js loaded: window.Nina is there
const { Base, api, stream } = window.Nina;
const PLUGIN = "camera";
const call = (path, body) => api("/api/do", { action: "plugin_call", arg: JSON.stringify({ plugin: PLUGIN, path, body: body || {} }) });

class NinaCameraCard extends Base {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const big = !!this.c.expanded;
    const el = this.frame(null, 0, "mdi:camera", "Camera", big ? "the photo just taken" : "");
    el.innerHTML = `
      <div class="row"><img class="image${big ? "" : " thumb"}" alt="the photo just taken" hidden><div class="empty">No photo yet.</div><span class="note file"></span></div>
      <div class="row acts" hidden><button class="ghost del">Delete</button><button class="up">Upload to Google Photos</button></div>
      <div class="note msg"></div>`;
    const q = (x) => this.root.querySelector(x);
    const img = q("img.image");
    img.addEventListener("load", () => { img.hidden = false; q(".empty").hidden = true; });
    img.addEventListener("error", () => { img.hidden = true; q(".empty").hidden = false; q(".acts").hidden = true; });
    q(".del").addEventListener("click", () => this.choose("/ui/delete", "Deleting…"));
    q(".up").addEventListener("click", () => this.choose("/ui/upload", "Uploading…"));
  }
  getCardSize() { return this.c?.expanded ? 8 : 2; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev !== "plugin" || e.plugin !== PLUGIN) return;
      const d = e.data || e; // her panel streams the event's data fields beside ev, plugin, event
      if (e.event === "camera_photo") { this.say(""); this.state({ file: d.file, album: d.album }); }
      if (e.event === "camera_card") this.state(d);
    });
    call("/ui/card").catch(() => {}); // its state comes back as camera_card
  }
  async choose(path, doing) {
    if (!this.file) return;
    this.busy(true);
    this.say(doing);
    const r = await call(path, { file: this.file }).catch((e) => ({ error: String(e) }));
    if (r?.error) { this.busy(false); this.say(r.error); }
  }
  busy(on) { this.root.querySelectorAll(".acts button").forEach((b) => { b.disabled = on; }); }
  say(t) { this.root.querySelector(".msg").textContent = t || ""; }
  // state: what is on the card (file "" none), its album, whether it is in Google Photos, what became of a choice
  state(st) {
    const q = (x) => this.root.querySelector(x), had = this.file;
    this.file = st.file || "";
    q(".acts").hidden = !this.file || !this.c.expanded; // collapsed: its thumbnail and album only
    q(".up").textContent = st.uploaded ? "In Google Photos" : "Upload to Google Photos";
    this.busy(false);
    q(".up").disabled = !!st.uploaded;
    q(".file").textContent = this.file ? (this.c.expanded ? `${st.album ? st.album + ": " : ""}${this.file}` : st.album || "") : "";
    if (st.error || st.msg) this.say(st.error || st.msg);
    if (!this.file) { q("img.image").hidden = true; q(".empty").hidden = false; return; }
    if (this.file !== had) q("img.image").src = "/plugin-shown/camera.jpg?t=" + Date.now(); // never the browser's old copy
  }
}
customElements.define("nina-camera-card", NinaCameraCard);
