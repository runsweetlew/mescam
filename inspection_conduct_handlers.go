package main

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

// ─── Create Inspection (from wizard) ────────────────────────────

// POST /api/inspections/create — creates a new inspection and redirects to the conduct page.
func (a *App) CreateInspectionHandler(c echo.Context) error {
	ctx := c.Request().Context()

	templateIDStr := c.FormValue("template_id")
	propertyIDStr := c.FormValue("property_id")
	propertyName := c.FormValue("property_name")
	buildingIDStr := c.FormValue("building_id")
	unitIDStr := c.FormValue("unit_id")
	notes := c.FormValue("notes")

	propertyID, _ := strconv.Atoi(propertyIDStr)

	var templateID *int
	if tid, err := strconv.Atoi(templateIDStr); err == nil && tid > 0 {
		templateID = &tid
	}

	var buildingID *int
	if bid, err := strconv.Atoi(buildingIDStr); err == nil && bid > 0 {
		buildingID = &bid
	}

	var unitID *int
	if uid, err := strconv.Atoi(unitIDStr); err == nil && uid > 0 {
		unitID = &uid
	}

	var notesPtr *string
	if strings.TrimSpace(notes) != "" {
		notesPtr = &notes
	}

	// Inspector identity from the inspector picker (Fyxt integration)
	inspectorID := strings.TrimSpace(c.FormValue("inspector_id"))
	inspectorName := strings.TrimSpace(c.FormValue("inspector_name"))
	if inspectorName == "" {
		inspectorName = "Inspector" // fallback if picker wasn't used
	}

	var inspectorIDPtr *string
	if inspectorID != "" {
		inspectorIDPtr = &inspectorID
	}

	insp, err := a.db.CreateInspection(ctx, templateID, propertyID, propertyName,
		buildingID, unitID, inspectorIDPtr, inspectorName, notesPtr)
	if err != nil {
		log.Printf("create inspection error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to create inspection")
	}

	// HTMX redirect to the conduct page
	c.Response().Header().Set("HX-Redirect", fmt.Sprintf("/inspection/%d", insp.ID))
	return c.NoContent(http.StatusOK)
}

// ─── Inspection Conduct Page ────────────────────────────────────

// RenderedCategory holds a category name + pre-rendered HTML for its items.
type RenderedCategory struct {
	Name      string
	ItemCount int
	ItemsHTML string
}

// GET /inspection/:id — the live checklist page where inspectors mark items.
func (a *App) InspectionConductPage(c echo.Context) error {
	ctx := c.Request().Context()

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	checklist, err := a.db.GetInspectionChecklist(ctx, id)
	if err != nil {
		log.Printf("load inspection checklist error: %v", err)
		return echo.NewHTTPError(http.StatusNotFound, "Inspection not found")
	}

	// Load all photos for this inspection (grouped by item type + ID)
	photosByItem, err := a.db.GetAllInspectionPhotos(ctx, id)
	if err != nil {
		log.Printf("load inspection photos error: %v", err)
		photosByItem = &PhotosByItemResult{
			ByItemID:      make(map[int][]InspectionPhoto),
			ByAdhocItemID: make(map[int][]InspectionPhoto),
		}
	}

	// Pre-render item HTML for each category (avoids complex template functions)
	var rendered []RenderedCategory
	for _, cat := range checklist.Categories {
		var sb strings.Builder
		for _, item := range cat.Items {
			var photos []InspectionPhoto
			if item.IsAdhoc {
				photos = photosByItem.ByAdhocItemID[item.ItemID]
			} else {
				photos = photosByItem.ByItemID[item.ItemID]
			}
			sb.WriteString(renderChecklistItemHTML(checklist.Inspection.ID, item, photos, cat.Name))
		}
		rendered = append(rendered, RenderedCategory{
			Name:      cat.Name,
			ItemCount: len(cat.Items),
			ItemsHTML: sb.String(),
		})
	}

	// Collect labels of flagged items for the "Create Work Order" pre-fill.
	var flaggedLabels []string
	for _, cat := range checklist.Categories {
		for _, item := range cat.Items {
			if item.Status != nil && (*item.Status == ItemStatusFail || *item.Status == ItemStatusNeedsAttention) {
				flaggedLabels = append(flaggedLabels, item.Label)
			}
		}
	}

	tmplName := ""
	if checklist.Inspection.TemplateID != nil {
		if t, err := a.db.GetInspectionTemplateByID(ctx, *checklist.Inspection.TemplateID); err == nil && t != nil {
			tmplName = t.Name
		}
	}

	return c.Render(http.StatusOK, "inspection_conduct", map[string]interface{}{
		"TemplateName":       tmplName,
		"Inspection":         checklist.Inspection,
		"Categories":         checklist.Categories,
		"RenderedCategories": rendered,
		"Stats":              checklist.Stats,
		"FlaggedItems":       flaggedLabels,
	})
}

// ─── Update Checklist Item Status (HTMX) ────────────────────────

// POST /api/inspections/:id/item/:itemId/status — set pass/fail/needs-attention on a checklist item.
// Returns an HTMX fragment with the updated item row + progress bar.
func (a *App) UpdateItemStatusHandler(c echo.Context) error {
	ctx := c.Request().Context()

	inspectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	itemID, err := strconv.Atoi(c.Param("itemId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid item id")
	}

	statusStr := c.FormValue("status")
	status := ItemStatus(statusStr)

	// Handle "clear" action — toggle off if same status
	if statusStr == "clear" {
		if err := a.db.ClearInspectionItemStatus(ctx, inspectionID, itemID); err != nil {
			log.Printf("clear item status error: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to clear status")
		}
	} else {
		if !ValidItemStatuses[status] {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid status: must be pass, fail, or needs_attention")
		}

		var notesPtr *string
		if n := strings.TrimSpace(c.FormValue("notes")); n != "" {
			notesPtr = &n
		}

		if _, err := a.db.UpdateInspectionItemStatus(ctx, inspectionID, itemID, status, notesPtr); err != nil {
			log.Printf("update item status error: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update status")
		}
	}

	// Return updated stats + item row as HTML fragment
	stats, _ := a.db.GetInspectionStats(ctx, inspectionID)

	progressHTML := renderProgressBarHTML(stats)

	// Build the updated item row
	checklist, err := a.db.GetInspectionChecklist(ctx, inspectionID)
	if err != nil {
		return c.HTML(http.StatusOK, progressHTML)
	}

	// Load photos for this item so they persist across status updates
	itemPhotos, _ := a.db.GetInspectionPhotosByItem(ctx, inspectionID, itemID)

	// Find the template item in the checklist (skip ad-hoc items to avoid ID collision)
	var itemHTML string
	for _, cat := range checklist.Categories {
		for _, item := range cat.Items {
			if item.ItemID == itemID && !item.IsAdhoc {
				itemHTML = renderChecklistItemHTML(inspectionID, item, itemPhotos, cat.Name)
				break
			}
		}
	}

	return c.HTML(http.StatusOK, itemHTML+progressHTML)
}

// ─── Complete Inspection ────────────────────────────────────────

// POST /api/inspections/:id/complete — marks the inspection as completed.
func (a *App) CompleteInspectionHandler(c echo.Context) error {
	ctx := c.Request().Context()

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	_, err = a.db.CompleteInspection(ctx, id)
	if err != nil {
		log.Printf("complete inspection error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to complete inspection")
	}

	c.Response().Header().Set("HX-Redirect", "/?tab=inspections")
	return c.NoContent(http.StatusOK)
}

// POST /api/inspections/:id/reopen — flips a completed inspection back to in_progress
// so photos and items can be edited again.
func (a *App) ReopenInspectionHandler(c echo.Context) error {
	ctx := c.Request().Context()

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	if _, err := a.db.ReopenInspection(ctx, id); err != nil {
		log.Printf("reopen inspection error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to reopen inspection")
	}

	c.Response().Header().Set("HX-Redirect", fmt.Sprintf("/inspection/%d", id))
	return c.NoContent(http.StatusOK)
}

// ─── Submit Full Inspection (offline sync) ──────────────────────

// POST /api/inspections/submit — accepts a complete inspection with all responses in one request.
// This is the primary sync endpoint for offline-capable inspections. The client queues the
// entire inspection in IndexedDB and POSTs it here when connectivity is restored.
//
// Request body (JSON):
//
//	{
//	  "template_id": 1,
//	  "property_id": 42,
//	  "property_name": "1700 W Big Beaver",
//	  "building_id": 5,
//	  "unit_id": 12,
//	  "inspector_id": "fyxt-uuid",
//	  "inspector_name": "Jane Smith",
//	  "notes": "Annual walkthrough",
//	  "complete": true,
//	  "responses": [
//	    {"item_id": 1, "status": "pass"},
//	    {"item_id": 2, "status": "fail", "notes": "Cracked sidewalk near entrance"}
//	  ],
//	  "adhoc_items": [
//	    {"label": "Broken window latch", "status": "fail", "category_name": "Ad-hoc Items"}
//	  ]
//	}
//
// Returns JSON with the created inspection record, or an error.
func (a *App) SubmitInspectionHandler(c echo.Context) error {
	ctx := c.Request().Context()

	var sub InspectionSubmission
	if err := c.Bind(&sub); err != nil {
		log.Printf("submit inspection bind error: %v", err)
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "Invalid request body: " + err.Error(),
		})
	}

	// Validate required fields
	if sub.PropertyName == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "property_name is required",
		})
	}
	if sub.InspectorName == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "inspector_name is required",
		})
	}

	// Validate response statuses
	for i, resp := range sub.Responses {
		if !ValidItemStatuses[resp.Status] {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("invalid status %q for response[%d]", resp.Status, i),
			})
		}
		if resp.ItemID <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("invalid item_id for response[%d]", i),
			})
		}
	}

	// Validate adhoc items
	for i, adhoc := range sub.AdhocItems {
		if strings.TrimSpace(adhoc.Label) == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("label is required for adhoc_items[%d]", i),
			})
		}
		if adhoc.Status != nil && !ValidItemStatuses[*adhoc.Status] {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": fmt.Sprintf("invalid status %q for adhoc_items[%d]", *adhoc.Status, i),
			})
		}
	}

	insp, err := a.db.SubmitInspection(ctx, sub)
	if err != nil {
		log.Printf("submit inspection error: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{
			"error": "Failed to save inspection: " + err.Error(),
		})
	}

	log.Printf("inspection %d submitted (status=%s, %d responses, %d adhoc items)",
		insp.ID, insp.Status, len(sub.Responses), len(sub.AdhocItems))

	return c.JSON(http.StatusCreated, map[string]interface{}{
		"inspection": insp,
		"message":    "Inspection saved successfully",
	})
}

// ─── Ad-hoc Item Handlers ───────────────────────────────────────

// POST /api/inspections/:id/adhoc — adds an ad-hoc checklist item to a live inspection.
// Returns the new item row + updated progress bar via HTMX.
func (a *App) CreateAdhocItemHandler(c echo.Context) error {
	ctx := c.Request().Context()

	inspectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	label := strings.TrimSpace(c.FormValue("label"))
	if label == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "label is required")
	}

	categoryName := strings.TrimSpace(c.FormValue("category_name"))
	if categoryName == "" {
		categoryName = "Ad-hoc Items"
	}

	var descPtr *string
	if d := strings.TrimSpace(c.FormValue("description")); d != "" {
		descPtr = &d
	}

	item, err := a.db.CreateAdhocItem(ctx, inspectionID, label, categoryName, descPtr)
	if err != nil {
		log.Printf("create adhoc item error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to add item")
	}

	// Return the new item HTML + updated progress bar + reset the form
	itemHTML := renderChecklistItemHTML(inspectionID, *item, nil, categoryName)
	stats, _ := a.db.GetInspectionStats(ctx, inspectionID)
	progressHTML := renderProgressBarHTML(stats)

	return c.HTML(http.StatusOK, itemHTML+progressHTML)
}

// POST /api/inspections/:id/quick-bucket — get-or-create a photo bucket (default
// "Walk-through Photos") and return its id. Powers one-tap rapid photos on a blank
// inspection: no form, no naming — straight into rapid-shoot. Optional `label`
// starts a named group ("Roof", "Suite 6017").
func (a *App) QuickBucketHandler(c echo.Context) error {
	ctx := c.Request().Context()
	inspectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}
	label := strings.TrimSpace(c.FormValue("label"))
	if label == "" {
		label = "Walk-through Photos"
	}
	id, err := a.db.GetOrCreateAdhocBucket(ctx, inspectionID, label)
	if err != nil {
		log.Printf("quick-bucket error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to create photo bucket")
	}
	return c.JSON(http.StatusOK, map[string]interface{}{"item_id": id, "label": label})
}

// POST /api/inspections/:id/adhoc/:adhocId/status — update an ad-hoc item's status.
func (a *App) UpdateAdhocItemStatusHandler(c echo.Context) error {
	ctx := c.Request().Context()

	inspectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	adhocID, err := strconv.Atoi(c.Param("adhocId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid adhoc item id")
	}

	statusStr := c.FormValue("status")

	if statusStr == "clear" {
		if err := a.db.UpdateAdhocItemStatus(ctx, inspectionID, adhocID, nil, nil); err != nil {
			log.Printf("clear adhoc status error: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to clear status")
		}
	} else {
		status := ItemStatus(statusStr)
		if !ValidItemStatuses[status] {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid status")
		}
		var notesPtr *string
		if n := strings.TrimSpace(c.FormValue("notes")); n != "" {
			notesPtr = &n
		}
		if err := a.db.UpdateAdhocItemStatus(ctx, inspectionID, adhocID, &status, notesPtr); err != nil {
			log.Printf("update adhoc status error: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update status")
		}
	}

	// Return updated item + progress bar (include existing photos so gallery isn't reset)
	item, err := a.db.GetAdhocItem(ctx, inspectionID, adhocID)
	if err != nil {
		log.Printf("get adhoc item error: %v", err)
		stats, _ := a.db.GetInspectionStats(ctx, inspectionID)
		return c.HTML(http.StatusOK, renderProgressBarHTML(stats))
	}

	adhocPhotos, _ := a.db.GetInspectionPhotosByAdhocItem(ctx, inspectionID, adhocID)
	stats, _ := a.db.GetInspectionStats(ctx, inspectionID)
	// Prefer the item's stored category when known (Walk-through buckets hide Pass/Fail).
	catName := "Ad-hoc Items"
	if item.IsAdhoc {
		if cats, err := a.db.GetAdhocItems(ctx, inspectionID); err == nil {
			for _, cat := range cats {
				for _, it := range cat.Items {
					if it.ItemID == adhocID {
						catName = cat.Name
					}
				}
			}
		}
	}
	return c.HTML(http.StatusOK, renderChecklistItemHTML(inspectionID, *item, adhocPhotos, catName)+renderProgressBarHTML(stats))
}

// DELETE /api/inspections/:id/adhoc/:adhocId — remove an ad-hoc item.
func (a *App) DeleteAdhocItemHandler(c echo.Context) error {
	ctx := c.Request().Context()

	inspectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid inspection id")
	}

	adhocID, err := strconv.Atoi(c.Param("adhocId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid adhoc item id")
	}

	if err := a.db.DeleteAdhocItem(ctx, inspectionID, adhocID); err != nil {
		log.Printf("delete adhoc item error: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete item")
	}

	// Return empty (HTMX will remove the element) + updated progress
	stats, _ := a.db.GetInspectionStats(ctx, inspectionID)
	return c.HTML(http.StatusOK, renderProgressBarHTML(stats))
}

// ─── HTML Rendering Helpers ─────────────────────────────────────

// renderProgressBarHTML generates the OOB-swappable progress bar fragment.
func renderProgressBarHTML(stats InspectionStats) string {
	return progressHTML(stats, true)
}

// progressHTML is the progress block at the top of an inspection (MARS style).
func progressHTML(stats InspectionStats, oob bool) string {
	attr := ""
	if oob {
		attr = ` hx-swap-oob="true"`
	}
	return fmt.Sprintf(`
		<div id="inspection-progress"%s>
			<div class="flex items-baseline justify-between mb-1.5">
				<span class="text-[13px] font-medium text-mes-ink tabular">%d of %d done</span>
				<span class="text-[13px] text-gray-500 tabular">%d%%</span>
			</div>
			<div class="w-full bg-mes-line rounded-full h-[5px] overflow-hidden"><div class="h-full rounded-full bg-mes-ink transition-all duration-300" style="width: %d%%"></div></div>
			<div class="flex flex-wrap gap-1.5 mt-2.5 tabular">
				<span class="px-2 py-[3px] rounded-[6px] text-[12px] font-medium bg-[#DFEDD2] text-[#2F6A43]">%d pass</span>
				<span class="px-2 py-[3px] rounded-[6px] text-[12px] font-medium bg-[#F6E4DE] text-[#9C4B32]">%d fail</span>
				<span class="px-2 py-[3px] rounded-[6px] text-[12px] font-medium bg-[#DCE8EC] text-mes-ink">%d attention</span>
				<span class="px-2 py-[3px] rounded-[6px] text-[12px] font-medium bg-mes-field text-gray-500">%d N/A</span>
			</div>
		</div>
	`, attr, stats.Completed, stats.Total, stats.ProgressPct, stats.ProgressPct,
		stats.Passed, stats.Failed, stats.NeedsAttention, stats.NotApplicable)
}

// renderChecklistItemHTML produces the HTML for a single checklist item row.
// Works for both template items and ad-hoc items (uses different status endpoint).
// photos may be nil (e.g., when returning from status update — photos are lazy-loaded).
// categoryName is used to hide Pass/Fail chrome on pure photo buckets ("Walk-through").
func renderChecklistItemHTML(inspectionID int, item InspectionChecklistItem, photos []InspectionPhoto, categoryName string) string {
	currentStatus := ""
	if item.Status != nil {
		currentStatus = string(*item.Status)
	}

	// Determine the correct endpoint based on item type
	var statusEndpoint string
	var itemDivID string
	if item.IsAdhoc {
		statusEndpoint = fmt.Sprintf("/api/inspections/%d/adhoc/%d/status", inspectionID, item.ItemID)
		itemDivID = fmt.Sprintf("adhoc-%d", item.ItemID)
	} else {
		statusEndpoint = fmt.Sprintf("/api/inspections/%d/item/%d/status", inspectionID, item.ItemID)
		itemDivID = fmt.Sprintf("item-%d", item.ItemID)
	}

	// Status button helper: state lives in data-active, styled by .st-btn CSS
	// in base.html, so the offline path (inspection_sync.js) only flips attributes.
	statusBtn := func(status, label string) string {
		isActive := currentStatus == status
		postStatus, active := status, ""
		if isActive {
			postStatus, active = "clear", ` data-active="1" aria-pressed="true"`
		}
		return fmt.Sprintf(
			`<button type="button" class="st-btn" data-status="%s"%s hx-post="%s" hx-vals='{"status":"%s"}' hx-target="#%s" hx-swap="outerHTML" hx-sync="closest div:replace">%s</button>`,
			status, active, statusEndpoint, postStatus, itemDivID, label,
		)
	}

	// Description line
	descHTML := ""
	if item.Description != nil && *item.Description != "" {
		descHTML = fmt.Sprintf(`<p class="text-[13px] leading-[1.45] text-gray-500 mt-1">%s</p>`, escapeHTML(*item.Description))
	}

	// Photo required indicator
	photoIndicatorHTML := ""
	if item.RequirePhoto {
		photoIndicatorHTML = `<span class="inline-flex align-[-2px] ml-1.5 text-gray-400" title="Photo required"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M4 8h3l1.5-2h7L17 8h3v11H4z"/><circle cx="12" cy="13" r="3.5"/></svg></span>`
	}

	// Photo buckets (auto-created by Take Photos / Add from Roll) skip Pass/Fail chrome
	// and the "+ Ad-hoc" badge — they're just photo groups, not checklist items.
	photoOnly := item.IsAdhoc && strings.EqualFold(strings.TrimSpace(categoryName), "Walk-through")

	// Ad-hoc badge + delete button (hidden on photo-only buckets)
	adhocHTML := ""
	if item.IsAdhoc && !photoOnly {
		adhocHTML = fmt.Sprintf(`
			<div class="flex items-center gap-1.5 mt-1">
				<span class="inline-flex items-center text-[12px] text-mes-ink bg-mes-field rounded-[6px] px-2 py-[2px] font-medium">Added on site</span>
				<button hx-delete="/api/inspections/%d/adhoc/%d" hx-target="#%s" hx-swap="outerHTML"
					hx-confirm="Remove this ad-hoc item?"
					class="text-[12px] text-gray-500 px-1">Remove</button>
			</div>`, inspectionID, item.ItemID, itemDivID)
	} else if photoOnly {
		adhocHTML = fmt.Sprintf(`
			<div class="flex items-center gap-1.5 mt-1">
				<span class="inline-flex items-center text-[12px] text-mes-ink bg-mes-field rounded-[6px] px-2 py-[2px] font-medium">Photos</span>
				<button hx-delete="/api/inspections/%d/adhoc/%d" hx-target="#%s" hx-swap="outerHTML"
					hx-confirm="Remove this photo group and its photos?"
					class="text-[12px] text-gray-500 px-1">Remove</button>
			</div>`, inspectionID, item.ItemID, itemDivID)
	}

	// Notes from response
	notesHTML := ""
	if item.ResponseNotes != nil && *item.ResponseNotes != "" {
		notesHTML = fmt.Sprintf(`<div class="mt-2 text-[13px] text-gray-500 bg-mes-field rounded-[7px] px-2.5 py-1.5">%s</div>`, escapeHTML(*item.ResponseNotes))
	}

	// Photo gallery (HTMX-driven: thumbnails + upload + delete)
	photoGalleryHTML := ""
	if item.IsAdhoc {
		photoGalleryHTML = renderAdhocPhotoGalleryHTML(inspectionID, item.ItemID, photos)
	} else {
		photoGalleryHTML = renderPhotoGalleryHTML(inspectionID, item.ItemID, photos)
	}

	statusRowHTML := ""
	if !photoOnly {
		statusRowHTML = `<div class="grid grid-cols-4 gap-1.5 mt-3">` +
			statusBtn("pass", "Pass") + statusBtn("fail", "Fail") +
			statusBtn("needs_attention", "Attention") + statusBtn("na", "N/A") + `</div>`
	}

	return fmt.Sprintf(`
		<div id="%s" class="item-card" data-state="%s">
			<div class="item-label text-[16px] leading-[1.3] font-medium text-mes-ink">%s%s</div>
			%s
			%s
			%s
			%s
			%s
		</div>`,
		itemDivID, currentStatus,
		escapeHTML(item.Label), photoIndicatorHTML,
		descHTML,
		adhocHTML,
		notesHTML,
		photoGalleryHTML,
		statusRowHTML,
	)
}

