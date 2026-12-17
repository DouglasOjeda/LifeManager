// Package categories manages the two level category tree. Every household
// gets the same fixed parents (Housing, Food, ..., Income), seeded by
// SeedDefaults. Parents can be renamed and reordered, never created,
// archived or deleted, so months stay comparable. Douglas creates
// subcategories under them; every expense and plan amount points at a
// subcategory. It lives in core so later modules can reuse categories.
package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// MaxNameLen is the longest category name, in characters.
const MaxNameLen = 40

const (
	// pgUniqueViolation is the Postgres code for a unique index violation.
	pgUniqueViolation = "23505"
	// subNameIndex is the unique index on active subcategory names per
	// parent.
	subNameIndex = "categories_sub_name_uniq"
	// parentNameIndex is the unique index on parent names per household.
	parentNameIndex = "categories_parent_name_uniq"
)

var (
	errNotFound        = httpx.WithMessage(httpx.ErrNotFound, "category not found")
	errNameTaken       = httpx.WithMessage(httpx.ErrConflict, "an active subcategory with this name already exists under this parent")
	errParentNameTaken = httpx.WithMessage(httpx.ErrConflict, "a parent category with this name already exists")
)

// Parent is a fixed parent category in the GET tree, with its
// subcategories in display order.
type Parent struct {
	ID        uuid.UUID          `json:"id"`
	Slug      string             `json:"slug"`
	Name      string             `json:"name"`
	Kind      store.CategoryKind `json:"kind"`
	SortOrder int32              `json:"sort_order"`
	Children  []Subcategory      `json:"children"`
}

// Subcategory is a child in the GET tree.
type Subcategory struct {
	ID         uuid.UUID          `json:"id"`
	Name       string             `json:"name"`
	Kind       store.CategoryKind `json:"kind"`
	PlanPeriod store.PlanPeriod   `json:"plan_period"`
	SortOrder  int32              `json:"sort_order"`
	Archived   bool               `json:"archived"`
}

// Category is one category as the write endpoints return it. A parent has
// a slug and no parent_id or plan_period; a subcategory is the other way
// round.
type Category struct {
	ID         uuid.UUID          `json:"id"`
	ParentID   *uuid.UUID         `json:"parent_id"`
	Slug       *string            `json:"slug"`
	Name       string             `json:"name"`
	Kind       store.CategoryKind `json:"kind"`
	PlanPeriod *store.PlanPeriod  `json:"plan_period"`
	SortOrder  int32              `json:"sort_order"`
	Archived   bool               `json:"archived"`
}

func isParent(r store.Category) bool { return !r.ParentID.Valid }

func fromRow(r store.Category) Category {
	c := Category{
		ID:        r.ID,
		Name:      r.Name,
		Kind:      r.Kind,
		SortOrder: r.SortOrder,
		Archived:  r.ArchivedAt != nil,
	}
	if isParent(r) {
		c.Slug = &r.Slug.String
	} else {
		c.ParentID = &r.ParentID.UUID
		c.PlanPeriod = &r.PlanPeriod
	}
	return c
}

// Service runs category actions. Every method takes the household id from
// the session and only ever touches that household's rows.
type Service struct {
	q *store.Queries
}

// NewService returns a Service backed by q.
func NewService(q *store.Queries) *Service {
	return &Service{q: q}
}

// List returns the household's category tree: parents in order, each with
// its subcategories in order. Archived subcategories are left out unless
// includeArchived is true.
func (s *Service) List(ctx context.Context, householdID uuid.UUID, includeArchived bool) ([]Parent, error) {
	rows, err := s.q.ListCategories(ctx, store.ListCategoriesParams{
		HouseholdID:     householdID,
		IncludeArchived: includeArchived,
	})
	if err != nil {
		return nil, fmt.Errorf("listing categories: %w", err)
	}

	parents := []Parent{}
	index := map[uuid.UUID]int{}
	for _, r := range rows {
		if isParent(r) {
			index[r.ID] = len(parents)
			parents = append(parents, Parent{
				ID:        r.ID,
				Slug:      r.Slug.String,
				Name:      r.Name,
				Kind:      r.Kind,
				SortOrder: r.SortOrder,
				Children:  []Subcategory{},
			})
		}
	}
	for _, r := range rows {
		if isParent(r) {
			continue
		}
		i, ok := index[r.ParentID.UUID]
		if !ok {
			// Cannot happen: the parent is in the same household and
			// parents are never archived or deleted.
			return nil, fmt.Errorf("listing categories: subcategory %s has no parent in the list", r.ID)
		}
		parents[i].Children = append(parents[i].Children, Subcategory{
			ID:         r.ID,
			Name:       r.Name,
			Kind:       r.Kind,
			PlanPeriod: r.PlanPeriod,
			SortOrder:  r.SortOrder,
			Archived:   r.ArchivedAt != nil,
		})
	}
	return parents, nil
}

// CreateParams is a new subcategory. PlanPeriod "" means monthly. There is
// no kind: it comes from the parent.
type CreateParams struct {
	Name       string
	ParentID   uuid.UUID
	PlanPeriod store.PlanPeriod
}

// Create adds a subcategory under one of the household's parents, after
// its existing subcategories. Parents cannot be created.
func (s *Service) Create(ctx context.Context, householdID uuid.UUID, p CreateParams) (Category, error) {
	fields := map[string]string{}
	name := checkName(p.Name, fields)
	period := p.PlanPeriod
	if period == "" {
		period = store.PlanPeriodMonthly
	}
	checkPeriod(period, fields)

	var parent store.Category
	if p.ParentID == uuid.Nil {
		fields["parent_id"] = "required: parent categories are fixed, so a new category must go under one"
	} else {
		var err error
		if parent, err = s.parent(ctx, householdID, p.ParentID, fields); err != nil {
			return Category{}, err
		}
	}
	if len(fields) > 0 {
		return Category{}, validationError(fields)
	}

	r, err := s.q.CreateSubcategory(ctx, store.CreateSubcategoryParams{
		HouseholdID: householdID,
		ParentID:    parent.ID,
		Name:        name,
		Kind:        parent.Kind,
		PlanPeriod:  period,
	})
	return result(r, err, "creating subcategory")
}

// UpdateParams changes some fields of a category. A field left as nil is
// kept. A parent may only change Name and SortOrder.
type UpdateParams struct {
	Name       *string
	ParentID   *uuid.UUID
	PlanPeriod *store.PlanPeriod
	SortOrder  *int32
}

// Update changes the given fields of a category in the household. Moving a
// subcategory to another parent of the same kind takes its expenses with
// it, since they point at the subcategory.
func (s *Service) Update(ctx context.Context, householdID, id uuid.UUID, p UpdateParams) (Category, error) {
	cur, err := s.q.GetCategory(ctx, store.GetCategoryParams{ID: id, HouseholdID: householdID})
	if err != nil {
		return result(cur, err, "loading category")
	}

	arg := store.UpdateCategoryParams{ID: id, HouseholdID: householdID}
	fields := map[string]string{}
	if p.Name != nil {
		arg.Name = pgtype.Text{String: checkName(*p.Name, fields), Valid: true}
	}
	if p.SortOrder != nil {
		arg.SortOrder = pgtype.Int4{Int32: *p.SortOrder, Valid: true}
	}
	if isParent(cur) {
		if p.ParentID != nil {
			fields["parent_id"] = "a parent category cannot be moved"
		}
		if p.PlanPeriod != nil {
			fields["plan_period"] = "only subcategories have a plan period"
		}
	} else {
		if p.PlanPeriod != nil {
			checkPeriod(*p.PlanPeriod, fields)
			arg.PlanPeriod = store.NullPlanPeriod{PlanPeriod: *p.PlanPeriod, Valid: true}
		}
		if p.ParentID != nil {
			parent, err := s.parent(ctx, householdID, *p.ParentID, fields)
			if err != nil {
				return Category{}, err
			}
			if fields["parent_id"] == "" && parent.Kind != cur.Kind {
				fields["parent_id"] = fmt.Sprintf("must be a parent of the same kind (%s)", cur.Kind)
			}
			arg.ParentID = uuid.NullUUID{UUID: *p.ParentID, Valid: true}
		}
	}
	if len(fields) > 0 {
		return Category{}, validationError(fields)
	}

	r, err := s.q.UpdateCategory(ctx, arg)
	return result(r, err, "updating category")
}

// Archive hides a subcategory from pickers and the default list. Expenses
// and plans that point at it keep pointing at it. Archiving twice is fine.
// Parents cannot be archived.
func (s *Service) Archive(ctx context.Context, householdID, id uuid.UUID) (Category, error) {
	if err := s.checkSubcategory(ctx, householdID, id, "archived"); err != nil {
		return Category{}, err
	}
	r, err := s.q.ArchiveSubcategory(ctx, store.ArchiveSubcategoryParams{ID: id, HouseholdID: householdID})
	return result(r, err, "archiving subcategory")
}

// Unarchive brings a subcategory back. It is a conflict when another active
// subcategory under the same parent already has the same name.
func (s *Service) Unarchive(ctx context.Context, householdID, id uuid.UUID) (Category, error) {
	if err := s.checkSubcategory(ctx, householdID, id, "unarchived"); err != nil {
		return Category{}, err
	}
	r, err := s.q.UnarchiveSubcategory(ctx, store.UnarchiveSubcategoryParams{ID: id, HouseholdID: householdID})
	return result(r, err, "unarchiving subcategory")
}

// checkSubcategory returns not found when id is not in the household and a
// validation error when it is a parent.
func (s *Service) checkSubcategory(ctx context.Context, householdID, id uuid.UUID, action string) error {
	cur, err := s.q.GetCategory(ctx, store.GetCategoryParams{ID: id, HouseholdID: householdID})
	if _, err := result(cur, err, "loading category"); err != nil {
		return err
	}
	if isParent(cur) {
		return httpx.ValidationError{Message: "parent categories cannot be " + action}
	}
	return nil
}

// parent loads the category a subcategory should go under. When it is not
// in the household or is itself a subcategory, it records the problem in
// fields (a 400, never a 404: the id came from the body). Only database
// failures are returned as errors.
func (s *Service) parent(ctx context.Context, householdID, id uuid.UUID, fields map[string]string) (store.Category, error) {
	r, err := s.q.GetCategory(ctx, store.GetCategoryParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		fields["parent_id"] = "no such category"
	case err != nil:
		return store.Category{}, fmt.Errorf("loading parent category: %w", err)
	case !isParent(r):
		fields["parent_id"] = "must be a parent category: only two levels are allowed"
	}
	return r, nil
}

// result turns a query's row and error into the service's answer: no row is
// a not found, a duplicate parent name or active subcategory name is a
// conflict, anything else is wrapped with doing.
func result(r store.Category, err error, doing string) (Category, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Category{}, errNotFound
	case errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == subNameIndex:
		return Category{}, errNameTaken
	case errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == parentNameIndex:
		return Category{}, errParentNameTaken
	case err != nil:
		return Category{}, fmt.Errorf("%s: %w", doing, err)
	}
	return fromRow(r), nil
}

func validationError(fields map[string]string) error {
	return httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
}

// checkName trims name and records a problem in fields when it is empty or
// too long.
func checkName(name string, fields map[string]string) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		fields["name"] = "required"
	case utf8.RuneCountInString(name) > MaxNameLen:
		fields["name"] = fmt.Sprintf("must be at most %d characters", MaxNameLen)
	}
	return name
}

func checkPeriod(p store.PlanPeriod, fields map[string]string) {
	switch p {
	case store.PlanPeriodMonthly, store.PlanPeriodYearly:
	default:
		fields["plan_period"] = "must be monthly or yearly"
	}
}
