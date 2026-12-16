package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

// Admin password gate. The password comes from ADMIN_PASSWORD. If it is unset
// the admin area fails closed (locked) rather than open.

const adminCookie = "mescam_admin"

func (a *App) adminToken() string {
	m := hmac.New(sha256.New, []byte(a.config.AdminPassword))
	m.Write([]byte("mescam-admin-v1"))
	return hex.EncodeToString(m.Sum(nil))
}

func isAdminPath(p string) bool {
	if p == "/admin/login" || p == "/admin/logout" {
		return false
	}
	return p == "/admin" || strings.HasPrefix(p, "/admin/") || strings.HasPrefix(p, "/api/admin/")
}

func (a *App) adminAuthed(c echo.Context) bool {
	if a.config.AdminPassword == "" {
		return false
	}
	ck, err := c.Cookie(adminCookie)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(ck.Value), []byte(a.adminToken())) == 1
}

// adminGate is global middleware; it only acts on admin paths.
func (a *App) adminGate(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		p := c.Request().URL.Path
		if !isAdminPath(p) || a.adminAuthed(c) {
			return next(c)
		}
		if strings.HasPrefix(p, "/api/") {
			return c.String(http.StatusUnauthorized, "Admin sign-in required")
		}
		return c.Redirect(http.StatusSeeOther, "/admin/login?next="+url.QueryEscape(c.Request().URL.RequestURI()))
	}
}

func safeNext(n string) string {
	if n == "" || !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.Contains(n, "\\") {
		return "/admin"
	}
	return n
}

var adminLoginTmpl = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width, initial-scale=1.0">
<meta name="robots" content="noindex"><title>Admin sign-in · MESCam</title>
<link rel="icon" href="/static/img/mes-icon-192.png">
<style>
@font-face{font-family:'Spatial';src:url('/static/fonts/KPSpatialTrial-Regular.woff2') format('woff2');font-weight:400;font-display:swap}
@font-face{font-family:'Spatial';src:url('/static/fonts/KPSpatialTrial-Medium.woff2') format('woff2');font-weight:500;font-display:swap}
*{box-sizing:border-box;margin:0}
body{font-family:'Spatial',system-ui,sans-serif;font-feature-settings:'ss02';background:#FBFAF8;color:#1F1F1F;min-height:100vh;-webkit-font-smoothing:antialiased}
header{background:#1F1F1F;padding:12px 16px;display:flex;align-items:center;gap:12px}
header img{height:32px}header span{color:#fff;font-weight:500;font-size:18px;border-left:1px solid rgba(255,255,255,.2);padding-left:12px;font-feature-settings:normal}
main{max-width:400px;margin:64px auto;padding:0 22px}
.card{background:#fff;border:1px solid #E7E5E0;border-radius:10px;padding:30px}
h1{font-size:24px;font-weight:500;letter-spacing:-.025em;margin-bottom:6px;font-feature-settings:normal}
p{color:#6D6A64;font-size:15px;margin-bottom:22px}
label{display:block;font-size:13px;color:#6D6A64;margin-bottom:6px}
input{width:100%;font:inherit;font-size:18px;background:#F7F5F2;border:2px solid transparent;border-radius:7px;padding:12px 14px;outline:none}
input:focus{border-color:#1F1F1F}
button{margin-top:18px;width:100%;font:inherit;font-weight:500;font-size:16px;background:#CE5A2C;color:#fff;border:0;border-radius:8px;padding:14px;cursor:pointer;font-feature-settings:normal}
button:hover{background:#B8481A}
.err{background:#F6E4DE;color:#9C4B32;border-radius:7px;padding:10px 12px;font-size:14px;margin-bottom:16px}
a{display:block;text-align:center;margin-top:18px;color:#6D6A64;font-size:14px}
</style></head><body>
<header><a href="/"><img src="/static/img/mars-logo-white.png" alt="MARS Energy Solutions"></a><span>MESCam</span></header>
<main><div class="card">
<h1>Admin sign-in</h1><p>Enter the admin password to manage projects, workers and templates.</p>
{{if .Error}}<div class="err">{{.Error}}</div>{{end}}
<form method="post" action="/admin/login">
<input type="hidden" name="next" value="{{.Next}}">
<label for="pw">Password</label>
<input id="pw" name="password" type="password" autocomplete="current-password" autofocus required>
<button type="submit">Sign in</button>
</form></div><a href="/">Back to projects</a></main></body></html>`))

func (a *App) AdminLoginPage(c echo.Context) error {
	if a.adminAuthed(c) {
		return c.Redirect(http.StatusSeeOther, safeNext(c.QueryParam("next")))
	}
	c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
	return adminLoginTmpl.Execute(c.Response(), map[string]string{"Next": safeNext(c.QueryParam("next"))})
}

func (a *App) AdminLoginSubmit(c echo.Context) error {
	next := safeNext(c.FormValue("next"))
	pw := c.FormValue("password")
	if a.config.AdminPassword == "" || subtle.ConstantTimeCompare([]byte(pw), []byte(a.config.AdminPassword)) != 1 {
		time.Sleep(500 * time.Millisecond) // slow down guessing
		c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
		c.Response().WriteHeader(http.StatusUnauthorized)
		msg := "That password is not correct."
		if a.config.AdminPassword == "" {
			msg = "Admin is locked: no admin password is configured on the server."
		}
		return adminLoginTmpl.Execute(c.Response(), map[string]string{"Next": next, "Error": msg})
	}
	c.SetCookie(&http.Cookie{
		Name: adminCookie, Value: a.adminToken(), Path: "/",
		HttpOnly: true, Secure: strings.HasPrefix(a.config.BaseURL, "https://"),
		SameSite: http.SameSiteLaxMode, MaxAge: 60 * 60 * 24 * 30,
	})
	return c.Redirect(http.StatusSeeOther, next)
}

func (a *App) AdminLogout(c echo.Context) error {
	c.SetCookie(&http.Cookie{Name: adminCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	return c.Redirect(http.StatusSeeOther, "/")
}
