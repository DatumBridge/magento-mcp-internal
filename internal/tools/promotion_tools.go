package tools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/datumbridge/magento-mcp/internal/mcp"
)

// --- Simplified cart price rule conditions -------------------------------
//
// Magento's RuleInterface carries two ConditionInterface trees: "condition"
// (eligibility — when the rule applies to a cart) and "action_condition"
// (which cart items the discount action applies to). The full tree model
// (condition_type, aggregator_type, operator, attribute_name, value,
// nested conditions[]) is not exposed directly; instead these tools accept
// a few common, flattened limits and build the matching tree themselves:
//   - condition_category_ids / condition_sku_list: product-level limits.
//     Built as a "Product\Found" node (an item in the cart must match) in
//     "condition", and directly as a "Product\Combine" node in
//     "action_condition" (so the discount applies only to matching items).
//   - condition_min_subtotal / condition_min_qty: cart-level limits
//     (base_subtotal / total_qty), built as "Address" nodes in "condition"
//     only — a cart-level minimum does not restrict which items get
//     discounted, so it is never added to "action_condition".
//
// Supplying none of these leaves "condition"/"action_condition" unset, same
// as before this feature (rule applies to the whole cart, as any product in
// it is eligible).
const (
	conditionTypeCombine        = `Magento\SalesRule\Model\Rule\Condition\Combine`
	conditionTypeProductFound   = `Magento\SalesRule\Model\Rule\Condition\Product\Found`
	conditionTypeProductCombine = `Magento\SalesRule\Model\Rule\Condition\Product\Combine`
	conditionTypeProduct        = `Magento\SalesRule\Model\Rule\Condition\Product`
	conditionTypeAddress        = `Magento\SalesRule\Model\Rule\Condition\Address`
)

func combineConditionNode(conditionType string, children []map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"condition_type":  conditionType,
		"aggregator_type": "all",
		"value":           "1",
		"conditions":      children,
	}
}

func productAttrCondition(attributeName, value string) map[string]interface{} {
	return map[string]interface{}{
		"condition_type": conditionTypeProduct,
		"attribute_name": attributeName,
		"operator":       "()",
		"value":          value,
	}
}

func addressCondition(attributeName, operator, value string) map[string]interface{} {
	return map[string]interface{}{
		"condition_type": conditionTypeAddress,
		"attribute_name": attributeName,
		"operator":       operator,
		"value":          value,
	}
}

// buildSalesRuleConditions builds the simplified "condition" and
// "action_condition" trees from the flattened limits a tool caller gives.
// Both return values are nil when no limit was supplied.
func buildSalesRuleConditions(categoryIDs []int, skuList []string, minSubtotal float64, hasMinSubtotal bool, minQty float64, hasMinQty bool) (condition, actionCondition map[string]interface{}) {
	var productConditions []map[string]interface{}
	if len(categoryIDs) > 0 {
		strs := make([]string, len(categoryIDs))
		for i, id := range categoryIDs {
			strs[i] = strconv.Itoa(id)
		}
		productConditions = append(productConditions, productAttrCondition("category_ids", strings.Join(strs, ",")))
	}
	if len(skuList) > 0 {
		productConditions = append(productConditions, productAttrCondition("sku", strings.Join(skuList, ",")))
	}

	var eligibilityChildren []map[string]interface{}
	if len(productConditions) > 0 {
		eligibilityChildren = append(eligibilityChildren, combineConditionNode(conditionTypeProductFound, productConditions))
	}
	if hasMinSubtotal {
		eligibilityChildren = append(eligibilityChildren, addressCondition("base_subtotal", ">=", strconv.FormatFloat(minSubtotal, 'f', -1, 64)))
	}
	if hasMinQty {
		eligibilityChildren = append(eligibilityChildren, addressCondition("total_qty", ">=", strconv.FormatFloat(minQty, 'f', -1, 64)))
	}

	if len(eligibilityChildren) > 0 {
		condition = combineConditionNode(conditionTypeCombine, eligibilityChildren)
	}
	if len(productConditions) > 0 {
		actionCondition = combineConditionNode(conditionTypeProductCombine, productConditions)
	}
	return condition, actionCondition
}

// conditionProps are the shared, simplified condition parameters for
// create_sales_rule and update_sales_rule.
func conditionProps() map[string]interface{} {
	return map[string]interface{}{
		"condition_category_ids": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "integer"}, "description": "Limit the rule to carts containing a product in one of these category IDs, e.g. [12, 15]"},
		"condition_sku_list":     map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Limit the rule to carts containing one of these SKUs"},
		"condition_min_subtotal": map[string]interface{}{"type": "number", "description": "Limit the rule to carts whose subtotal (before discount) is at least this amount"},
		"condition_min_qty":      map[string]interface{}{"type": "number", "description": "Limit the rule to carts whose total item quantity is at least this amount"},
	}
}

func registerPromotionTools(add toolAdder) {
	add(
		"magento_list_sales_rules",
		"List discount sales rules and promotions in Magento using searchCriteria (pageSize, currentPage, name, is_active).",
		baseProps(map[string]interface{}{
			"page_size":    map[string]interface{}{"type": "integer", "description": "Page size (default 20)"},
			"current_page": map[string]interface{}{"type": "integer", "description": "Page number (default 1)"},
			"name":         map[string]interface{}{"type": "string", "description": "Filter by sales rule name"},
			"is_active":    map[string]interface{}{"type": "boolean", "description": "Filter active (true) or inactive (false) sales rules"},
		}),
		nil,
		handleMagentoListSalesRules,
	)

	add(
		"magento_get_sales_rule",
		"Retrieve sales rule / promotion details by rule ID.",
		baseProps(map[string]interface{}{
			"rule_id": map[string]interface{}{"type": "string", "description": "Sales rule entity ID"},
		}),
		[]string{"rule_id"},
		handleMagentoGetSalesRule,
	)

	add(
		"magento_delete_coupon",
		"Delete a discount coupon by Coupon ID in Magento.",
		baseProps(map[string]interface{}{
			"coupon_id": map[string]interface{}{"type": "string", "description": "Coupon entity ID"},
		}),
		[]string{"coupon_id"},
		handleMagentoDeleteCoupon,
	)

	add(
		"magento_create_sales_rule",
		"Create a new cart price rule / promotion (sales rule) in Magento: website, customer groups, discount action and amount, optional coupon, optional eligibility limits (category/SKU/minimum subtotal or quantity).",
		baseProps(mergeProps(map[string]interface{}{
			"name":                  map[string]interface{}{"type": "string", "description": "Sales rule name"},
			"description":           map[string]interface{}{"type": "string", "description": "Rule description"},
			"website_ids":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "integer"}, "description": "Website IDs the rule applies to, e.g. [1]"},
			"customer_group_ids":    map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "integer"}, "description": "Customer group IDs the rule applies to, e.g. [0,1,2,3]"},
			"simple_action":         map[string]interface{}{"type": "string", "description": "Discount action", "enum": []interface{}{"by_percent", "by_fixed", "cart_fixed", "buy_x_get_y"}},
			"discount_amount":       map[string]interface{}{"type": "number", "description": "Discount amount: percent or fixed amount depending on simple_action"},
			"coupon_type":           map[string]interface{}{"type": "string", "description": "Coupon type (default NO_COUPON)", "enum": []interface{}{"NO_COUPON", "SPECIFIC_COUPON", "AUTO"}},
			"coupon_code":           map[string]interface{}{"type": "string", "description": "Specific coupon code, required when coupon_type=SPECIFIC_COUPON"},
			"uses_per_coupon":       map[string]interface{}{"type": "integer", "description": "Maximum uses per coupon"},
			"uses_per_customer":     map[string]interface{}{"type": "integer", "description": "Maximum uses per customer"},
			"discount_qty":          map[string]interface{}{"type": "number", "description": "Maximum quantity of items the discount applies to"},
			"discount_step":         map[string]interface{}{"type": "integer", "description": "Step quantity, used with buy_x_get_y"},
			"apply_to_shipping":     map[string]interface{}{"type": "boolean", "description": "Apply discount to shipping amount too (default false)"},
			"is_active":             map[string]interface{}{"type": "boolean", "description": "Whether the rule is active (default true)"},
			"from_date":             map[string]interface{}{"type": "string", "description": "Start date YYYY-MM-DD"},
			"to_date":               map[string]interface{}{"type": "string", "description": "End date YYYY-MM-DD"},
			"stop_rules_processing": map[string]interface{}{"type": "boolean", "description": "Stop processing further rules once this one applies (default false)"},
			"simple_free_shipping":  map[string]interface{}{"type": "string", "description": "Free shipping mode (default NONE)", "enum": []interface{}{"NONE", "MATCHING_ITEMS_ONLY", "FREE_WITH_MATCHING_ITEMS"}},
		}, conditionProps())),
		[]string{"name", "website_ids", "customer_group_ids", "simple_action", "discount_amount"},
		handleMagentoCreateSalesRule,
	)

	add(
		"magento_update_sales_rule",
		"Update an existing sales rule / promotion by rule ID. Reads the current rule, merges only the fields you provide, then saves the full object (safer than a partial PUT, avoids resetting fields you did not send).",
		baseProps(mergeProps(map[string]interface{}{
			"rule_id":               map[string]interface{}{"type": "string", "description": "Sales rule entity ID"},
			"name":                  map[string]interface{}{"type": "string", "description": "Sales rule name"},
			"description":           map[string]interface{}{"type": "string", "description": "Rule description"},
			"website_ids":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "integer"}, "description": "Website IDs the rule applies to"},
			"customer_group_ids":    map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "integer"}, "description": "Customer group IDs the rule applies to"},
			"coupon_type":           map[string]interface{}{"type": "string", "description": "Coupon type", "enum": []interface{}{"NO_COUPON", "SPECIFIC_COUPON", "AUTO"}},
			"coupon_code":           map[string]interface{}{"type": "string", "description": "Specific coupon code"},
			"uses_per_coupon":       map[string]interface{}{"type": "integer", "description": "Maximum uses per coupon"},
			"uses_per_customer":     map[string]interface{}{"type": "integer", "description": "Maximum uses per customer"},
			"simple_action":         map[string]interface{}{"type": "string", "description": "Discount action", "enum": []interface{}{"by_percent", "by_fixed", "cart_fixed", "buy_x_get_y"}},
			"discount_amount":       map[string]interface{}{"type": "number", "description": "Discount amount"},
			"discount_qty":          map[string]interface{}{"type": "number", "description": "Maximum quantity of items the discount applies to"},
			"discount_step":         map[string]interface{}{"type": "integer", "description": "Step quantity, used with buy_x_get_y"},
			"apply_to_shipping":     map[string]interface{}{"type": "boolean", "description": "Apply discount to shipping amount too"},
			"is_active":             map[string]interface{}{"type": "boolean", "description": "Whether the rule is active"},
			"from_date":             map[string]interface{}{"type": "string", "description": "Start date YYYY-MM-DD"},
			"to_date":               map[string]interface{}{"type": "string", "description": "End date YYYY-MM-DD"},
			"stop_rules_processing": map[string]interface{}{"type": "boolean", "description": "Stop processing further rules once this one applies"},
			"simple_free_shipping":  map[string]interface{}{"type": "string", "description": "Free shipping mode", "enum": []interface{}{"NONE", "MATCHING_ITEMS_ONLY", "FREE_WITH_MATCHING_ITEMS"}},
		}, conditionProps())),
		[]string{"rule_id"},
		handleMagentoUpdateSalesRule,
	)

	add(
		"magento_generate_coupons",
		"Generate one or more discount coupon codes for an existing sales rule. The rule must use coupon_type=SPECIFIC_COUPON; call magento_get_sales_rule first if unsure.",
		baseProps(map[string]interface{}{
			"rule_id":            map[string]interface{}{"type": "string", "description": "Sales rule entity ID (must have coupon_type=SPECIFIC_COUPON)"},
			"quantity":           map[string]interface{}{"type": "integer", "description": "Number of coupon codes to generate (default 1)"},
			"length":             map[string]interface{}{"type": "integer", "description": "Length of each generated coupon code (default 12)"},
			"format":             map[string]interface{}{"type": "string", "description": "Coupon code character format (default alphanum)", "enum": []interface{}{"alphanum", "alpha", "num"}},
			"prefix":             map[string]interface{}{"type": "string", "description": "Optional prefix for each coupon code"},
			"suffix":             map[string]interface{}{"type": "string", "description": "Optional suffix for each coupon code"},
			"delimiter_at_every": map[string]interface{}{"type": "integer", "description": "Insert the delimiter every N characters"},
			"delimiter":          map[string]interface{}{"type": "string", "description": "Delimiter character to insert into the code"},
		}),
		[]string{"rule_id"},
		handleMagentoGenerateCoupons,
	)
}

func handleMagentoListSalesRules(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	pageSize := intArg(m, "page_size", 20)
	currentPage := intArg(m, "current_page", 1)

	q := url.Values{}
	fb := newFilterBuilder(q, pageSize, currentPage)

	if name := strArg(m, "name"); name != "" {
		fb.add("name", "%"+name+"%", "like")
	}
	if v, ok := m["is_active"]; ok && v != nil {
		active := boolArg(m, "is_active", true)
		val := "0"
		if active {
			val = "1"
		}
		fb.add("is_active", val, "eq")
	}

	c, cancel := ctx()
	defer cancel()
	data, _, err := client.Request(c, http.MethodGet, "/salesRules/search", q, nil)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	return rawResult(data)
}

func handleMagentoGetSalesRule(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	ruleID := strArg(m, "rule_id")
	if ruleID == "" {
		return mcp.ToolResultError("rule_id is required")
	}

	c, cancel := ctx()
	defer cancel()
	data, _, err := client.Request(c, http.MethodGet, fmt.Sprintf("/salesRules/%s", ruleID), url.Values{}, nil)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	return rawResult(data)
}

func handleMagentoDeleteCoupon(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	couponID := strArg(m, "coupon_id")
	if couponID == "" {
		return mcp.ToolResultError("coupon_id is required")
	}

	c, cancel := ctx()
	defer cancel()
	data, _, err := client.Request(c, http.MethodDelete, fmt.Sprintf("/coupons/%s", couponID), url.Values{}, nil)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	return rawResult(data)
}

func handleMagentoCreateSalesRule(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}

	name := strArg(m, "name")
	websiteIDs := intSliceArg(m, "website_ids")
	customerGroupIDs := intSliceArg(m, "customer_group_ids")
	simpleAction := strArg(m, "simple_action")
	discountAmount := floatArg(m, "discount_amount", -1)
	if name == "" || len(websiteIDs) == 0 || len(customerGroupIDs) == 0 || simpleAction == "" || discountAmount < 0 {
		return mcp.ToolResultError("name, website_ids, customer_group_ids, simple_action and discount_amount are required")
	}

	rule := map[string]interface{}{
		"name":               name,
		"website_ids":        websiteIDs,
		"customer_group_ids": customerGroupIDs,
		"simple_action":      simpleAction,
		"discount_amount":    discountAmount,
	}

	_, hasMinSubtotal := m["condition_min_subtotal"]
	_, hasMinQty := m["condition_min_qty"]
	condition, actionCondition := buildSalesRuleConditions(
		intSliceArg(m, "condition_category_ids"),
		stringSliceArg(m, "condition_sku_list"),
		floatArg(m, "condition_min_subtotal", 0), hasMinSubtotal,
		floatArg(m, "condition_min_qty", 0), hasMinQty,
	)
	if condition != nil {
		rule["condition"] = condition
	}
	if actionCondition != nil {
		rule["action_condition"] = actionCondition
	}
	if d := strArg(m, "description"); d != "" {
		rule["description"] = d
	}
	couponType := strArg(m, "coupon_type")
	if couponType == "" {
		couponType = "NO_COUPON"
	}
	rule["coupon_type"] = couponType
	if cc := strArg(m, "coupon_code"); cc != "" {
		rule["coupon_code"] = cc
	}
	if v, ok := m["uses_per_coupon"]; ok && v != nil {
		rule["uses_per_coupon"] = intArg(m, "uses_per_coupon", 0)
	}
	if v, ok := m["uses_per_customer"]; ok && v != nil {
		rule["uses_per_customer"] = intArg(m, "uses_per_customer", 0)
	}
	if v, ok := m["discount_qty"]; ok && v != nil {
		rule["discount_qty"] = floatArg(m, "discount_qty", 0)
	}
	if v, ok := m["discount_step"]; ok && v != nil {
		rule["discount_step"] = intArg(m, "discount_step", 0)
	}
	rule["apply_to_shipping"] = boolArg(m, "apply_to_shipping", false)
	rule["is_active"] = boolArg(m, "is_active", true)
	if fd := strArg(m, "from_date"); fd != "" {
		rule["from_date"] = fd
	}
	if td := strArg(m, "to_date"); td != "" {
		rule["to_date"] = td
	}
	rule["stop_rules_processing"] = boolArg(m, "stop_rules_processing", false)
	freeShipping := strArg(m, "simple_free_shipping")
	if freeShipping == "" {
		freeShipping = "NONE"
	}
	rule["simple_free_shipping"] = freeShipping

	c, cancel := ctx()
	defer cancel()
	data, _, err := client.Request(c, http.MethodPost, "/salesRules", url.Values{}, map[string]interface{}{"rule": rule})
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	return rawResult(data)
}

func handleMagentoUpdateSalesRule(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	ruleID := strArg(m, "rule_id")
	if ruleID == "" {
		return mcp.ToolResultError("rule_id is required")
	}

	c, cancel := ctx()
	defer cancel()
	current, _, err := client.Request(c, http.MethodGet, fmt.Sprintf("/salesRules/%s", ruleID), url.Values{}, nil)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}

	var rule map[string]interface{}
	if err := json.Unmarshal(current, &rule); err != nil {
		return mcp.ToolResultError("failed to parse current sales rule: " + err.Error())
	}

	// Merge only the fields the caller provided; string/number fields.
	stringFields := []string{"name", "description", "coupon_type", "coupon_code", "simple_action", "from_date", "to_date", "simple_free_shipping"}
	for _, k := range stringFields {
		if v, ok := m[k]; ok && v != nil {
			rule[k] = strArg(m, k)
		}
	}
	intFields := []string{"uses_per_coupon", "uses_per_customer", "discount_step"}
	for _, k := range intFields {
		if v, ok := m[k]; ok && v != nil {
			rule[k] = intArg(m, k, 0)
		}
	}
	numberFields := []string{"discount_amount", "discount_qty"}
	for _, k := range numberFields {
		if v, ok := m[k]; ok && v != nil {
			rule[k] = floatArg(m, k, 0)
		}
	}
	// Bool fields need an explicit "provided" check: boolArg's default cannot
	// tell "false was sent" apart from "nothing was sent".
	boolFields := []string{"is_active", "apply_to_shipping", "stop_rules_processing"}
	for _, k := range boolFields {
		if v, ok := m[k]; ok && v != nil {
			rule[k] = boolArg(m, k, false)
		}
	}
	if ids := intSliceArg(m, "website_ids"); len(ids) > 0 {
		rule["website_ids"] = ids
	}
	if ids := intSliceArg(m, "customer_group_ids"); len(ids) > 0 {
		rule["customer_group_ids"] = ids
	}
	_, hasCategoryIDs := m["condition_category_ids"]
	_, hasSKUList := m["condition_sku_list"]
	_, hasMinSubtotal := m["condition_min_subtotal"]
	_, hasMinQty := m["condition_min_qty"]
	if hasCategoryIDs || hasSKUList || hasMinSubtotal || hasMinQty {
		condition, actionCondition := buildSalesRuleConditions(
			intSliceArg(m, "condition_category_ids"),
			stringSliceArg(m, "condition_sku_list"),
			floatArg(m, "condition_min_subtotal", 0), hasMinSubtotal,
			floatArg(m, "condition_min_qty", 0), hasMinQty,
		)
		// condition/actionCondition are nil when every limit was cleared
		// (e.g. empty arrays and no min_*), which removes the previous
		// eligibility limits from the rule, same as an explicit "none".
		if condition != nil {
			rule["condition"] = condition
		} else {
			delete(rule, "condition")
		}
		if actionCondition != nil {
			rule["action_condition"] = actionCondition
		} else {
			delete(rule, "action_condition")
		}
	}
	rule["rule_id"] = intArg(m, "rule_id", toInt(rule["rule_id"]))

	data, _, err := client.Request(c, http.MethodPut, fmt.Sprintf("/salesRules/%s", ruleID), url.Values{}, map[string]interface{}{"rule": rule})
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	return rawResult(data)
}

func handleMagentoGenerateCoupons(args json.RawMessage) map[string]interface{} {
	client, m, err := clientFrom(args)
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}
	ruleID := strArg(m, "rule_id")
	if ruleID == "" {
		return mcp.ToolResultError("rule_id is required")
	}

	quantity := intArg(m, "quantity", 1)
	if quantity <= 0 {
		quantity = 1
	}
	length := intArg(m, "length", 12)
	if length <= 0 {
		length = 12
	}
	format := strArg(m, "format")
	if format == "" {
		format = "alphanum"
	}

	couponSpec := map[string]interface{}{
		"rule_id":  intArg(m, "rule_id", 0),
		"format":   format,
		"quantity": quantity,
		"length":   length,
	}
	if ruleIDNum, convErr := strconv.Atoi(ruleID); convErr == nil {
		couponSpec["rule_id"] = ruleIDNum
	}
	if prefix := strArg(m, "prefix"); prefix != "" {
		couponSpec["prefix"] = prefix
	}
	if suffix := strArg(m, "suffix"); suffix != "" {
		couponSpec["suffix"] = suffix
	}
	if v, ok := m["delimiter_at_every"]; ok && v != nil {
		couponSpec["delimiter_at_every"] = intArg(m, "delimiter_at_every", 0)
	}
	if delimiter := strArg(m, "delimiter"); delimiter != "" {
		couponSpec["delimiter"] = delimiter
	}

	c, cancel := ctx()
	defer cancel()
	data, _, err := client.Request(c, http.MethodPost, "/coupons/generate", url.Values{}, map[string]interface{}{"couponSpec": couponSpec})
	if err != nil {
		return mcp.ToolResultError(err.Error())
	}

	var codes []string
	if err := json.Unmarshal(data, &codes); err != nil {
		return rawResult(data)
	}
	return jsonResult(map[string]interface{}{
		"coupon_codes": codes,
		"count":        len(codes),
	})
}
