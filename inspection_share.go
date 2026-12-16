package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// ─── Share Token DB Methods ───────────────────────────────────────

// AddShareTokenColumn adds share_token to inspections if it doesn't exist.
// Safe to run at startup — postgres ADD COLUMN IF NOT EXISTS is idempotent.
func (db *DB) AddShareTokenColumn(ctx context.Context) error {
	_, err := db.pool.Exec(ctx,
		`ALTER TABLE inspections ADD COLUMN IF NOT EXISTS share_token VARCHAR(100) UNIQUE`)
	return err
}

// GetOrCreateShareToken returns the existing share token for an inspection, or generates one.
func (db *DB) GetOrCreateShareToken(ctx context.Context, inspectionID int) (string, error) {
	var token *string
	err := db.pool.QueryRow(ctx,
		`SELECT share_token FROM inspections WHERE id = $1`, inspectionID,
	).Scan(&token)
	if err != nil {
		return "", fmt.Errorf("get inspection: %w", err)
	}
	if token != nil && *token != "" {
		return *token, nil
	}

	// Generate fresh token
	t := uuid.New().String()
	_, err = db.pool.Exec(ctx,
		`UPDATE inspections SET share_token = $1 WHERE id = $2`, t, inspectionID)
	if err != nil {
		return "", fmt.Errorf("set share token: %w", err)
	}
	return t, nil
}

// GetInspectionByShareToken looks up a full inspection checklist by share token.
func (db *DB) GetInspectionByShareToken(ctx context.Context, token string) (*InspectionChecklist, error) {
	var id int
	err := db.pool.QueryRow(ctx,
		`SELECT id FROM inspections WHERE share_token = $1`, token,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("token not found: %w", err)
	}
	return db.GetInspectionChecklist(ctx, id)
}

// ─── Read-only Item Rendering ─────────────────────────────────────

// renderShareItemHTML produces a read-only card for one checklist item (share page).
func renderShareItemHTML(item InspectionChecklistItem, photos []InspectionPhoto) string {
	statusHTML := `<span class="text-[11px] text-gray-400">— Unchecked</span>`
	borderClass := "border-gray-100"
	if item.Status != nil {
		switch *item.Status {
		case ItemStatusPass:
			statusHTML = `<span class="inline-flex items-center gap-1 px-2 py-0.5 text-xs font-bold text-green-700 bg-green-100 rounded-full">✓ Pass</span>`
			borderClass = "border-green-200 bg-green-50/30"
		case ItemStatusFail:
			statusHTML = `<span class="inline-flex items-center gap-1 px-2 py-0.5 text-xs font-bold text-red-700 bg-red-100 rounded-full">✗ Fail</span>`
			borderClass = "border-red-200 bg-red-50/30"
		case ItemStatusNeedsAttention:
			statusHTML = `<span class="inline-flex items-center gap-1 px-2 py-0.5 text-xs font-bold text-amber-700 bg-amber-100 rounded-full">⚠ Attention</span>`
			borderClass = "border-amber-200 bg-amber-50/30"
		case ItemStatusNA:
			statusHTML = `<span class="inline-flex items-center gap-1 px-2 py-0.5 text-xs font-bold text-gray-600 bg-gray-100 rounded-full">N/A</span>`
			borderClass = "border-gray-200 bg-gray-50"
		}
	}

	descHTML := ""
	if item.Description != nil && *item.Description != "" {
		descHTML = fmt.Sprintf(`<p class="text-xs text-gray-400 mt-0.5">%s</p>`, escapeHTML(*item.Description))
	}

	notesHTML := ""
	if item.ResponseNotes != nil && *item.ResponseNotes != "" {
		notesHTML = fmt.Sprintf(`<div class="mt-1.5 text-xs text-gray-500 italic bg-gray-50 rounded px-2 py-1">%s</div>`, escapeHTML(*item.ResponseNotes))
	}

	adhocHTML := ""
	if item.IsAdhoc {
		adhocHTML = `<span class="text-[10px] text-indigo-600 bg-indigo-50 rounded-full px-2 py-0.5 font-medium ml-1">+ Ad-hoc</span>`
	}

	// Photo strip (thumbnails open in lightbox)
	photosHTML := ""
	if len(photos) > 0 {
		galleryID := fmt.Sprintf("sg-%d", item.ItemID)
		if item.IsAdhoc {
			galleryID = fmt.Sprintf("sg-adhoc-%d", item.ItemID)
		}
		var ph strings.Builder
		ph.WriteString(fmt.Sprintf(`<div id="%s" class="flex flex-wrap gap-2 mt-2">`, galleryID))
		for _, p := range photos {
			ph.WriteString(fmt.Sprintf(
				`<button type="button" onclick="openShareLightbox(%d, '%s')" data-photo-id="%d"
					class="flex-shrink-0 rounded-lg overflow-hidden border border-gray-200 hover:border-mes-primary focus:outline-none focus:ring-2 focus:ring-mes-primary/50 transition-colors">
					<img src="/api/inspections/photos/%d/thumb" alt="Photo" loading="lazy" class="w-16 h-16 object-cover"/>
				</button>`,
				p.ID, galleryID, p.ID, p.ID,
			))
		}
		ph.WriteString(`</div>`)
		photosHTML = ph.String()
	}

	return fmt.Sprintf(`
		<div class="border rounded-xl p-3 %s">
			<div class="flex items-start justify-between gap-2">
				<div class="flex-1 min-w-0">
					<span class="text-sm font-medium text-mes-ink">%s</span>%s
					%s
					%s
				</div>
				<div class="flex-shrink-0 mt-0.5">%s</div>
			</div>
			%s
		</div>`,
		borderClass,
		escapeHTML(item.Label), adhocHTML,
		descHTML,
		notesHTML,
		statusHTML,
		photosHTML,
	)
}

// ─── Print HTML Rendering ─────────────────────────────────────────

// renderPrintHTML builds a complete standalone HTML page for browser print-to-PDF.
// renderPrintHTML builds a standalone, print-ready report in the MARS style.
// It leads with photo coverage: which required shots were captured, which are
// missing (the "send someone back" list), and which were marked N/A.
func renderPrintHTML(checklist *InspectionChecklist, photosByItem *PhotosByItemResult, host, templateName string) string {
	insp := checklist.Inspection
	stats := checklist.Stats

	createdAt := insp.CreatedAt.Format("January 2, 2006")
	completedLine := ""
	if insp.CompletedAt != nil {
		completedLine = fmt.Sprintf(`<div><span>Completed</span>%s</div>`, insp.CompletedAt.Format("Jan 2, 2006 3:04 PM"))
	}
	statusLabel := map[string]string{"completed": "Completed", "in_progress": "In progress", "draft": "Draft"}[insp.Status]
	if statusLabel == "" {
		statusLabel = insp.Status
	}
	if templateName == "" {
		templateName = "Inspection"
	}

	photosFor := func(item InspectionChecklistItem) []InspectionPhoto {
		if item.IsAdhoc {
			return photosByItem.ByAdhocItemID[item.ItemID]
		}
		return photosByItem.ByItemID[item.ItemID]
	}

	// Coverage
	required, captured, naCount, totalPhotos := 0, 0, 0, 0
	type miss struct{ cat, label, desc string }
	var missing []miss
	var flagged []miss
	for _, cat := range checklist.Categories {
		for _, item := range cat.Items {
			ph := photosFor(item)
			totalPhotos += len(ph)
			isNA := item.Status != nil && *item.Status == ItemStatusNA
			if item.Status != nil && (*item.Status == ItemStatusFail || *item.Status == ItemStatusNeedsAttention) {
				d := ""
				if item.ResponseNotes != nil {
					d = *item.ResponseNotes
				}
				flagged = append(flagged, miss{cat.Name, item.Label, d})
			}
			if !item.RequirePhoto {
				continue
			}
			if isNA {
				naCount++
				continue
			}
			required++
			if len(ph) > 0 {
				captured++
			} else {
				d := ""
				if item.Description != nil {
					d = *item.Description
				}
				missing = append(missing, miss{cat.Name, item.Label, d})
			}
		}
	}
	coveragePct := 100
	if required > 0 {
		coveragePct = captured * 100 / required
	}

	var missSB strings.Builder
	if len(missing) == 0 {
		if required > 0 {
			missSB.WriteString(`<p class="ok">Every required shot has at least one photo.</p>`)
		}
	} else {
		missSB.WriteString(`<table class="miss"><thead><tr><th>Scene</th><th>Shot</th><th>What it needs</th></tr></thead><tbody>`)
		for _, m := range missing {
			missSB.WriteString(fmt.Sprintf(`<tr><td>%s</td><td class="b">%s</td><td>%s</td></tr>`,
				escapeHTML(m.cat), escapeHTML(m.label), escapeHTML(m.desc)))
		}
		missSB.WriteString(`</tbody></table>`)
	}
	missingBlock := ""
	if required > 0 {
		missingBlock = fmt.Sprintf(`<section><div class="eyebrow">Missing shots</div><h2>%d still needed</h2>%s</section>`, len(missing), missSB.String())
	}

	flaggedBlock := ""
	if len(flagged) > 0 {
		var fb strings.Builder
		fb.WriteString(`<table class="miss"><thead><tr><th>Section</th><th>Item</th><th>Notes</th></tr></thead><tbody>`)
		for _, f := range flagged {
			fb.WriteString(fmt.Sprintf(`<tr><td>%s</td><td class="b">%s</td><td>%s</td></tr>`,
				escapeHTML(f.cat), escapeHTML(f.label), escapeHTML(f.desc)))
		}
		fb.WriteString(`</tbody></table>`)
		flaggedBlock = fmt.Sprintf(`<section><div class="eyebrow">Open issues</div><h2>%d flagged fail or attention</h2>%s</section>`, len(flagged), fb.String())
	}

	// Detail by scene
	var catSB strings.Builder
	for _, cat := range checklist.Categories {
		got, need := 0, 0
		for _, item := range cat.Items {
			if item.RequirePhoto && !(item.Status != nil && *item.Status == ItemStatusNA) {
				need++
				if len(photosFor(item)) > 0 {
					got++
				}
			}
		}
		count := ""
		if need > 0 {
			count = fmt.Sprintf(`<span class="count">%d / %d shots</span>`, got, need)
		}
		catSB.WriteString(fmt.Sprintf(`<div class="category"><div class="cat-head"><h3>%s</h3>%s</div><div class="items">`, escapeHTML(cat.Name), count))
		for _, item := range cat.Items {
			catSB.WriteString(renderPrintItem(item, photosFor(item)))
		}
		catSB.WriteString(`</div></div>`)
	}

	coverageBlock := ""
	if required > 0 || naCount > 0 {
		coverageBlock = fmt.Sprintf(`
<div class="hero">
  <div class="hero-main"><div class="big">%d%%</div><div class="lbl">Photo coverage</div></div>
  <div class="hero-stat"><div class="n">%d</div><div class="lbl">Shots captured</div></div>
  <div class="hero-stat"><div class="n">%d</div><div class="lbl">Shots missing</div></div>
  <div class="hero-stat"><div class="n">%d</div><div class="lbl">Not present (N/A)</div></div>
  <div class="hero-stat"><div class="n">%d</div><div class="lbl">Photos total</div></div>
</div>`, coveragePct, captured, len(missing), naCount, totalPhotos)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>%s · %s</title>
<style>
@font-face{font-family:'Spatial';src:url('/static/fonts/KPSpatialTrial-Regular.woff2') format('woff2');font-weight:400;font-display:swap}
@font-face{font-family:'Spatial';src:url('/static/fonts/KPSpatialTrial-Medium.woff2') format('woff2');font-weight:500;font-display:swap}
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:'Spatial',system-ui,sans-serif;font-feature-settings:'ss02';font-size:13px;line-height:1.45;color:#1F1F1F;background:#fff;padding:32px;max-width:900px;margin:0 auto;-webkit-font-smoothing:antialiased}
h1,h2,h3,.b,.big,.n{font-weight:500;font-feature-settings:normal}
.no-print{margin-bottom:24px;display:flex;gap:8px}
@media print{.no-print{display:none!important}body{padding:0}@page{margin:0.5in}}
.print-btn{display:inline-flex;align-items:center;gap:6px;padding:10px 18px;background:#1F1F1F;color:#fff;border:none;border-radius:8px;font:inherit;font-weight:500;cursor:pointer}
.print-btn.secondary{background:#fff;color:#1F1F1F;border:1px solid #E7E5E0;text-decoration:none}
.top{display:flex;align-items:center;justify-content:space-between;padding-bottom:16px;border-bottom:1px solid #1F1F1F;margin-bottom:20px}
.top img{height:28px}
.top .doc{font-size:13px;color:#6D6A64}
.eyebrow{font-size:13px;font-weight:500;color:#CE5A2C;margin-bottom:4px}
h1{font-size:34px;letter-spacing:-.03em;line-height:1.04}
.meta{display:grid;grid-template-columns:repeat(4,1fr);gap:10px;margin:18px 0 24px}
.meta div{background:#F7F5F2;border-radius:7px;padding:10px 12px;font-size:14px}
.meta span{display:block;font-size:12px;color:#6D6A64}
.hero{display:flex;gap:10px;margin-bottom:28px;flex-wrap:wrap;page-break-inside:avoid}
.hero-main{background:linear-gradient(155deg,#2a2a2d,#1a1a1c);color:#fff;border-radius:10px;padding:18px 22px;min-width:170px}
.hero-main .big{font-size:44px;letter-spacing:-.04em;line-height:1}
.hero-main .lbl{color:#CBC8C2}
.hero-stat{border:1px solid #E7E5E0;border-radius:10px;padding:18px 16px;flex:1;min-width:110px}
.hero-stat .n{font-size:26px;letter-spacing:-.03em;line-height:1}
.lbl{font-size:12px;color:#6D6A64;margin-top:6px}
section{margin-bottom:28px;page-break-inside:avoid}
h2{font-size:24px;letter-spacing:-.025em;margin-bottom:12px}
.ok{background:#DFEDD2;color:#2F6A43;border-radius:7px;padding:10px 12px}
table.miss{width:100%%;border-collapse:collapse;font-size:12.5px}
table.miss th{text-align:left;font-weight:500;color:#6D6A64;font-size:12px;border-bottom:1px solid #1F1F1F;padding:6px 8px}
table.miss td{border-bottom:1px solid #E7E5E0;padding:7px 8px;vertical-align:top}
.statsline{display:flex;gap:16px;font-size:12px;color:#6D6A64;margin:-4px 0 18px}
.category{margin-bottom:22px}
.cat-head{display:flex;justify-content:space-between;align-items:baseline;border-bottom:1px solid #1F1F1F;padding-bottom:6px;margin-bottom:10px}
.cat-head h3{font-size:20px;letter-spacing:-.02em}
.count{font-size:12px;color:#6D6A64}
.items{display:flex;flex-direction:column;gap:8px}
.item{border:1px solid #E7E5E0;border-radius:10px;padding:12px 14px;page-break-inside:avoid}
.item.missing{border-color:#E7C3B4;background:#FBF3EF}
.item.na{background:#F7F5F2}
.item-row{display:flex;align-items:flex-start;justify-content:space-between;gap:10px}
.item-label{font-weight:500;font-size:14px;font-feature-settings:normal}
.item-desc{font-size:12px;color:#6D6A64;margin-top:2px}
.item-notes{font-size:12px;background:#F7F5F2;border-radius:6px;padding:5px 9px;margin-top:6px}
.pills{display:flex;gap:6px;flex-shrink:0;flex-wrap:wrap;justify-content:flex-end}
.pill{font-size:12px;font-weight:500;padding:3px 10px;border-radius:6px;white-space:nowrap;font-feature-settings:normal}
.p-pass{color:#2F6A43;background:#DFEDD2}.p-fail{color:#9C4B32;background:#F6E4DE}.p-attn{color:#8A5A12;background:#F7EBD3}
.p-na{color:#1F1F1F;background:#E7E5E0}.p-none{color:#9A968F;background:#F7F5F2}
.p-photos{color:#1F1F1F;background:#DCE8EC}.p-missing{color:#9C4B32;background:#F6E4DE}.p-adhoc{color:#1F1F1F;background:#F7F5F2}
.photos{display:grid;grid-template-columns:repeat(auto-fill,minmax(130px,1fr));gap:6px;margin-top:10px}
.photos a{display:block}
.photos img{width:100%%;aspect-ratio:4/3;object-fit:cover;border-radius:6px;border:1px solid #E7E5E0;display:block}
.report-footer{margin-top:32px;padding-top:12px;border-top:1px solid #E7E5E0;font-size:11px;color:#9A968F;display:flex;justify-content:space-between;flex-wrap:wrap;gap:8px}
</style>
</head>
<body>
<div class="no-print">
  <button class="print-btn" onclick="window.print()">Print / Save as PDF</button>
  <a class="print-btn secondary" href="/inspection/%d">Back to inspection</a>
</div>
<div class="top"><img src="/static/img/mars-logo-dark.png" alt="MARS Energy Solutions"><div class="doc">MESCam report</div></div>
<div class="eyebrow">%s</div>
<h1>%s</h1>
<div class="meta">
  <div><span>Walked by</span>%s</div>
  <div><span>Started</span>%s</div>
  <div><span>Status</span>%s</div>
  %s
</div>
%s
<div class="statsline"><span>%d items</span><span>%d pass</span><span>%d fail</span><span>%d attention</span><span>%d N/A</span><span>%d%% answered</span></div>
%s
%s
<section style="page-break-inside:auto"><div class="eyebrow">Detail</div><h2>By section</h2>%s</section>
<div class="report-footer">
  <span>MARS Energy Solutions · MESCam · %s</span>
  <span>https://%s/inspection/%d</span>
</div>
</body></html>`,
		escapeHTML(insp.PropertyName), escapeHTML(templateName),
		insp.ID,
		escapeHTML(templateName),
		escapeHTML(insp.PropertyName),
		escapeHTML(insp.InspectorName),
		createdAt,
		statusLabel,
		completedLine,
		coverageBlock,
		stats.Total, stats.Passed, stats.Failed, stats.NeedsAttention, stats.NotApplicable, stats.ProgressPct,
		missingBlock,
		flaggedBlock,
		catSB.String(),
		createdAt,
		host, insp.ID,
	)
}

// renderPrintItem produces one item row for the print page (plain HTML, no Tailwind).
func renderPrintItem(item InspectionChecklistItem, photos []InspectionPhoto) string {
	itemClass := ""
	status := `<span class="pill p-none">Not answered</span>`
	isNA := false
	if item.Status != nil {
		switch *item.Status {
		case ItemStatusPass:
			status = `<span class="pill p-pass">Pass</span>`
		case ItemStatusFail:
			status = `<span class="pill p-fail">Fail</span>`
		case ItemStatusNeedsAttention:
			status = `<span class="pill p-attn">Attention</span>`
		case ItemStatusNA:
			status = `<span class="pill p-na">N/A</span>`
			isNA = true
			itemClass = "na"
		}
	}

	photoPill := ""
	if len(photos) > 0 {
		photoPill = fmt.Sprintf(`<span class="pill p-photos">%d photo%s</span>`, len(photos), map[bool]string{true: "", false: "s"}[len(photos) == 1])
	} else if item.RequirePhoto && !isNA {
		photoPill = `<span class="pill p-missing">Photo missing</span>`
		itemClass = "missing"
	}

	adhoc := ""
	if item.IsAdhoc {
		adhoc = `<span class="pill p-adhoc">Added on site</span>`
	}

	desc := ""
	if item.Description != nil && *item.Description != "" {
		desc = fmt.Sprintf(`<div class="item-desc">%s</div>`, escapeHTML(*item.Description))
	}

	notes := ""
	if item.ResponseNotes != nil && *item.ResponseNotes != "" {
		notes = fmt.Sprintf(`<div class="item-notes">%s</div>`, escapeHTML(*item.ResponseNotes))
	}

	photosHTML := ""
	if len(photos) > 0 {
		var ph strings.Builder
		ph.WriteString(`<div class="photos">`)
		for _, p := range photos {
			ph.WriteString(fmt.Sprintf(`<a href="/api/inspections/photos/%d" target="_blank"><img src="/api/inspections/photos/%d/thumb" alt="" loading="lazy"/></a>`, p.ID, p.ID))
		}
		ph.WriteString(`</div>`)
		photosHTML = ph.String()
	}

	return fmt.Sprintf(`
	<div class="item %s">
	  <div class="item-row">
	    <div style="flex:1">
	      <div class="item-label">%s</div>
	      %s
	    </div>
	    <div class="pills">%s%s%s</div>
	  </div>
	  %s%s
	</div>`,
		itemClass,
		escapeHTML(item.Label),
		desc,
		adhoc, photoPill, status,
		notes,
		photosHTML,
	)
}
