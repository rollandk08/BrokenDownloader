import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { browser } from "wxt/browser";
import { BROWSERS, defaultSettings, heartbeat, saveSettings, settings, type BrowserID } from "../../lib/bridge";
import "./style.css";

function App() {
  const [cfg, setCfg] = useState(defaultSettings);
  const [status, setStatus] = useState("Comprobando el puente…");
  async function check() {
    try {
      await heartbeat();
      setStatus("Puente conectado");
    } catch (error) {
      setStatus(error instanceof Error ? error.message : String(error));
    }
  }
  useEffect(() => {
    void settings().then(setCfg).then(check);
  }, []);
  async function save() {
    try {
      await saveSettings(cfg);
      await check();
    } catch (error) {
      setStatus(error instanceof Error ? error.message : String(error));
    }
  }
  return <main>
    <header><div className="logo">↓</div><h1>BrokenDownloader</h1></header>
    <section>
      <p role="status">{status}</p>
      <label>Navegador
        <select value={cfg.browserId} onChange={event => setCfg({ ...cfg, browserId: event.target.value as BrowserID })}>
          {BROWSERS.map(([id, label]) => <option key={id} value={id}>{label}</option>)}
        </select>
      </label>
      <label className="checkbox">
        <input type="checkbox" checked={cfg.directHandoff} onChange={event => setCfg({ ...cfg, directHandoff: event.target.checked })} />
        Ofrecer traspaso de enlaces directos
      </label>
      <button onClick={() => void save()}>Guardar y comprobar</button>
      <code className="extension-id">{browser.runtime.id}</code>
    </section>
  </main>;
}
createRoot(document.getElementById("root")!).render(<App />);
