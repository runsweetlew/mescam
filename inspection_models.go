package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

// ─── Inspection Template Models ─────────────────────────────────

// InspectionTemplate is a reusable checklist blueprint (e.g. "Move-In Inspection", "Annual Property Review").
type InspectionTemplate struct {
	ID          int        `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description,omitempty"`
	Active      bool       `json:"active"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Categories  []InspectionTemplateCategory `json:"categories,omitempty"`
}

// InspectionTemplateCategory groups related checklist items within a template (e.g. "Kitchen", "HVAC", "Exterior").
type InspectionTemplateCategory struct {
	ID         int       `json:"id"`
	TemplateID int       `json:"template_id"`
	Name       string    `json:"name"`
	SortOrder  int       `json:"sort_order"`
	CreatedAt  time.Time `json:"created_at"`
	Items      []InspectionTemplateItem `json:"items,omitempty"`
}

// InspectionTemplateItem is a single checklist line within a category (e.g. "Smoke detector functional").
type InspectionTemplateItem struct {
	ID           int       `json:"id"`
	CategoryID   int       `json:"category_id"`
	Label        string    `json:"label"`
	Description  *string   `json:"description,omitempty"`
	RequirePhoto bool      `json:"require_photo"`
	SortOrder    int       `json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
}

// AdminInspectionTemplate is used in admin list views with aggregate counts.
type AdminInspectionTemplate struct {
	InspectionTemplate
	CategoryCount int
	ItemCount     int
}

// ─── Inspection Template Table Creation ─────────────────────────

func (db *DB) CreateInspectionTables(ctx context.Context) error {
	sql := `
	CREATE TABLE IF NOT EXISTS inspection_templates (
		id SERIAL PRIMARY KEY,
		name VARCHAR(300) NOT NULL,
		description TEXT,
		active BOOLEAN NOT NULL DEFAULT true,
		created_at TIMESTAMPTZ DEFAULT NOW(),
		updated_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS inspection_template_categories (
		id SERIAL PRIMARY KEY,
		template_id INTEGER NOT NULL REFERENCES inspection_templates(id) ON DELETE CASCADE,
		name VARCHAR(300) NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_insp_cat_template ON inspection_template_categories(template_id);

	CREATE TABLE IF NOT EXISTS inspection_template_items (
		id SERIAL PRIMARY KEY,
		category_id INTEGER NOT NULL REFERENCES inspection_template_categories(id) ON DELETE CASCADE,
		label VARCHAR(500) NOT NULL,
		description TEXT,
		require_photo BOOLEAN NOT NULL DEFAULT false,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_insp_item_category ON inspection_template_items(category_id);
	`
	_, err := db.pool.Exec(ctx, sql)
	return err
}

// ─── Inspector-Facing Template Queries ──────────────────────────

// ActiveInspectionTemplate is returned to inspectors when choosing a template to start.
type ActiveInspectionTemplate struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Description   *string `json:"description,omitempty"`
	CategoryCount int    `json:"category_count"`
	ItemCount     int    `json:"item_count"`
}

// ListActiveInspectionTemplates returns only active templates with category/item counts.
// Used by the inspector flow to choose a template when starting a new inspection.
func (db *DB) ListActiveInspectionTemplates(ctx context.Context) ([]ActiveInspectionTemplate, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT t.id, t.name, t.description,
		       COALESCE(c.cat_count, 0),
		       COALESCE(i.item_count, 0)
		FROM inspection_templates t
		LEFT JOIN (
			SELECT template_id, COUNT(*) as cat_count
			FROM inspection_template_categories GROUP BY template_id
		) c ON t.id = c.template_id
		LEFT JOIN (
			SELECT tc.template_id, COUNT(*) as item_count
			FROM inspection_template_items ti
			JOIN inspection_template_categories tc ON ti.category_id = tc.id
			GROUP BY tc.template_id
		) i ON t.id = i.template_id
		WHERE t.active = true
		ORDER BY t.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var templates []ActiveInspectionTemplate
	for rows.Next() {
		var t ActiveInspectionTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.CategoryCount, &t.ItemCount); err != nil {
			return nil, err
		}
		templates = append(templates, t)
	}
	return templates, nil
}

// GetInspectionTemplateChecklist loads a full template with all categories and items,
// suitable for rendering the inspector checklist. Only returns the template if it's active.
func (db *DB) GetInspectionTemplateChecklist(ctx context.Context, id int) (*InspectionTemplate, error) {
	// Verify template exists and is active
	var t InspectionTemplate
	err := db.pool.QueryRow(ctx, `
		SELECT id, name, description, active, created_at, updated_at
		FROM inspection_templates WHERE id = $1 AND active = true
	`, id).Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}

	// Load categories
	catRows, err := db.pool.Query(ctx, `
		SELECT id, template_id, name, sort_order, created_at
		FROM inspection_template_categories
		WHERE template_id = $1
		ORDER BY sort_order, id
	`, id)
	if err != nil {
		return nil, err
	}
	defer catRows.Close()

	catMap := make(map[int]int) // category ID -> index in slice
	for catRows.Next() {
		var c InspectionTemplateCategory
		if err := catRows.Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt); err != nil {
			return nil, err
		}
		catMap[c.ID] = len(t.Categories)
		t.Categories = append(t.Categories, c)
	}

	if len(t.Categories) == 0 {
		return &t, nil
	}

	// Load all items for all categories in one query
	itemRows, err := db.pool.Query(ctx, `
		SELECT i.id, i.category_id, i.label, i.description, i.require_photo, i.sort_order, i.created_at
		FROM inspection_template_items i
		JOIN inspection_template_categories c ON i.category_id = c.id
		WHERE c.template_id = $1
		ORDER BY c.sort_order, c.id, i.sort_order, i.id
	`, id)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var item InspectionTemplateItem
		if err := itemRows.Scan(&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt); err != nil {
			return nil, err
		}
		if idx, ok := catMap[item.CategoryID]; ok {
			t.Categories[idx].Items = append(t.Categories[idx].Items, item)
		}
	}

	return &t, nil
}

// ─── Template Queries ───────────────────────────────────────────

func (db *DB) ListInspectionTemplates(ctx context.Context) ([]InspectionTemplate, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT id, name, description, active, created_at, updated_at
		FROM inspection_templates
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var templates []InspectionTemplate
	for rows.Next() {
		var t InspectionTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		templates = append(templates, t)
	}
	return templates, nil
}

// ListInspectionTemplatesAdmin returns templates with category and item counts for admin views.
func (db *DB) ListInspectionTemplatesAdmin(ctx context.Context) ([]AdminInspectionTemplate, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT t.id, t.name, t.description, t.active, t.created_at, t.updated_at,
		       COALESCE(c.cat_count, 0),
		       COALESCE(i.item_count, 0)
		FROM inspection_templates t
		LEFT JOIN (
			SELECT template_id, COUNT(*) as cat_count
			FROM inspection_template_categories GROUP BY template_id
		) c ON t.id = c.template_id
		LEFT JOIN (
			SELECT tc.template_id, COUNT(*) as item_count
			FROM inspection_template_items ti
			JOIN inspection_template_categories tc ON ti.category_id = tc.id
			GROUP BY tc.template_id
		) i ON t.id = i.template_id
		ORDER BY t.active DESC, t.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var templates []AdminInspectionTemplate
	for rows.Next() {
		var at AdminInspectionTemplate
		err := rows.Scan(
			&at.ID, &at.Name, &at.Description, &at.Active,
			&at.CreatedAt, &at.UpdatedAt,
			&at.CategoryCount, &at.ItemCount,
		)
		if err != nil {
			return nil, err
		}
		templates = append(templates, at)
	}
	return templates, nil
}

// GetCategoryWithItems loads a single category with its items.
func (db *DB) GetCategoryWithItems(ctx context.Context, id int) (*InspectionTemplateCategory, error) {
	var c InspectionTemplateCategory
	err := db.pool.QueryRow(ctx, `
		SELECT id, template_id, name, sort_order, created_at
		FROM inspection_template_categories WHERE id = $1
	`, id).Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt)
	if err != nil {
		return nil, err
	}

	itemRows, err := db.pool.Query(ctx, `
		SELECT id, category_id, label, description, require_photo, sort_order, created_at
		FROM inspection_template_items WHERE category_id = $1
		ORDER BY sort_order, id
	`, id)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var item InspectionTemplateItem
		if err := itemRows.Scan(&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt); err != nil {
			return nil, err
		}
		c.Items = append(c.Items, item)
	}

	return &c, nil
}

func (db *DB) GetInspectionTemplateByID(ctx context.Context, id int) (*InspectionTemplate, error) {
	var t InspectionTemplate
	err := db.pool.QueryRow(ctx, `
		SELECT id, name, description, active, created_at, updated_at
		FROM inspection_templates WHERE id = $1
	`, id).Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// GetInspectionTemplateFull loads a template with all its categories and items in a single call.
func (db *DB) GetInspectionTemplateFull(ctx context.Context, id int) (*InspectionTemplate, error) {
	t, err := db.GetInspectionTemplateByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Load categories
	catRows, err := db.pool.Query(ctx, `
		SELECT id, template_id, name, sort_order, created_at
		FROM inspection_template_categories
		WHERE template_id = $1
		ORDER BY sort_order, id
	`, id)
	if err != nil {
		return nil, err
	}
	defer catRows.Close()

	catMap := make(map[int]int) // category ID -> index in slice
	for catRows.Next() {
		var c InspectionTemplateCategory
		if err := catRows.Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt); err != nil {
			return nil, err
		}
		catMap[c.ID] = len(t.Categories)
		t.Categories = append(t.Categories, c)
	}

	if len(t.Categories) == 0 {
		return t, nil
	}

	// Load all items for all categories in one query
	itemRows, err := db.pool.Query(ctx, `
		SELECT i.id, i.category_id, i.label, i.description, i.require_photo, i.sort_order, i.created_at
		FROM inspection_template_items i
		JOIN inspection_template_categories c ON i.category_id = c.id
		WHERE c.template_id = $1
		ORDER BY i.sort_order, i.id
	`, id)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var item InspectionTemplateItem
		if err := itemRows.Scan(&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt); err != nil {
			return nil, err
		}
		if idx, ok := catMap[item.CategoryID]; ok {
			t.Categories[idx].Items = append(t.Categories[idx].Items, item)
		}
	}

	return t, nil
}

func (db *DB) CreateInspectionTemplate(ctx context.Context, name string, description *string) (*InspectionTemplate, error) {
	var t InspectionTemplate
	err := db.pool.QueryRow(ctx, `
		INSERT INTO inspection_templates (name, description)
		VALUES ($1, $2)
		RETURNING id, name, description, active, created_at, updated_at
	`, name, description).Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (db *DB) UpdateInspectionTemplate(ctx context.Context, id int, name string, description *string) (*InspectionTemplate, error) {
	var t InspectionTemplate
	err := db.pool.QueryRow(ctx, `
		UPDATE inspection_templates
		SET name = $2, description = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, description, active, created_at, updated_at
	`, id, name, description).Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (db *DB) ToggleInspectionTemplateActive(ctx context.Context, id int) (*InspectionTemplate, error) {
	var t InspectionTemplate
	err := db.pool.QueryRow(ctx, `
		UPDATE inspection_templates SET active = NOT active, updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, description, active, created_at, updated_at
	`, id).Scan(&t.ID, &t.Name, &t.Description, &t.Active, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (db *DB) DeleteInspectionTemplate(ctx context.Context, id int) error {
	_, err := db.pool.Exec(ctx, `DELETE FROM inspection_templates WHERE id = $1`, id)
	return err
}

// ─── Category Queries ───────────────────────────────────────────

func (db *DB) ListCategoriesForTemplate(ctx context.Context, templateID int) ([]InspectionTemplateCategory, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT id, template_id, name, sort_order, created_at
		FROM inspection_template_categories
		WHERE template_id = $1
		ORDER BY sort_order, id
	`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cats []InspectionTemplateCategory
	for rows.Next() {
		var c InspectionTemplateCategory
		if err := rows.Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt); err != nil {
			return nil, err
		}
		cats = append(cats, c)
	}
	return cats, nil
}

func (db *DB) CreateInspectionCategory(ctx context.Context, templateID int, name string, sortOrder int) (*InspectionTemplateCategory, error) {
	var c InspectionTemplateCategory
	err := db.pool.QueryRow(ctx, `
		INSERT INTO inspection_template_categories (template_id, name, sort_order)
		VALUES ($1, $2, $3)
		RETURNING id, template_id, name, sort_order, created_at
	`, templateID, name, sortOrder).Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt)
	if err != nil {
		return nil, err
	}

	// Touch parent template updated_at
	db.pool.Exec(ctx, `UPDATE inspection_templates SET updated_at = NOW() WHERE id = $1`, templateID)

	return &c, nil
}

func (db *DB) UpdateInspectionCategory(ctx context.Context, id int, name string, sortOrder int) (*InspectionTemplateCategory, error) {
	var c InspectionTemplateCategory
	err := db.pool.QueryRow(ctx, `
		UPDATE inspection_template_categories
		SET name = $2, sort_order = $3
		WHERE id = $1
		RETURNING id, template_id, name, sort_order, created_at
	`, id, name, sortOrder).Scan(&c.ID, &c.TemplateID, &c.Name, &c.SortOrder, &c.CreatedAt)
	if err != nil {
		return nil, err
	}

	// Touch parent template updated_at
	db.pool.Exec(ctx, `UPDATE inspection_templates SET updated_at = NOW() WHERE id = $1`, c.TemplateID)

	return &c, nil
}

func (db *DB) DeleteInspectionCategory(ctx context.Context, id int) error {
	// Get template ID before deleting so we can touch updated_at
	var templateID int
	err := db.pool.QueryRow(ctx, `SELECT template_id FROM inspection_template_categories WHERE id = $1`, id).Scan(&templateID)
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(ctx, `DELETE FROM inspection_template_categories WHERE id = $1`, id)
	if err != nil {
		return err
	}

	db.pool.Exec(ctx, `UPDATE inspection_templates SET updated_at = NOW() WHERE id = $1`, templateID)
	return nil
}

// ─── Item Queries ───────────────────────────────────────────────

func (db *DB) ListItemsForCategory(ctx context.Context, categoryID int) ([]InspectionTemplateItem, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT id, category_id, label, description, require_photo, sort_order, created_at
		FROM inspection_template_items
		WHERE category_id = $1
		ORDER BY sort_order, id
	`, categoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []InspectionTemplateItem
	for rows.Next() {
		var item InspectionTemplateItem
		if err := rows.Scan(&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (db *DB) CreateInspectionItem(ctx context.Context, categoryID int, label string, description *string, requirePhoto bool, sortOrder int) (*InspectionTemplateItem, error) {
	var item InspectionTemplateItem
	err := db.pool.QueryRow(ctx, `
		INSERT INTO inspection_template_items (category_id, label, description, require_photo, sort_order)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, category_id, label, description, require_photo, sort_order, created_at
	`, categoryID, label, description, requirePhoto, sortOrder).Scan(
		&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Touch parent template updated_at
	db.pool.Exec(ctx, `
		UPDATE inspection_templates SET updated_at = NOW()
		WHERE id = (SELECT template_id FROM inspection_template_categories WHERE id = $1)
	`, categoryID)

	return &item, nil
}

func (db *DB) UpdateInspectionItem(ctx context.Context, id int, label string, description *string, requirePhoto bool, sortOrder int) (*InspectionTemplateItem, error) {
	var item InspectionTemplateItem
	err := db.pool.QueryRow(ctx, `
		UPDATE inspection_template_items
		SET label = $2, description = $3, require_photo = $4, sort_order = $5
		WHERE id = $1
		RETURNING id, category_id, label, description, require_photo, sort_order, created_at
	`, id, label, description, requirePhoto, sortOrder).Scan(
		&item.ID, &item.CategoryID, &item.Label, &item.Description, &item.RequirePhoto, &item.SortOrder, &item.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Touch parent template updated_at
	db.pool.Exec(ctx, `
		UPDATE inspection_templates SET updated_at = NOW()
		WHERE id = (SELECT template_id FROM inspection_template_categories WHERE id = $1)
	`, item.CategoryID)

	return &item, nil
}

func (db *DB) DeleteInspectionItem(ctx context.Context, id int) error {
	// Get category ID to touch parent template
	var categoryID int
	err := db.pool.QueryRow(ctx, `SELECT category_id FROM inspection_template_items WHERE id = $1`, id).Scan(&categoryID)
	if err != nil {
		return err
	}

	_, err = db.pool.Exec(ctx, `DELETE FROM inspection_template_items WHERE id = $1`, id)
	if err != nil {
		return err
	}

	db.pool.Exec(ctx, `
		UPDATE inspection_templates SET updated_at = NOW()
		WHERE id = (SELECT template_id FROM inspection_template_categories WHERE id = $1)
	`, categoryID)
	return nil
}

// ─── Seed Default Templates ─────────────────────────────────────

// seedTemplateData defines a template with its categories and items for seeding.
type seedTemplateData struct {
	Name        string
	Description string
	Categories  []seedCategoryData
}

type seedCategoryData struct {
	Name  string
	Items []seedItemData
}

type seedItemData struct {
	Label        string
	Description  string
	RequirePhoto bool
}

// legacyInspectionTemplateNames are the property-management templates that
// shipped with upstream DukeCam. MESCam retires them (deactivates, never
// deletes, so past inspections keep their checklist).
var legacyInspectionTemplateNames = []string{
	"General Property Inspection",
	"Move-In / Move-Out Inspection",
	"Safety & Compliance Inspection",
}

// SeedDefaultInspectionTemplates makes sure every built-in MESCam template
// exists (matched by name, so admin edits are never overwritten) and retires
// the legacy property templates. Safe to run on every startup.
func (db *DB) SeedDefaultInspectionTemplates(ctx context.Context) error {
	created := 0
	for _, tmplData := range defaultInspectionTemplates() {
		var exists bool
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inspection_templates WHERE name = $1)`, tmplData.Name).Scan(&exists); err != nil {
			return fmt.Errorf("check template %q: %w", tmplData.Name, err)
		}
		if exists {
			continue
		}
		desc := tmplData.Description
		tmpl, err := db.CreateInspectionTemplate(ctx, tmplData.Name, &desc)
		if err != nil {
			return fmt.Errorf("seed template %q: %w", tmplData.Name, err)
		}
		for catIdx, catData := range tmplData.Categories {
			cat, err := db.CreateInspectionCategory(ctx, tmpl.ID, catData.Name, catIdx+1)
			if err != nil {
				return fmt.Errorf("seed category %q in %q: %w", catData.Name, tmplData.Name, err)
			}
			for itemIdx, itemData := range catData.Items {
				var descPtr *string
				if itemData.Description != "" {
					d := itemData.Description
					descPtr = &d
				}
				if _, err := db.CreateInspectionItem(ctx, cat.ID, itemData.Label, descPtr, itemData.RequirePhoto, itemIdx+1); err != nil {
					return fmt.Errorf("seed item %q: %w", itemData.Label, err)
				}
			}
		}
		created++
	}
	if created > 0 {
		log.Printf("Seeded %d inspection templates", created)
	}

	if tag, err := db.pool.Exec(ctx, `UPDATE inspection_templates SET active = false, updated_at = NOW() WHERE active AND name = ANY($1)`, legacyInspectionTemplateNames); err == nil && tag.RowsAffected() > 0 {
		log.Printf("Retired %d legacy property templates", tag.RowsAffected())
	}
	return nil
}
