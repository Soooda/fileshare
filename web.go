package main

import (
	"html/template"
	"net/http"
)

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
{{if .Files}}<a class="button" href="/s/{{.Token}}/archive.zip">Download all as ZIP</a>{{end}}
</main></body></html>{{end}}

{{define "upload.html"}}<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Private upload</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif}body{max-width:42rem;margin:3rem auto;padding:0 1rem;line-height:1.5}main{background:Canvas;color:CanvasText;border:1px solid GrayText;border-radius:.75rem;padding:1.5rem}h1{margin-top:0}label{display:block;font-weight:600;margin:1rem 0 .4rem}input{max-width:100%;box-sizing:border-box}button{margin-top:1rem;padding:.65rem 1rem;font:inherit;cursor:pointer}.meta{color:GrayText;font-size:.9rem}
</style></head><body><main>
<h1>Upload files</h1>
<p>Send the requested files using this private link.</p>
<p class="meta">Expires {{.ExpiresAt}}. Maximum {{.MaxFileSize}} per file, {{.MaxFiles}} files, {{.MaxTotal}} total.</p>
<form action="/u/{{.Token}}" method="post" enctype="multipart/form-data">
<label for="files">Choose files</label>
<input id="files" name="files" type="file" multiple required>
<button type="submit">Upload</button>
</form>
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
