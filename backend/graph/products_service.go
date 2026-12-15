package graph

// Products: the catalog a seller manages and shoppers browse.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	zlog "github.com/rs/zerolog/log"

	"cartly/backend/graph/model"
	"cartly/backend/internal/ai"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/shipping"
)

func (r *Resolver) createProduct(ctx context.Context, input model.NewProduct) (*model.Product, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	var storeOwner string
	err := r.DB.QueryRow(ctx, `SELECT user_id FROM stores WHERE id = $1`, input.StoreID).Scan(&storeOwner)
	if err != nil || storeOwner != user.UserID {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: you do not own this store")
	}

	if err := validName("product name", &input.Name, 255); err != nil {
		return nil, err
	}
	if input.Description != nil && len(*input.Description) > 1000 {
		return nil, apperr.New(apperr.BadInput, "description must be 1000 characters or fewer")
	}
	if err := validSlug(input.Slug); err != nil {
		return nil, err
	}
	price, err := validPrice(input.Price)
	if err != nil {
		return nil, err
	}
	if err := validStock(input.StockQuantity); err != nil {
		return nil, err
	}
	if err := r.checkCategory(ctx, input.CategoryID, input.StoreID); err != nil {
		return nil, err
	}
	if err := r.checkImageURL(ctx, input.ImageURL, ""); err != nil {
		return nil, err
	}

	var product model.Product
	err = r.DB.QueryRow(ctx,
		`INSERT INTO products (store_id, category_id, name, slug, description, price, stock_quantity, image_url, weight_grams)
      VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
      RETURNING id, store_id, category_id, name, slug, description, price, stock_quantity, image_url, weight_grams`,
		input.StoreID, input.CategoryID, input.Name, input.Slug, input.Description, price.String(), input.StockQuantity, input.ImageURL, input.WeightGrams).Scan(
		&product.ID, &product.StoreID, &product.CategoryID, &product.Name, &product.Slug, &product.Description, &product.Price, &product.StockQuantity, &product.ImageURL, &product.WeightGrams,
	)
	if err != nil {
		return nil, err
	}
	suggested := shipping.SuggestPackage(product.WeightGrams)
	product.SuggestedPackage = &suggested
	return &product, nil
}

func (r *Resolver) updateProduct(ctx context.Context, id string, input model.UpdateProductInput) (*model.Product, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	if input.Name != nil {
		if err := validName("product name", input.Name, 255); err != nil {
			return nil, err
		}
	}
	if input.Description != nil && len(*input.Description) > 1000 {
		return nil, apperr.New(apperr.BadInput, "description must be 1000 characters or fewer")
	}
	if input.Slug != nil {
		if err := validSlug(*input.Slug); err != nil {
			return nil, err
		}
	}
	var newPrice *string
	if input.Price != nil {
		price, err := validPrice(*input.Price)
		if err != nil {
			return nil, err
		}
		s := price.String()
		newPrice = &s
	}
	if input.StockQuantity != nil {
		if err := validStock(*input.StockQuantity); err != nil {
			return nil, err
		}
	}
	if input.CategoryID != nil {
		storeID, err := r.ownedProductStore(ctx, user.UserID, id)
		if err != nil {
			return nil, err
		}
		if err := r.checkCategory(ctx, input.CategoryID, storeID); err != nil {
			return nil, err
		}
	}
	if err := r.checkImageURL(ctx, input.ImageURL, id); err != nil {
		return nil, err
	}

	var product model.Product
	err := r.DB.QueryRow(ctx,
		`UPDATE products p
		 SET name = COALESCE($1, p.name),
		     category_id = COALESCE($2, p.category_id),
		     slug = COALESCE($3, p.slug),
		     description = COALESCE($4, p.description),
		     price = COALESCE($5, p.price),
		     stock_quantity = COALESCE($6, p.stock_quantity),
		     image_url = COALESCE($7, p.image_url),
		     weight_grams = COALESCE($8, p.weight_grams)
		 FROM stores s
		 WHERE p.store_id = s.id
		   AND p.id = $9
		   AND s.user_id = $10
		   AND p.archived_at IS NULL
		 RETURNING p.id, p.store_id, p.category_id, p.name, p.slug, p.description, p.price, p.stock_quantity, p.image_url, p.weight_grams`,
		input.Name, input.CategoryID, input.Slug, input.Description, newPrice, input.StockQuantity, input.ImageURL, input.WeightGrams, id, user.UserID,
	).Scan(&product.ID, &product.StoreID, &product.CategoryID, &product.Name, &product.Slug, &product.Description, &product.Price, &product.StockQuantity, &product.ImageURL, &product.WeightGrams)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "product not found or unauthorized")
	}
	suggested := shipping.SuggestPackage(product.WeightGrams)
	product.SuggestedPackage = &suggested
	return &product, nil
}

func (r *Resolver) deleteProduct(ctx context.Context, id string) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	return r.removeProduct(ctx, user.UserID, id)
}

func (r *Resolver) generateProductDescription(ctx context.Context, name string, keywords *string) (string, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return "", apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	if err := validName("product name", &name, 255); err != nil {
		return "", err
	}
	keywordStr := ""
	if keywords != nil {
		keywordStr = strings.TrimSpace(*keywords)
	}
	if utf8.RuneCountInString(keywordStr) > ai.MaxKeywordChars {
		return "", apperr.New(apperr.BadInput, "keywords must be %d characters or fewer", ai.MaxKeywordChars)
	}
	if r.Config.GroqAPIKey == "" {
		return "", apperr.New(apperr.Unavailable, "AI descriptions are not configured on this server")
	}
	if err := r.useAIQuota(ctx, user.UserID, "description"); err != nil {
		return "", err
	}

	description, err := ai.GenerateProductDescription(ctx, r.Config.GroqAPIKey, name, keywordStr)
	if err != nil {
		zlog.Error().Err(err).Msg("product description generation failed")
		return "", apperr.New(apperr.Unavailable, "could not generate a description, please try again later")
	}

	return description, nil
}

func (r *Resolver) products(ctx context.Context, storeID string, search *string, categoryID *string, limit *int32, offset *int32) ([]*model.Product, error) {
	pageLimit, pageOffset, err := productPage(limit, offset)
	if err != nil {
		return nil, err
	}

	query := `SELECT id, store_id, category_id, name, slug, description, price, stock_quantity, image_url, weight_grams
	          FROM products WHERE store_id = $1 AND archived_at IS NULL`
	args := []interface{}{storeID}
	argPos := 2

	if search != nil && len(*search) > MaxSearchLength {
		return nil, apperr.New(apperr.BadInput, "search must be at most %d characters", MaxSearchLength)
	}
	if search != nil && *search != "" {
		query += fmt.Sprintf(` AND name ILIKE $%d ESCAPE '\'`, argPos)
		args = append(args, "%"+likeEscape(*search)+"%")
		argPos++
	}

	if categoryID != nil {
		query += fmt.Sprintf(" AND category_id = $%d", argPos)
		args = append(args, *categoryID)
		argPos++
	}

	query += fmt.Sprintf(" ORDER BY id LIMIT $%d OFFSET $%d", argPos, argPos+1)
	args = append(args, pageLimit, pageOffset)

	rows, err := r.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var products []*model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(
			&p.ID, &p.StoreID, &p.CategoryID, &p.Name, &p.Slug,
			&p.Description, &p.Price, &p.StockQuantity, &p.ImageURL, &p.WeightGrams,
		); err != nil {
			return nil, err
		}
		suggested := shipping.SuggestPackage(p.WeightGrams)
		p.SuggestedPackage = &suggested
		products = append(products, &p)
	}
	return products, nil
}

func (r *Resolver) productBySlug(ctx context.Context, storeID string, slug string) (*model.Product, error) {
	var p model.Product
	err := r.DB.QueryRow(ctx,
		`SELECT id, store_id, category_id, name, slug, description, price, stock_quantity, image_url, weight_grams
		 FROM products WHERE store_id = $1 AND slug = $2 AND archived_at IS NULL`,
		storeID, slug,
	).Scan(&p.ID, &p.StoreID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQuantity, &p.ImageURL, &p.WeightGrams)
	if err != nil {
		return nil, nil
	}
	suggested := shipping.SuggestPackage(p.WeightGrams)
	p.SuggestedPackage = &suggested
	return &p, nil
}
