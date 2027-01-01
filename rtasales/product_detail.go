package rtasales

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// ProductDetail is the subset of RTA's appQuery/detail response used by the
// desktop UI: the product's display metadata and its product image URL. The
// image itself is hosted on RTA's public CDN.
type ProductDetail struct {
	ArticleCode string
	GoodsName   string
	Brand       string
	Spec        string
	ItemNum     string
	ImageURL    string
}

// ProductDetail fetches the warehouse-style product detail (including
// imgUriPath) for one article at an authorized business store. businessStoreID
// is the public business store ID ("107"), not RTA's internal shopId; the
// mapping stays inside the client.
func (c *Client) ProductDetail(ctx context.Context, businessStoreID, articleCode string) (ProductDetail, error) {
	const operation = "load product detail"
	articleCode = strings.TrimSpace(articleCode)
	if articleCode == "" || len(articleCode) > 64 || strings.ContainsAny(articleCode, " \t\r\n&=") {
		return ProductDetail{}, &InputError{Field: "ArticleCode", Message: "is invalid"}
	}
	record, err := c.resolveStore(ctx, businessStoreID)
	if err != nil {
		return ProductDetail{}, err
	}
	form := url.Values{
		"shopId": {record.upstreamID},
		"rfId":   {articleCode},
	}
	encoded := form.Encode()
	body, err := c.doAuthenticated(ctx, operation, func(ctx context.Context) (*http.Request, error) {
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.authStores+"/appQuery/detail", strings.NewReader(encoded))
		if requestErr == nil {
			setCommonHeaders(request)
			request.Header.Set("Accept", "application/json, text/plain, */*")
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.Header.Set("Origin", "https://partner.rta-os.com")
			request.Header.Set("Referer", "https://partner.rta-os.com/")
		}
		return request, requestErr
	})
	if err != nil {
		return ProductDetail{}, err
	}
	envelope, err := decodeSuccessfulEnvelope(body, operation)
	if err != nil {
		return ProductDetail{}, err
	}
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(envelope.Data))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return ProductDetail{}, &ProtocolError{Operation: operation, Message: "invalid product detail data", Err: err}
	}
	field := func(key string) string {
		value, ok := payload[key]
		if !ok || value == nil {
			return ""
		}
		return strings.TrimSpace(stringFrom(value))
	}
	detail := ProductDetail{
		ArticleCode: firstNonEmpty(field("goodMaterialCode"), articleCode),
		GoodsName:   field("goodsName"),
		Brand:       field("brand"),
		Spec:        field("format"),
		ItemNum:     field("itemNum"),
		ImageURL:    field("imgUriPath"),
	}
	return detail, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
