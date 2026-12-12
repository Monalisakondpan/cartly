package graph

import (
	"context"
	"strings"
	"testing"

	"cartly/backend/graph/model"
)

func TestDeleteProduct_UnorderedIsDeleted(t *testing.T) {
	f := newOrderFixture(t, "del-plain")
	p := f.product(t, "plain", "5.00", 3)
	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); !ok || err != nil {
		t.Fatalf("delete: %v %v", ok, err)
	}
	var n int
	f.r.DB.QueryRow(context.Background(), `SELECT COUNT(*) FROM products WHERE id = $1`, p).Scan(&n)
	if n != 0 {
		t.Error("product without orders should be removed")
	}
}

func TestDeleteProduct_OrderedIsArchivedAndHistoryKept(t *testing.T) {
	f := newOrderFixture(t, "del-ordered")
	p := f.product(t, "ordered", "5.00", 3)
	o, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); !ok || err != nil {
		t.Fatalf("deleting an ordered product must succeed (archive), got %v %v", ok, err)
	}

	q := &queryResolver{f.r}
	list, _ := q.Products(context.Background(), f.storeID, nil, nil, nil, nil)
	if len(list) != 0 {
		t.Error("archived product still listed in the store")
	}
	if got, _ := q.ProductBySlug(context.Background(), f.storeID, "ordered"); got != nil {
		t.Error("archived product page still reachable")
	}
	if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("archived product must not be orderable: %v", err)
	}
	orders, _ := q.MyOrders(contextAsOwner(f.ownerID), nil, nil)
	if len(orders) != 1 || orders[0].ID != o.ID || len(orders[0].Items) != 1 {
		t.Error("order history lost")
	}

	// The slug is free again for a new product.
	if _, err := (&mutationResolver{f.r}).CreateProduct(contextAsOwner(f.ownerID), model.NewProduct{
		StoreID: f.storeID, Name: "New", Slug: "ordered", Price: 3, StockQuantity: 1}); err != nil {
		t.Errorf("slug of an archived product should be reusable: %v", err)
	}
	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); ok || err == nil {
		t.Error("deleting an already archived product should report not found")
	}
}

func TestProduct_CannotUseAnotherStoresCategory(t *testing.T) {
	mine := newOrderFixture(t, "cat-mine")
	theirs := newOrderFixture(t, "cat-theirs")
	ctx := context.Background()
	var foreignCat, ownCat string
	theirs.r.DB.QueryRow(ctx, `INSERT INTO categories (store_id, name, slug) VALUES ($1, 'Theirs', 'theirs') RETURNING id`, theirs.storeID).Scan(&foreignCat)
	mine.r.DB.QueryRow(ctx, `INSERT INTO categories (store_id, name, slug) VALUES ($1, 'Mine', 'mine') RETURNING id`, mine.storeID).Scan(&ownCat)
	mr := &mutationResolver{mine.r}
	owner := contextAsOwner(mine.ownerID)

	if _, err := mr.CreateProduct(owner, model.NewProduct{StoreID: mine.storeID, CategoryID: &foreignCat, Name: "X", Slug: "x", Price: 1, StockQuantity: 1}); err == nil {
		t.Error("create with another store's category was accepted")
	}
	p, err := mr.CreateProduct(owner, model.NewProduct{StoreID: mine.storeID, CategoryID: &ownCat, Name: "Y", Slug: "y", Price: 1, StockQuantity: 1})
	if err != nil {
		t.Fatalf("own category rejected: %v", err)
	}
	if _, err := mr.UpdateProduct(owner, p.ID, model.UpdateProductInput{CategoryID: &foreignCat}); err == nil {
		t.Error("update to another store's category was accepted")
	}
	var cat string
	mine.r.DB.QueryRow(ctx, `SELECT category_id FROM products WHERE id = $1`, p.ID).Scan(&cat)
	if cat != ownCat {
		t.Errorf("category changed to %s", cat)
	}
}

func TestSlugsAreValidatedEverywhere(t *testing.T) {
	f := newOrderFixture(t, "slugs")
	mr := &mutationResolver{f.r}
	owner := contextAsOwner(f.ownerID)
	bad := "My Mug/2"
	if _, err := mr.CreateProduct(owner, model.NewProduct{StoreID: f.storeID, Name: "Mug", Slug: bad, Price: 1, StockQuantity: 1}); err == nil {
		t.Error("product with a bad slug was created")
	}
	if _, err := mr.CreateCategory(owner, model.NewCategory{StoreID: f.storeID, Name: "Cups", Slug: bad}); err == nil {
		t.Error("category with a bad slug was created")
	}
	if _, err := mr.CreateCategory(owner, model.NewCategory{StoreID: f.storeID, Name: "  ", Slug: "cups"}); err == nil {
		t.Error("category with a blank name was created")
	}
	if _, err := mr.UpdateStore(owner, model.UpdateStoreInput{Slug: &bad}); err == nil {
		t.Error("store slug changed to a bad value")
	}
	p, err := mr.CreateProduct(owner, model.NewProduct{StoreID: f.storeID, Name: "  Mug  ", Slug: "mug", Price: 1, StockQuantity: 1})
	if err != nil {
		t.Fatalf("valid product rejected: %v", err)
	}
	if p.Name != "Mug" {
		t.Errorf("name not trimmed: %q", p.Name)
	}
}

func TestProductImageMustBeOurUpload(t *testing.T) {
	f := newOrderFixture(t, "images")
	mr := &mutationResolver{f.r}
	owner := contextAsOwner(f.ownerID)
	base := "http://localhost:8080"
	if f.r.Config != nil && f.r.Config.UploadBaseURL != "" {
		base = f.r.Config.UploadBaseURL
	}
	outside := "https://tracker.example/pixel.gif"
	if _, err := mr.CreateProduct(owner, model.NewProduct{StoreID: f.storeID, Name: "A", Slug: "a", Price: 1, StockQuantity: 1, ImageURL: &outside}); err == nil {
		t.Error("outside image accepted on create")
	}
	ours := base + "/uploads/0123456789abcdef0123456789abcdef.jpg"
	p, err := mr.CreateProduct(owner, model.NewProduct{StoreID: f.storeID, Name: "B", Slug: "b", Price: 1, StockQuantity: 1, ImageURL: &ours})
	if err != nil {
		t.Fatalf("own upload rejected: %v", err)
	}
	if _, err := mr.UpdateProduct(owner, p.ID, model.UpdateProductInput{ImageURL: &outside}); err == nil {
		t.Error("outside image accepted on update")
	}
	// An image saved before the rule existed can still be kept unchanged.
	legacy := "https://old.example/photo.jpg"
	f.r.DB.Exec(context.Background(), `UPDATE products SET image_url = $1 WHERE id = $2`, legacy, p.ID)
	name := "B2"
	if _, err := mr.UpdateProduct(owner, p.ID, model.UpdateProductInput{Name: &name, ImageURL: &legacy}); err != nil {
		t.Errorf("unchanged legacy image blocked an edit: %v", err)
	}
}
