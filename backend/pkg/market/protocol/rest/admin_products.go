package rest

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"amg-ecommerce/backend/pkg/identity/user"
)

const adminProductFields = productFields + ",is_active"

var catalogCategories = []string{"Food Products", "Household Products", "School Supplies", "Office Supplies", "Essentials", "Souvenirs"}
var pesoPrice = regexp.MustCompile(`^[0-9]+(?:\.[0-9]{1,2})?$`)

type adminProduct struct {
	product
	Active bool `json:"active"`
}

type productInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Price       string `json:"price"`
	Image       string `json:"image"`
	Unit        string `json:"unit"`
}

func priceInCentavos(value string) (int64, bool) {
	if !pesoPrice.MatchString(value) {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(value, ".")
	cents, err := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 32)
	return cents, err == nil && cents > 0
}

func validCatalogText(value string, limit int) bool {
	return value != "" && utf8.RuneCountInString(value) <= limit && !strings.ContainsRune(value, 0)
}

func validImageReference(value string) bool {
	if !validCatalogText(value, 2048) || strings.ContainsRune(value, '\\') ||
		strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	ref, err := url.Parse(value)
	if err != nil || ref.User != nil {
		return false
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//") && ref.Host == "" && strings.HasPrefix(ref.Path, "/")
	}
	return ref.Scheme == "https" && ref.Hostname() != ""
}

func readProductInput(w http.ResponseWriter, r *http.Request) (productInput, int64, bool) {
	var input productInput
	if !decode(w, r, &input) {
		return input, 0, false
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Unit = strings.TrimSpace(input.Unit)
	input.Category = strings.TrimSpace(input.Category)
	input.Image = strings.TrimSpace(input.Image)
	cents, validPrice := priceInCentavos(strings.TrimSpace(input.Price))
	switch {
	case !validCatalogText(input.Name, 100), !validCatalogText(input.Description, 500), !validCatalogText(input.Unit, 35):
		problem(w, 400, "Enter a valid product name, description, and selling unit.")
	case !slices.Contains(catalogCategories, input.Category):
		problem(w, 400, "Choose an existing product category.")
	case !validPrice:
		problem(w, 400, "Enter a positive PHP price up to 21474836.47 with at most two decimal places.")
	case !validImageReference(input.Image):
		problem(w, 400, "Enter an HTTPS image URL or a path beginning with a single slash.")
	default:
		return input, cents, true
	}
	return input, 0, false
}

func readAdminProduct(row scanner) (adminProduct, error) {
	var item adminProduct
	err := scanProduct(row, &item.product, &item.Active)
	return item, err
}

func (s *Server) adminProducts(w http.ResponseWriter, r *http.Request, _ user.User) {
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+adminProductFields+" FROM products ORDER BY display_order,id")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	items := make([]adminProduct, 0)
	for rows.Next() {
		item, err := readAdminProduct(rows)
		if err != nil {
			internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, items)
}

func respondAdminProduct(w http.ResponseWriter, status int, row scanner) {
	item, err := readAdminProduct(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, 404, "Product not found.")
	case err != nil:
		internal(w, err)
	default:
		respond(w, status, item)
	}
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request, _ user.User) {
	input, cents, ok := readProductInput(w, r)
	if !ok {
		return
	}
	respondAdminProduct(w, 201, s.db.QueryRowContext(r.Context(), `
INSERT INTO products (id, name, description, category, price_cents, image, unit, stock, display_order)
VALUES (gen_random_uuid()::text,$1,$2,$3,$4,$5,$6,0,$7) RETURNING `+adminProductFields,
		input.Name, input.Description, input.Category, cents, input.Image, input.Unit, math.MaxInt32))
}

func (s *Server) editProduct(w http.ResponseWriter, r *http.Request, _ user.User) {
	input, cents, ok := readProductInput(w, r)
	if !ok {
		return
	}
	respondAdminProduct(w, 200, s.db.QueryRowContext(r.Context(), `
UPDATE products SET name=$2, description=$3, category=$4, price_cents=$5, image=$6, unit=$7
WHERE id=$1 RETURNING `+adminProductFields,
		r.PathValue("id"), input.Name, input.Description, input.Category, cents, input.Image, input.Unit))
}

func (s *Server) setProductAvailability(w http.ResponseWriter, r *http.Request, _ user.User) {
	var input struct {
		Active *bool `json:"active"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Active == nil {
		problem(w, 400, "Specify whether the product is active.")
		return
	}
	respondAdminProduct(w, 200, s.db.QueryRowContext(r.Context(),
		"UPDATE products SET is_active=$2 WHERE id=$1 RETURNING "+adminProductFields, r.PathValue("id"), *input.Active))
}
