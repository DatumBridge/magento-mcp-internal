package tools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// pricingTestCreds builds a credentials_json bundle pointing at srv, matching
// the OAuth1 bundle shape other handler tests in this package use.
func pricingTestCreds(srv *httptest.Server) string {
	return fmt.Sprintf(`{"base_url":"%s","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, srv.URL)
}

func pricingArgs(t *testing.T, creds string, extra map[string]interface{}) json.RawMessage {
	t.Helper()
	m := map[string]interface{}{"credentials_json": creds}
	for k, v := range extra {
		m[k] = v
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	return raw
}

func pricingContent(t *testing.T, res map[string]interface{}) string {
	t.Helper()
	content, ok := res["content"].([]map[string]string)
	if !ok || len(content) == 0 {
		t.Fatalf("unexpected content shape: %+v", res)
	}
	return content[0]["text"]
}

// ---- create_sales_rule ----

func TestHandleCreateSalesRuleSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rest/V1/salesRules" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		rule, _ := body["rule"].(map[string]interface{})
		if rule["name"] != "Summer Sale 15%" {
			t.Errorf("expected rule.name Summer Sale 15%%, got %v", rule["name"])
		}
		if rule["coupon_type"] != "NO_COUPON" {
			t.Errorf("expected default coupon_type NO_COUPON, got %v", rule["coupon_type"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rule_id":42,"name":"Summer Sale 15%","is_active":true,"coupon_type":"NO_COUPON","simple_action":"by_percent","discount_amount":15}`))
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"name":               "Summer Sale 15%",
		"website_ids":        []int{1},
		"customer_group_ids": []int{0, 1, 2, 3},
		"simple_action":      "by_percent",
		"discount_amount":    15,
	})
	res := handlers["magento_create_sales_rule"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["rule_id"] != float64(42) {
		t.Errorf("expected rule_id 42, got %v", parsed["rule_id"])
	}
}

func TestHandleCreateSalesRuleWithConditions(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		rule, _ := body["rule"].(map[string]interface{})

		condition, ok := rule["condition"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected rule.condition to be set, got %v", rule["condition"])
		}
		if condition["condition_type"] != conditionTypeCombine {
			t.Errorf("expected condition root type Combine, got %v", condition["condition_type"])
		}
		children, _ := condition["conditions"].([]interface{})
		if len(children) != 2 {
			t.Fatalf("expected 2 condition children (Product\\Found + Address), got %d: %v", len(children), children)
		}
		found, _ := children[0].(map[string]interface{})
		if found["condition_type"] != conditionTypeProductFound {
			t.Errorf("expected first child Product\\Found, got %v", found["condition_type"])
		}
		foundChildren, _ := found["conditions"].([]interface{})
		if len(foundChildren) != 1 {
			t.Fatalf("expected 1 Product condition under Found, got %d", len(foundChildren))
		}
		prodCond, _ := foundChildren[0].(map[string]interface{})
		if prodCond["attribute_name"] != "category_ids" || prodCond["value"] != "12" {
			t.Errorf("expected category_ids=12 product condition, got %v", prodCond)
		}
		addr, _ := children[1].(map[string]interface{})
		if addr["condition_type"] != conditionTypeAddress || addr["attribute_name"] != "base_subtotal" || addr["value"] != "100" {
			t.Errorf("expected base_subtotal>=100 address condition, got %v", addr)
		}

		actionCondition, ok := rule["action_condition"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected rule.action_condition to be set, got %v", rule["action_condition"])
		}
		if actionCondition["condition_type"] != conditionTypeProductCombine {
			t.Errorf("expected action_condition root type Product\\Combine, got %v", actionCondition["condition_type"])
		}
		actionChildren, _ := actionCondition["conditions"].([]interface{})
		if len(actionChildren) != 1 {
			t.Fatalf("expected 1 product condition in action_condition, got %d", len(actionChildren))
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rule_id":43,"name":"Shoes Sale","is_active":true}`))
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"name":                   "Shoes Sale",
		"website_ids":            []int{1},
		"customer_group_ids":     []int{0, 1},
		"simple_action":          "by_percent",
		"discount_amount":        10,
		"condition_category_ids": []int{12},
		"condition_min_subtotal": 100,
	})
	res := handlers["magento_create_sales_rule"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
}

func TestHandleCreateSalesRuleMissingRequired(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"name": "Summer Sale 15%",
	})
	res := handlers["magento_create_sales_rule"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing fields, got: %+v", res)
	}
}

// ---- update_sales_rule ----

const currentSalesRuleJSON = `{
	"rule_id": 42,
	"name": "Summer Sale 15%",
	"is_active": true,
	"coupon_type": "NO_COUPON",
	"simple_action": "by_percent",
	"discount_amount": 15,
	"website_ids": [1],
	"customer_group_ids": [0,1,2,3]
}`

func TestHandleUpdateSalesRuleSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path != "/rest/V1/salesRules/42" {
				t.Errorf("unexpected GET path: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(currentSalesRuleJSON))
		case http.MethodPut:
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			rule, _ := body["rule"].(map[string]interface{})
			if rule["discount_amount"] != float64(20) {
				t.Errorf("expected discount_amount 20, got %v", rule["discount_amount"])
			}
			if rule["name"] != "Summer Sale 15%" {
				t.Errorf("expected untouched name to stay, got %v", rule["name"])
			}
			if rule["is_active"] != true {
				t.Errorf("expected untouched is_active to stay true, got %v", rule["is_active"])
			}
			_, _ = w.Write([]byte(`{"rule_id":42,"name":"Summer Sale 15%","is_active":true,"discount_amount":20}`))
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"rule_id":         "42",
		"discount_amount": 20,
	})
	res := handlers["magento_update_sales_rule"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
}

func TestHandleUpdateSalesRuleExplicitFalse(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(currentSalesRuleJSON))
		case http.MethodPut:
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			rule, _ := body["rule"].(map[string]interface{})
			if rule["is_active"] != false {
				t.Errorf("expected is_active to become false, got %v", rule["is_active"])
			}
			// Fields not sent in this call must keep their GET value.
			if rule["discount_amount"] != float64(15) {
				t.Errorf("expected discount_amount to stay 15, got %v", rule["discount_amount"])
			}
			if rule["simple_action"] != "by_percent" {
				t.Errorf("expected simple_action to stay by_percent, got %v", rule["simple_action"])
			}
			_, _ = w.Write([]byte(`{"rule_id":42,"is_active":false}`))
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"rule_id":   "42",
		"is_active": false,
	})
	res := handlers["magento_update_sales_rule"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
}

func TestHandleUpdateSalesRuleMissingRuleID(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"discount_amount": 20,
	})
	res := handlers["magento_update_sales_rule"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing rule_id, got: %+v", res)
	}
}

// ---- generate_coupons ----

func TestHandleGenerateCouponsSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rest/V1/coupons/generate" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		spec, _ := body["couponSpec"].(map[string]interface{})
		if spec["rule_id"] != float64(42) {
			t.Errorf("expected couponSpec.rule_id 42, got %v", spec["rule_id"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["A1B2C3D4E5F6"]`))
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"rule_id":  "42",
		"quantity": 1,
	})
	res := handlers["magento_generate_coupons"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	codes, ok := parsed["coupon_codes"].([]interface{})
	if !ok || len(codes) != 1 || codes[0] != "A1B2C3D4E5F6" {
		t.Errorf("expected coupon_codes [A1B2C3D4E5F6], got %v", parsed["coupon_codes"])
	}
	if parsed["count"] != float64(1) {
		t.Errorf("expected count 1, got %v", parsed["count"])
	}
}

func TestHandleGenerateCouponsFallbackRawResult(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Not a []string: the handler must fall back to rawResult instead of panicking or erroring.
		_, _ = w.Write([]byte(`{"error":"unexpected shape"}`))
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"rule_id": "7",
	})
	res := handlers["magento_generate_coupons"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["error"] != "unexpected shape" {
		t.Errorf("expected fallback raw result to contain original body, got %v", parsed)
	}
	if _, has := parsed["coupon_codes"]; has {
		t.Errorf("did not expect coupon_codes in fallback raw result, got %v", parsed)
	}
}

func TestHandleGenerateCouponsMissingRuleID(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"quantity": 5,
	})
	res := handlers["magento_generate_coupons"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing rule_id, got: %+v", res)
	}
}

// ---- set_special_price ----

func TestHandleSetSpecialPriceSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path != "/rest/V1/products/24-MB01" {
				t.Errorf("unexpected GET path: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"sku":"24-MB01","price":69.99,"custom_attributes":[]}`))
		case http.MethodPut:
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			prod, _ := body["product"].(map[string]interface{})
			cas, _ := prod["custom_attributes"].([]interface{})
			found := false
			for _, c := range cas {
				cm, _ := c.(map[string]interface{})
				if cm["attribute_code"] == "special_price" {
					found = true
					if cm["value"] != "59.99" {
						t.Errorf("expected special_price value \"59.99\", got %v", cm["value"])
					}
				}
			}
			if !found {
				t.Errorf("expected special_price custom_attribute in PUT body, got %v", cas)
			}
			_, _ = w.Write([]byte(`{"sku":"24-MB01"}`))
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"sku":               "24-MB01",
		"special_price":     59.99,
		"special_from_date": "2026-01-01",
		"special_to_date":   "2026-01-31",
	})
	res := handlers["magento_set_special_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["price"] != float64(69.99) {
		t.Errorf("expected base price 69.99, got %v", parsed["price"])
	}
	if parsed["old_special_price"] != float64(0) {
		t.Errorf("expected old_special_price 0, got %v", parsed["old_special_price"])
	}
	if parsed["special_price"] != float64(59.99) {
		t.Errorf("expected special_price 59.99, got %v", parsed["special_price"])
	}
	if parsed["success"] != true {
		t.Errorf("expected success true, got %v", parsed["success"])
	}
}

func TestHandleSetSpecialPriceClear(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"sku":"24-MB01","price":69.99,"custom_attributes":[
				{"attribute_code":"special_price","value":"59.99"},
				{"attribute_code":"special_from_date","value":"2026-01-01"},
				{"attribute_code":"special_to_date","value":"2026-01-31"}
			]}`))
		case http.MethodPut:
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			prod, _ := body["product"].(map[string]interface{})
			cas, _ := prod["custom_attributes"].([]interface{})
			if len(cas) != 3 {
				t.Errorf("expected 3 cleared custom_attributes, got %d", len(cas))
			}
			for _, c := range cas {
				cm, _ := c.(map[string]interface{})
				if cm["value"] != "" {
					t.Errorf("expected cleared value \"\", got %v for %v", cm["value"], cm["attribute_code"])
				}
			}
			_, _ = w.Write([]byte(`{"sku":"24-MB01"}`))
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"sku":   "24-MB01",
		"clear": true,
	})
	res := handlers["magento_set_special_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["old_special_price"] != float64(59.99) {
		t.Errorf("expected old_special_price 59.99, got %v", parsed["old_special_price"])
	}
	if parsed["special_price"] != float64(0) {
		t.Errorf("expected special_price 0 after clear, got %v", parsed["special_price"])
	}
}

func TestHandleSetSpecialPriceMissingSKU(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"special_price": 59.99,
	})
	res := handlers["magento_set_special_price"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing sku, got: %+v", res)
	}
}

func TestHandleSetSpecialPriceMissingPriceAndClear(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"sku": "24-MB01",
	})
	res := handlers["magento_set_special_price"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing special_price/clear, got: %+v", res)
	}
}

// ---- bulk_update_price ----

func TestHandleBulkUpdatePriceItemsSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/V1/products":
			_, _ = w.Write([]byte(`{"items":[
				{"sku":"24-MB01","price":54.99},
				{"sku":"24-MB02","price":60.00}
			]}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`{"sku":"ok"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"items": []map[string]interface{}{
			{"sku": "24-MB01", "price": 59.99},
			{"sku": "24-MB02", "price": 64.99},
		},
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["total_items"] != float64(2) || parsed["updated_count"] != float64(2) || parsed["failed_count"] != float64(0) {
		t.Errorf("unexpected counts: %+v", parsed)
	}
	results, ok := parsed["results"].([]interface{})
	if !ok || len(results) != 2 {
		t.Fatalf("expected 2 results, got %v", parsed["results"])
	}
	bySku := map[string]map[string]interface{}{}
	for _, r := range results {
		rm, _ := r.(map[string]interface{})
		bySku[rm["sku"].(string)] = rm
	}
	a, ok := bySku["24-MB01"]
	if !ok {
		t.Fatalf("missing result for 24-MB01: %v", results)
	}
	if a["old_price"] != float64(54.99) {
		t.Errorf("expected 24-MB01 old_price 54.99 (looked up before the PUT), got %v", a["old_price"])
	}
	if a["new_price"] != float64(59.99) {
		t.Errorf("expected 24-MB01 new_price 59.99, got %v", a["new_price"])
	}
	b, ok := bySku["24-MB02"]
	if !ok {
		t.Fatalf("missing result for 24-MB02: %v", results)
	}
	if b["old_price"] != float64(60.00) {
		t.Errorf("expected 24-MB02 old_price 60, got %v", b["old_price"])
	}
	if parsed["success"] != true {
		t.Errorf("expected success true, got %v", parsed["success"])
	}
}

func TestHandleBulkUpdatePriceSkusPercentSuccess(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/V1/products":
			_, _ = w.Write([]byte(`{"items":[
				{"sku":"SKU-A","price":100},
				{"sku":"SKU-B","price":200}
			]}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`{"sku":"ok"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"skus":    []string{"SKU-A", "SKU-B"},
		"percent": -10,
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	results, ok := parsed["results"].([]interface{})
	if !ok || len(results) != 2 {
		t.Fatalf("expected 2 results, got %v", parsed["results"])
	}
	bySku := map[string]map[string]interface{}{}
	for _, r := range results {
		rm, _ := r.(map[string]interface{})
		bySku[rm["sku"].(string)] = rm
	}
	a, ok := bySku["SKU-A"]
	if !ok {
		t.Fatalf("missing result for SKU-A: %v", results)
	}
	if a["old_price"] != float64(100) {
		t.Errorf("expected SKU-A old_price 100, got %v", a["old_price"])
	}
	if a["new_price"] != float64(90) {
		t.Errorf("expected SKU-A new_price 90, got %v", a["new_price"])
	}
	b, ok := bySku["SKU-B"]
	if !ok {
		t.Fatalf("missing result for SKU-B: %v", results)
	}
	if b["old_price"] != float64(200) {
		t.Errorf("expected SKU-B old_price 200, got %v", b["old_price"])
	}
	if b["new_price"] != float64(180) {
		t.Errorf("expected SKU-B new_price 180, got %v", b["new_price"])
	}
}

func TestHandleBulkUpdatePriceSkuNotFound(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/V1/products":
			_, _ = w.Write([]byte(`{"items":[{"sku":"SKU-A","price":100}]}`))
		case r.Method == http.MethodPut:
			if r.URL.Path != "/rest/V1/products/SKU-A" {
				t.Errorf("unexpected PUT for a SKU that should not be updated: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"sku":"ok"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"skus":    []string{"SKU-A", "NOT-A-SKU"},
		"percent": -10,
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected tool error: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["updated_count"] != float64(1) || parsed["failed_count"] != float64(1) {
		t.Errorf("unexpected counts: %+v", parsed)
	}
	failedItems, ok := parsed["failed_items"].([]interface{})
	if !ok || len(failedItems) != 1 {
		t.Fatalf("expected 1 failed item, got %v", parsed["failed_items"])
	}
	fi, _ := failedItems[0].(map[string]interface{})
	if fi["sku"] != "NOT-A-SKU" {
		t.Errorf("expected failed sku NOT-A-SKU, got %v", fi["sku"])
	}
	if parsed["success"] != false {
		t.Errorf("expected success false when a sku failed, got %v", parsed["success"])
	}
}

func TestHandleBulkUpdatePriceItemMissingPrice(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"items": []map[string]interface{}{
			{"sku": "24-MB01"},
		},
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for item missing price, got: %+v", res)
	}
}

func TestHandleBulkUpdatePriceItemsDuplicateSKU(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	putCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/V1/products":
			_, _ = w.Write([]byte(`{"items":[{"sku":"24-MB01","price":50}]}`))
		case r.Method == http.MethodPut:
			putCount++
			_, _ = w.Write([]byte(`{"sku":"ok"}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	_, handlers := Register()
	raw := pricingArgs(t, pricingTestCreds(srv), map[string]interface{}{
		"items": []map[string]interface{}{
			{"sku": "24-MB01", "price": 55},
			{"sku": "24-MB01", "price": 59.99},
		},
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] == true {
		t.Fatalf("unexpected error result: %+v", res)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingContent(t, res)), &parsed); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}
	if parsed["total_items"] != float64(1) {
		t.Errorf("expected duplicate sku to be deduplicated into 1 item, got total_items=%v", parsed["total_items"])
	}
	if putCount != 1 {
		t.Errorf("expected exactly 1 PUT for the deduplicated sku, got %d", putCount)
	}
}

func TestHandleBulkUpdatePriceOverLimit(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	var items []map[string]interface{}
	for i := 0; i < 101; i++ {
		items = append(items, map[string]interface{}{"sku": fmt.Sprintf("SKU-%d", i), "price": 10})
	}
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"items": items,
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for more than 100 items, got: %+v", res)
	}
}

func TestHandleBulkUpdatePriceMissingRequired(t *testing.T) {
	t.Setenv("MAGENTO_TOOLS", "")
	_, handlers := Register()
	raw := pricingArgs(t, `{"base_url":"https://x.com","consumer_key":"ck","consumer_secret":"cs","access_token":"at","access_token_secret":"ats"}`, map[string]interface{}{
		"percent": -10,
	})
	res := handlers["magento_bulk_update_price"](raw)
	if res["isError"] != true {
		t.Fatalf("expected error result for missing items/skus+percent, got: %+v", res)
	}
}
