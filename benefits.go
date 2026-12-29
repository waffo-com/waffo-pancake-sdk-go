package pancake

import "context"

type BenefitsResource struct{ http *httpClient }
type BenefitLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}
type BenefitContent struct {
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	Links       []BenefitLink `json:"links,omitempty"`
}
type Benefit struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Type    string         `json:"type"`
	Status  string         `json:"status"`
	Content BenefitContent `json:"content"`
}
type BenefitResult struct {
	Benefit Benefit `json:"benefit"`
}
type BenefitReference struct {
	StoreID   string `json:"storeId"`
	BenefitID string `json:"benefitId"`
}
type CreateBenefitParams struct {
	StoreID string         `json:"storeId"`
	Name    string         `json:"name"`
	Type    string         `json:"type"`
	Content BenefitContent `json:"content"`
}
type UpdateBenefitParams struct {
	BenefitReference
	Name    string         `json:"name"`
	Content BenefitContent `json:"content"`
}
type SetProductBenefitParams struct {
	StoreID   string  `json:"storeId"`
	ProductID string  `json:"productId"`
	BenefitID *string `json:"benefitId"`
}
type ProductBenefitResult struct {
	ProductID string  `json:"productId"`
	BenefitID *string `json:"benefitId"`
}

func (r *BenefitsResource) Create(ctx context.Context, p CreateBenefitParams, opts ...RequestOption) (*BenefitResult, error) {
	if err := validateShortID("storeId", p.StoreID, "STO"); err != nil {
		return nil, err
	}
	out, _, err := postAction[BenefitResult](ctx, r.http, "/v1/actions/benefit/create-benefit", p, opts)
	return out, err
}

func (r *BenefitsResource) Update(ctx context.Context, p UpdateBenefitParams, opts ...RequestOption) (*BenefitResult, error) {
	if err := validateShortID("storeId", p.StoreID, "STO"); err != nil {
		return nil, err
	}
	if err := validateShortID("benefitId", p.BenefitID, "BNF"); err != nil {
		return nil, err
	}
	out, _, err := postAction[BenefitResult](ctx, r.http, "/v1/actions/benefit/update-benefit", p, opts)
	return out, err
}

func (r *BenefitsResource) Activate(ctx context.Context, p BenefitReference, opts ...RequestOption) (*BenefitResult, error) {
	if err := validateShortID("storeId", p.StoreID, "STO"); err != nil {
		return nil, err
	}
	if err := validateShortID("benefitId", p.BenefitID, "BNF"); err != nil {
		return nil, err
	}
	out, _, err := postAction[BenefitResult](ctx, r.http, "/v1/actions/benefit/activate-benefit", p, opts)
	return out, err
}

func (r *BenefitsResource) Deactivate(ctx context.Context, p BenefitReference, opts ...RequestOption) (*BenefitResult, error) {
	if err := validateShortID("storeId", p.StoreID, "STO"); err != nil {
		return nil, err
	}
	if err := validateShortID("benefitId", p.BenefitID, "BNF"); err != nil {
		return nil, err
	}
	out, _, err := postAction[BenefitResult](ctx, r.http, "/v1/actions/benefit/deactivate-benefit", p, opts)
	return out, err
}

func (r *BenefitsResource) SetProduct(ctx context.Context, p SetProductBenefitParams, opts ...RequestOption) (*ProductBenefitResult, error) {
	if err := validateShortID("storeId", p.StoreID, "STO"); err != nil {
		return nil, err
	}
	if err := validateShortID("productId", p.ProductID, "PROD"); err != nil {
		return nil, err
	}
	if p.BenefitID != nil {
		if err := validateShortID("benefitId", *p.BenefitID, "BNF"); err != nil {
			return nil, err
		}
	}
	out, _, err := postAction[ProductBenefitResult](ctx, r.http, "/v1/actions/benefit/set-product-benefits", p, opts)
	return out, err
}
