package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

// ─── Photo map: every geotagged photo on a satellite map, as thumbnails ──

type mapPin struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Thumb   string  `json:"thumb"`
	Full    string  `json:"full"`
	Title   string  `json:"title"`
	Sub     string  `json:"sub"`
	Caption string  `json:"caption,omitempty"`
}

func validGeo(lat, lng *float64) bool {
	if lat == nil || lng == nil {
		return false
	}
	a, b := *lat, *lng
	if math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || math.IsInf(b, 0) {
		return false
	}
	if a < -90 || a > 90 || b < -180 || b > 180 || (a == 0 && b == 0) {
		return false
	}
	return true
}

// fillGeoFromForm uses the phone's location (sent by the page as lat/lng form
// fields) when the photo itself carries no GPS, which is common for browser
// uploads: iOS and Android often strip location from shared photos.
func fillGeoFromForm(c echo.Context, ex *EXIFData) {
	if ex == nil || validGeo(ex.Lat, ex.Lng) {
		return
	}
	ex.Lat, ex.Lng = nil, nil
	lat, err1 := strconv.ParseFloat(c.FormValue("lat"), 64)
	lng, err2 := strconv.ParseFloat(c.FormValue("lng"), 64)
	if err1 == nil && err2 == nil && validGeo(&lat, &lng) {
		ex.Lat, ex.Lng = &lat, &lng
	}
}

func deref0(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a *App) inspectionPins(ctx context.Context, inspectionID int, withInspName bool) (pins []mapPin, total int) {
	photos, err := a.db.GetInspectionPhotos(ctx, inspectionID)
	if err != nil {
		return nil, 0
	}
	labels := map[int]string{}
	tmplName := ""
	if cl, err := a.db.GetInspectionChecklist(ctx, inspectionID); err == nil {
		for _, cat := range cl.Categories {
			for _, it := range cat.Items {
				labels[it.ItemID] = it.Label
			}
		}
		if cl.Inspection.TemplateID != nil {
			if t, err := a.db.GetInspectionTemplateByID(ctx, *cl.Inspection.TemplateID); err == nil && t != nil {
				tmplName = t.Name
			}
		}
	}
	for _, p := range photos {
		total++
		if !validGeo(p.Lat, p.Lng) {
			continue
		}
		title := "Inspection photo"
		if p.ItemID != nil && labels[*p.ItemID] != "" {
			title = labels[*p.ItemID]
		} else if p.AdhocItemID != nil {
			title = "Added on site"
		}
		sub := p.CreatedAt.Local().Format("Jan 2, 3:04 PM")
		if withInspName && tmplName != "" {
			sub = tmplName + " · " + sub
		}
		pins = append(pins, mapPin{
			Lat: *p.Lat, Lng: *p.Lng,
			Thumb:   fmt.Sprintf("/api/inspections/photos/%d/thumb", p.ID),
			Full:    fmt.Sprintf("/api/inspections/photos/%d", p.ID),
			Title:   title,
			Sub:     sub,
			Caption: deref0(p.Caption),
		})
	}
	return pins, total
}

// GET /p/:slug/map — project photos plus photos from this project's inspections.
func (a *App) ProjectMapPage(c echo.Context) error {
	ctx := c.Request().Context()
	project, err := a.db.GetProjectBySlug(ctx, c.Param("slug"))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "Project not found")
	}
	var pins []mapPin
	total := 0
	photos, _ := a.db.GetPhotosForProject(ctx, project.ID)
	for _, p := range photos {
		total++
		if !validGeo(p.Lat, p.Lng) {
			continue
		}
		when := p.UploadedAt
		if p.TakenAt != nil {
			when = *p.TakenAt
		}
		who := p.DisplayName()
		if who == "Unknown" {
			who = ""
		}
		sub := when.Local().Format("Jan 2, 3:04 PM")
		if who != "" {
			sub = who + " · " + sub
		}
		title := "Project photo"
		if p.Tag != nil && *p.Tag != "" {
			title = strings.ToUpper((*p.Tag)[:1]) + (*p.Tag)[1:]
		}
		pins = append(pins, mapPin{
			Lat: *p.Lat, Lng: *p.Lng,
			Thumb:   "/media/thumb/" + project.Slug + "/" + p.Filename,
			Full:    "/media/photo/" + project.Slug + "/" + p.Filename,
			Title:   title,
			Sub:     sub,
			Caption: deref0(p.Caption),
		})
	}
	for _, s := range a.listInspectionSummaries(ctx) {
		if s.PropertyID == project.ID {
			ip, n := a.inspectionPins(ctx, s.ID, true)
			pins = append(pins, ip...)
			total += n
		}
	}
	return renderPhotoMap(c, project.Name, "Project photo map", "/p/"+project.Slug, pins, total)
}

// GET /inspection/:id/map
func (a *App) InspectionMapPage(c echo.Context) error {
	ctx := c.Request().Context()
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid id")
	}
	cl, err := a.db.GetInspectionChecklist(ctx, id)
	if err != nil {
		log.Printf("inspection map: %v", err)
		return echo.NewHTTPError(http.StatusNotFound, "Inspection not found")
	}
	eyebrow := "Inspection photo map"
	if cl.Inspection.TemplateID != nil {
		if t, err := a.db.GetInspectionTemplateByID(ctx, *cl.Inspection.TemplateID); err == nil && t != nil {
			eyebrow = t.Name
		}
	}
	pins, total := a.inspectionPins(ctx, id, false)
	return renderPhotoMap(c, cl.Inspection.PropertyName, eyebrow, fmt.Sprintf("/inspection/%d", id), pins, total)
}

var photoMapTmpl = template.Must(template.New("map").Parse(`<!DOCTYPE html>
<html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover"><meta name="theme-color" content="#1F1F1F"><meta name="apple-mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">
<title>{{.Title}} · Photo map · MESCam</title>
<link rel="icon" href="/static/img/mes-icon-192.png">
<link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css">
<link rel="stylesheet" href="https://unpkg.com/leaflet.markercluster@1.5.3/dist/MarkerCluster.css">
<style>
@font-face{font-family:"KP Spatial";src:url(/static/fonts/KPSpatialTrial-Regular.woff2) format("woff2");font-weight:400}
@font-face{font-family:"KP Spatial";src:url(/static/fonts/KPSpatialTrial-Medium.woff2) format("woff2");font-weight:500}
*{box-sizing:border-box}html,body{margin:0;height:100%;font-family:"KP Spatial",system-ui,sans-serif;color:#1F1F1F;background:#1F1F1F;-webkit-tap-highlight-color:transparent;overscroll-behavior:none}
header{position:fixed;top:0;left:0;right:0;z-index:1000;background:#1F1F1F;color:#fff;display:flex;align-items:center;gap:12px;padding:calc(8px + env(safe-area-inset-top)) 22px 8px;min-height:calc(52px + env(safe-area-inset-top))}
header a.back{color:#fff;text-decoration:none;font-size:16px;white-space:nowrap;display:flex;align-items:center;gap:2px;margin-left:-6px}
header .t{flex:1;min-width:0}header .e{font-size:12px;color:rgba(255,255,255,.6)}
header .n{font-size:16px;font-weight:500;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
header .c{font-size:12px;color:rgba(255,255,255,.6);white-space:nowrap}
#map{position:absolute;top:calc(52px + env(safe-area-inset-top));left:0;right:0;bottom:0}.leaflet-bottom{margin-bottom:env(safe-area-inset-bottom)}
.pin{width:46px;height:46px;border-radius:8px;border:2px solid #fff;box-shadow:0 1px 4px rgba(0,0,0,.45);background:#ddd center/cover no-repeat}

.cl{width:52px;height:52px;border-radius:10px;border:2px solid #fff;box-shadow:0 1px 4px rgba(0,0,0,.45);background:#1F1F1F center/cover no-repeat;position:relative}
.cl span{position:absolute;right:-8px;top:-8px;min-width:22px;height:22px;border-radius:11px;background:#1F1F1F;color:#fff;font:500 12px/22px "KP Spatial",system-ui;text-align:center;padding:0 6px;border:2px solid #fff}
.leaflet-popup-content{margin:10px;width:240px!important;font-family:"KP Spatial",system-ui}
.leaflet-popup-content img{width:100%;border-radius:6px;display:block;margin-bottom:8px}
.pt{font-size:14px;font-weight:500}.ps{font-size:12px;color:#6B665E;margin-top:2px}.pc{font-size:13px;margin-top:6px}
.pl{display:inline-block;margin-top:8px;font-size:12px;color:#1F1F1F}
.empty{position:absolute;top:50%;left:50%;transform:translate(-50%,-50%);z-index:900;background:#fff;border-radius:12px;padding:20px 22px;max-width:320px;text-align:center;border:1px solid #E7E5E0;font-size:14px;line-height:1.5}
.empty b{display:block;font-size:16px;font-weight:500;margin-bottom:6px}
</style></head><body>
<header>
  <a class="back" href="{{.Back}}"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 5l-7 7 7 7"/></svg>Back</a>
  <div class="t"><div class="e">{{.Eyebrow}}</div><div class="n">{{.Title}}</div></div>
  <div class="c">{{.Located}} of {{.Total}} located</div>
</header>
<div id="map"></div>
{{if eq .Located 0}}<div class="empty"><b>No photo locations yet</b>{{if .Total}}None of these {{.Total}} photos carry a location.{{else}}No photos have been taken yet.{{end}} New photos taken in MESCam with location allowed will appear here.</div>{{end}}
<script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script>
<script src="https://unpkg.com/leaflet.markercluster@1.5.3/dist/leaflet.markercluster.js"></script>
{{if .GoogleKey}}<script src="https://maps.googleapis.com/maps/api/js?key={{.GoogleKey}}&v=weekly"></script>
<script src="https://unpkg.com/leaflet.gridlayer.googlemutant@0.14.1/dist/Leaflet.GoogleMutant.js"></script>{{end}}
<script>
var PINS = {{.PinsJSON}};
var GKEY = {{.GoogleKey}}, MBTOKEN = {{.MapboxToken}};
var esri = L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', {maxZoom: 22, maxNativeZoom: 19, attribution: 'Imagery &copy; Esri'});
var street = L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {maxZoom: 22, maxNativeZoom: 19, attribution: '&copy; OpenStreetMap'});
var base = {}, first;
if (GKEY && L.gridLayer.googleMutant) {
  first = L.gridLayer.googleMutant({type: 'satellite', maxZoom: 22});
  base['Satellite (Google)'] = first;
  base['Hybrid (Google)'] = L.gridLayer.googleMutant({type: 'hybrid', maxZoom: 22});
  base['Street (Google)'] = L.gridLayer.googleMutant({type: 'roadmap', maxZoom: 22});
} else if (MBTOKEN) {
  first = L.tileLayer('https://api.mapbox.com/v4/mapbox.satellite/{z}/{x}/{y}@2x.jpg90?access_token=' + MBTOKEN,
    {tileSize: 512, zoomOffset: -1, maxZoom: 22, maxNativeZoom: 21, attribution: '&copy; Mapbox &copy; Maxar'});
  base['Satellite (Mapbox)'] = first;
  base['Satellite (Esri)'] = esri;
  base['Street'] = street;
} else {
  first = esri; base['Satellite'] = esri; base['Street'] = street;
}
var map = L.map('map', {layers: [first], zoomControl: true, maxZoom: 22}).setView([39.8, -98.6], 4);
L.control.layers(base, null, {position: 'topright'}).addTo(map);
function esc(s){return String(s||'').replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c];});}
var group = L.markerClusterGroup({maxClusterRadius: 50, showCoverageOnHover: false, spiderfyOnMaxZoom: true,
  iconCreateFunction: function(cl){ var m = cl.getAllChildMarkers()[0];
    return L.divIcon({className:'', html:'<div class="cl" style="background-image:url(\''+m.options.thumb+'\')"><span>'+cl.getChildCount()+'</span></div>', iconSize:[52,52], iconAnchor:[26,26]}); }});
PINS.forEach(function(p){
  var m = L.marker([p.lat, p.lng], {thumb: p.thumb, icon: L.divIcon({className:'', html:'<div class="pin" style="background-image:url(\''+p.thumb+'\')"></div>', iconSize:[46,46], iconAnchor:[23,23]})});
  m.bindPopup('<a href="'+p.full+'" target="_blank"><img src="'+p.thumb+'" alt=""></a><div class="pt">'+esc(p.title)+'</div><div class="ps">'+esc(p.sub)+'</div>'+(p.caption?'<div class="pc">'+esc(p.caption)+'</div>':'')+'<a class="pl" href="'+p.full+'" target="_blank">Open full photo</a>');
  group.addLayer(m);
});
map.addLayer(group);
if (PINS.length) map.fitBounds(group.getBounds(), {padding: [40, 40], maxZoom: 19});
</script>
</body></html>`))

func renderPhotoMap(c echo.Context, title, eyebrow, back string, pins []mapPin, total int) error {
	if pins == nil {
		pins = []mapPin{}
	}
	js, _ := json.Marshal(pins)
	var b strings.Builder
	err := photoMapTmpl.Execute(&b, map[string]interface{}{
		"Title": title, "Eyebrow": eyebrow, "Back": back,
		"Located": len(pins), "Total": total,
		"PinsJSON": template.JS(js),
		"GoogleKey":   os.Getenv("GOOGLE_MAPS_API_KEY"),
		"MapboxToken": os.Getenv("MAPBOX_TOKEN"),
	})
	if err != nil {
		return err
	}
	return c.HTML(http.StatusOK, b.String())
}
