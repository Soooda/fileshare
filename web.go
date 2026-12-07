package main

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
)

const uploadScript = `(function () {
  "use strict";
  var form = document.getElementById("upload-form");
  if (!form) return;
  var filesInput = document.getElementById("files");
  var folderInput = document.getElementById("folder");
  var button = document.getElementById("upload-button");
  var progress = document.getElementById("upload-progress");
  var progressArea = document.getElementById("progress-area");
  var progressDetail = document.getElementById("progress-detail");
  var selection = document.getElementById("selection");
  var status = document.getElementById("upload-status");
  var error = document.getElementById("upload-error");
  var success = document.getElementById("upload-success");
  var successDetail = document.getElementById("success-detail");
  var active = false;
  var lastLoaded = 0;
  var lastTotal = 0;

  function formatBytes(bytes) {
    if (!bytes || bytes < 1024) return (bytes || 0) + " B";
    var units = ["KiB", "MiB", "GiB", "TiB", "PiB"];
    var value = bytes;
    var unit = -1;
    while (value >= 1024 && unit < units.length - 1) {
      value /= 1024;
      unit += 1;
    }
    return value.toFixed(1) + " " + units[unit];
  }

  function selectedFiles() {
    var input = filesInput.files.length ? filesInput : folderInput;
    return Array.prototype.slice.call(input.files || []);
  }

  function updateSelection() {
    var files = selectedFiles();
    var total = 0;
    for (var i = 0; i < files.length; i += 1) total += files[i].size;
    selection.textContent = files.length
      ? files.length + " file(s) selected, " + formatBytes(total) + " total."
      : "";
  }

  function setActive(value) {
    active = value;
    form.setAttribute("aria-busy", value ? "true" : "false");
    button.disabled = value;
    filesInput.disabled = value;
    folderInput.disabled = value;
  }

  function clearMessages() {
    error.hidden = true;
    error.textContent = "";
    status.textContent = "";
  }

  function showError(message) {
    error.textContent = message;
    error.hidden = false;
    status.textContent = "Upload failed.";
  }

  function setProgress(loaded, total, computable) {
    lastLoaded = loaded;
    lastTotal = computable && total > 0 ? total : 0;
    progressArea.hidden = false;
    if (lastTotal > 0) {
      var percent = loaded / lastTotal * 100;
      progress.max = 100;
      progress.value = percent;
      progress.textContent = percent.toFixed(1) + "%";
      progressDetail.textContent = formatBytes(loaded) + " of " + formatBytes(lastTotal) + " (" + percent.toFixed(1) + "%)";
    } else {
      progress.removeAttribute("value");
      progress.textContent = "Uploading";
      progressDetail.textContent = formatBytes(loaded) + " sent";
    }
  }

  function statusMessage(code) {
    switch (code) {
      case 400: return "The upload was rejected. Check the selected files and paths.";
      case 404: return "This upload link is unavailable, expired, or revoked.";
      case 409: return "The share is busy or an uploaded path conflicts with another file.";
      case 413: return "The upload exceeds a file, count, or total-size limit.";
      case 429: return "Too many uploads are in progress. Try again later.";
      case 507: return "The server does not have enough free disk space.";
      default: return code >= 500 ? "The server reported an error." : "The upload failed.";
    }
  }

  filesInput.addEventListener("change", function () {
    if (filesInput.files.length) folderInput.value = "";
    updateSelection();
  });
  folderInput.addEventListener("change", function () {
    if (folderInput.files.length) filesInput.value = "";
    updateSelection();
  });

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    if (active) return;
    clearMessages();
    var files = selectedFiles();
    if (!files.length) {
      showError("Choose at least one file or folder.");
      return;
    }
    var data = new FormData();
    for (var i = 0; i < files.length; i += 1) {
      data.append("files", files[i], files[i].webkitRelativePath || files[i].name);
    }
    var xhr = new XMLHttpRequest();
    lastLoaded = 0;
    lastTotal = 0;
    setActive(true);
    success.hidden = true;
    form.hidden = false;
    progressArea.hidden = false;
    progress.max = 100;
    progress.value = 0;
    progress.textContent = "0%";
    progressDetail.textContent = "Starting upload...";
    status.textContent = "Uploading...";

    xhr.upload.onprogress = function (event) {
      setProgress(event.loaded, event.total, event.lengthComputable);
    };
    xhr.upload.onload = function () {
      progress.max = 100;
      progress.value = 100;
      progress.textContent = "100%";
      progressDetail.textContent = lastTotal > 0 ? formatBytes(lastTotal) + " sent" : "All bytes sent";
      status.textContent = "All bytes sent. Waiting for server processing...";
    };
    xhr.onload = function () {
      setActive(false);
      if (xhr.status >= 200 && xhr.status < 300) {
        progress.max = 100;
        progress.value = 100;
        progress.textContent = "100%";
        progressDetail.textContent = lastTotal > 0 ? formatBytes(lastTotal) + " uploaded" : "Upload complete";
        status.textContent = "Upload complete.";
        successDetail.textContent = files.length + " file(s) uploaded successfully. You can close this page.";
        success.hidden = false;
        form.hidden = true;
        return;
      }
      var message = statusMessage(xhr.status);
      var response = (xhr.responseText || "").trim();
      if (response) message += " " + response.slice(0, 500);
      showError(message);
    };
    xhr.onerror = function () {
      setActive(false);
      showError("Network error. The upload may have completed; check with the operator before retrying.");
    };
    xhr.onabort = function () {
      setActive(false);
      showError("Upload aborted. Check with the operator before retrying.");
    };
    xhr.ontimeout = function () {
      setActive(false);
      showError("The upload timed out. Check with the operator before retrying.");
    };
    try {
      xhr.open("POST", form.action, true);
      xhr.send(data);
    } catch (sendError) {
      setActive(false);
      showError("The upload could not be started. Check the selected files and try again.");
    }
  });

  window.addEventListener("beforeunload", function (event) {
    if (!active) return;
    event.preventDefault();
    event.returnValue = "";
  });
})();
`

var uploadScriptHash = func() string {
	sum := sha256.Sum256([]byte(uploadScript))
	return base64.StdEncoding.EncodeToString(sum[:])
}()

func templateJS(value string) template.JS {
	return template.JS(value)
}

var templates = template.Must(template.New("pages").Parse(`
{{define "download.html"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Private download</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif}body{max-width:52rem;margin:3rem auto;padding:0 1rem;line-height:1.5}main{background:Canvas;color:CanvasText;border:1px solid GrayText;border-radius:.75rem;padding:1.5rem}h1{margin-top:0}ul{padding-left:1.25rem}li{margin:.75rem 0}a{color:LinkText}.meta{color:GrayText;font-size:.9rem}.button{display:inline-block;margin:.5rem .5rem .5rem 0;padding:.55rem .8rem;border:1px solid GrayText;border-radius:.4rem;text-decoration:none}
</style></head><body><main>
<h1>Private download</h1>
<p class="meta">This link expires {{.ExpiresAt}}.</p>
<ul>{{range .Files}}<li><a href="/s/{{$.Token}}/f/{{.Index}}">{{.Name}}</a> <span class="meta">({{.Size}})</span></li>{{end}}</ul>
{{if .Files}}<a class="button" href="/s/{{$.Token}}/archive.zip">Download all as ZIP</a>{{end}}
</main></body></html>{{end}}

{{define "upload.html"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Private upload</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif}body{max-width:42rem;margin:3rem auto;padding:0 1rem;line-height:1.5}main{background:Canvas;color:CanvasText;border:1px solid GrayText;border-radius:.75rem;padding:1.5rem}h1{margin-top:0}label{display:block;font-weight:600;margin:1rem 0 .4rem}input{max-width:100%;box-sizing:border-box}button{margin-top:1rem;padding:.65rem 1rem;font:inherit;cursor:pointer}button:disabled,input:disabled{cursor:wait;opacity:.6}.meta{color:GrayText;font-size:.9rem}.error{border-left:3px solid #b00020;padding-left:.75rem}.success{border-left:3px solid #2e7d32;padding-left:.75rem}progress{width:100%;height:1rem;margin:.5rem 0}[hidden]{display:none!important}
</style></head><body><main>
<h1>Upload files</h1>
<p>Send the requested files using this private link.</p>
<p class="meta">Expires {{.ExpiresAt}}. Maximum {{.MaxFileSize}} per file, {{.MaxFiles}} files, {{.MaxTotal}} total.</p>
<div id="upload-success" class="success" role="status" aria-live="polite" hidden><h2>Upload complete</h2><p id="success-detail"></p></div>
<form id="upload-form" action="/u/{{.Token}}" method="post" enctype="multipart/form-data" aria-describedby="upload-help selection upload-status">
<p id="upload-help" class="meta">Choose individual files or a folder. Overall upload progress is shown when JavaScript is available.</p>
<label for="files">Choose files</label>
<input id="files" name="files" type="file" multiple>
<label for="folder">Or choose a folder</label>
<input id="folder" name="files" type="file" multiple webkitdirectory directory>
<p id="selection" class="meta" role="status" aria-live="polite"></p>
<div id="progress-area" hidden>
<label for="upload-progress">Overall upload progress</label>
<progress id="upload-progress" max="100" value="0">0%</progress>
<p id="progress-detail" class="meta">0 B of 0 B (0%)</p>
</div>
<p id="upload-status" role="status" aria-live="polite" aria-atomic="true"></p>
<p id="upload-error" class="error" role="alert" hidden></p>
<button id="upload-button" type="submit">Upload</button>
</form>
<noscript><p class="meta">JavaScript is disabled. Ordinary file uploads still work, but progress feedback and reliable folder-path preservation require JavaScript.</p></noscript>
<script>{{.UploadScript}}</script>
</main></body></html>{{end}}

{{define "success.html"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Upload complete</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif}body{max-width:42rem;margin:3rem auto;padding:0 1rem;line-height:1.5}main{background:Canvas;color:CanvasText;border:1px solid GrayText;border-radius:.75rem;padding:1.5rem}
</style></head><body><main><h1>Upload complete</h1><p>{{.Count}} file(s) uploaded successfully. You can close this page.</p></main></body></html>{{end}}
`))

func renderHTML(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = templates.ExecuteTemplate(w, name, data)
}
