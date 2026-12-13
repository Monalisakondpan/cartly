package graph

import (
	"context"
	"strings"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

func (f *orderFixture) category(t *testing.T, name, slug string) string {
	t.Helper()
	c, err := (&mutationResolver{f.r}).CreateCategory(contextAsOwner(f.ownerID),
		model.NewCategory{StoreID: f.storeID, Name: name, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.r.DB.Exec(context.Background(), `DELETE FROM categories WHERE id = $1`, c.ID) })
	return c.ID
}

func TestUpdateCategory_RenamesAndRefusesBadInput(t *testing.T) {
	f := newOrderFixture(t, "cat_update")
	mr := &mutationResolver{f.r}
	id := f.category(t, "Mugs", "mugs")
	f.category(t, "Plates", "plates")

	name, slug := "  Coffee Mugs ", "coffee-mugs"
	c, err := mr.UpdateCategory(contextAsOwner(f.ownerID), id, model.UpdateCategoryInput{Name: &name, Slug: &slug})
	if err != nil || c.Name != "Coffee Mugs" || c.Slug != "coffee-mugs" {
		t.Fatalf("rename: got %+v, %v", c, err)
	}
	onlyName := "Cups"
	if c, err := mr.UpdateCategory(contextAsOwner(f.ownerID), id, model.UpdateCategoryInput{Name: &onlyName}); err != nil || c.Slug != "coffee-mugs" {
		t.Errorf("a missing slug must be kept, got %+v, %v", c, err)
	}

	taken, bad, empty := "plates", "Bad Slug!", " "
	for label, in := range map[string]model.UpdateCategoryInput{
		"duplicate slug": {Slug: &taken},
		"invalid slug":   {Slug: &bad},
		"empty name":     {Name: &empty},
		"nothing":        {},
	} {
		if _, err := mr.UpdateCategory(contextAsOwner(f.ownerID), id, in); err == nil {
			t.Errorf("%s must be refused", label)
		}
	}
}

func TestCategory_OtherSellersCannotTouchIt(t *testing.T) {
	f := newOrderFixture(t, "cat_owner")
	other := newOrderFixture(t, "cat_other")
	id := f.category(t, "Mine", "mine")
	mr := &mutationResolver{f.r}
	name := "Hijacked"
	_, err := mr.UpdateCategory(contextAsOwner(other.ownerID), id, model.UpdateCategoryInput{Name: &name})
	if ae, ok := classify(err); !ok || ae.Code != apperr.NotFound {
		t.Errorf("rename by another seller: want NOT_FOUND, got %v", err)
	}
	_, err = mr.DeleteCategory(contextAsOwner(other.ownerID), id)
	if ae, ok := classify(err); !ok || ae.Code != apperr.NotFound {
		t.Errorf("delete by another seller: want NOT_FOUND, got %v", err)
	}
	if _, err := mr.DeleteCategory(contextAsCustomer(f.customerID), id); err == nil {
		t.Error("a customer must not delete categories")
	}
	cats, _ := (&queryResolver{f.r}).Categories(context.Background(), f.storeID)
	if len(cats) != 1 || cats[0].Name != "Mine" {
		t.Errorf("category changed by others: %+v", cats)
	}
}

func TestDeleteCategory_KeepsItsProducts(t *testing.T) {
	f := newOrderFixture(t, "cat_delete")
	id := f.category(t, "Candles", "candles")
	p := f.product(t, "cat-candle", "4.00", 3)
	if _, err := f.r.DB.Exec(context.Background(), `UPDATE products SET category_id = $1 WHERE id = $2`, id, p); err != nil {
		t.Fatal(err)
	}
	if ok, err := (&mutationResolver{f.r}).DeleteCategory(contextAsOwner(f.ownerID), id); err != nil || !ok {
		t.Fatalf("delete: %v", err)
	}
	products, err := (&queryResolver{f.r}).Products(context.Background(), f.storeID, nil, nil, nil, nil)
	if err != nil || len(products) != 1 || products[0].CategoryID != nil {
		t.Fatalf("product must stay, without a category: %+v, %v", products, err)
	}
}

func TestProducts_SearchIsLiteralAndFilterByCategory(t *testing.T) {
	f := newOrderFixture(t, "search")
	mugs := f.category(t, "Mugs", "mugs")
	a := f.product(t, "mug-100", "5.00", 1)
	f.product(t, "plate", "5.00", 1)
	f.r.DB.Exec(context.Background(), `UPDATE products SET name = '100% Cotton Mug', category_id = $1 WHERE id = $2`, mugs, a)
	qr := &queryResolver{f.r}
	names := func(search, category *string) []string {
		t.Helper()
		ps, err := qr.Products(context.Background(), f.storeID, search, category, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range ps {
			out = append(out, p.Name)
		}
		return out
	}
	str := func(s string) *string { return &s }
	if got := names(str("%"), nil); len(got) != 1 || got[0] != "100% Cotton Mug" {
		t.Errorf(`search "%%" must match only names containing %%, got %v`, got)
	}
	if got := names(str("_"), nil); len(got) != 0 {
		t.Errorf(`search "_" must not match everything, got %v`, got)
	}
	if got := names(str("  cotton "), nil); len(got) != 1 {
		t.Errorf("search is trimmed and case-insensitive, got %v", got)
	}
	if got := names(nil, &mugs); len(got) != 1 || !strings.Contains(got[0], "Mug") {
		t.Errorf("category filter: got %v", got)
	}
}
