import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { DownloadProgress } from "./screens/DownloadProgress";
import "./styles.css";
ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    {new URLSearchParams(location.search).get("view") === "progress" ? <DownloadProgress /> : <App />}
  </React.StrictMode>,
);
