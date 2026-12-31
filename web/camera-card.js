// nina-camera-card: the photo Nina just took (nina-camera-plugin), its album and what it shows in words. The picture
// is her panel's /plugin-shown/camera.jpg (the host's camera show: her household's screens only, never a guest's);
// her stream's plugin event camera_photo says a new one is there (its file, album and words; never the picture).
await customElements.whenDefined("nina-whatsapp-card"); // nina-cards.js loaded: window.Nina is there
const { Base, stream } = window.Nina;
const PLUGIN = "camera";
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

class NinaCameraCard extends Base {
  get css() {
    return `
      img { width: 100%; max-height: 62vh; object-fit: contain; border-radius: 8px; background: #000; display: block; }
      img[hidden], .none[hidden] { display: none; }
      .none { text-align: center; padding: 30px 0; opacity: .7; }
      .what { margin: 8px 2px 0; } .file { opacity: .6; font-size: .85em; margin: 2px; }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame(null, 0, "mdi:camera", "Camera", "the photo just taken");
    el.innerHTML = `<img alt="the photo just taken" hidden><div class="none">No photo on the card yet.</div>
      <div class="what"></div><div class="file"></div>`;
    const img = this.root.querySelector("img"), none = this.root.querySelector(".none");
    img.addEventListener("load", () => { img.hidden = false; none.hidden = true; });
    img.addEventListener("error", () => { img.hidden = true; none.hidden = false; });
  }
  getCardSize() { return 8; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "plugin" && e.plugin === PLUGIN && e.event === "camera_photo") this.show(e);
    });
    this.show({});
  }
  // the picture again (never the browser's old copy), and its words where told
  show(e) {
    const q = (x) => this.root.querySelector(x);
    q("img").src = "/plugin-shown/camera.jpg?t=" + Date.now();
    if (e.file) {
      q(".what").innerHTML = e.scene ? esc(e.scene) : "";
      q(".file").textContent = `${e.album ? "Album " + e.album + ": " : ""}${e.file}`;
    }
  }
}
customElements.define("nina-camera-card", NinaCameraCard);
