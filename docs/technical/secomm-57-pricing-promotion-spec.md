# SECOMM-57 — Port pricing & promotion tools to `magento-mcp-internal`

## Nguồn

4 tool mới đã làm, review 2 vòng, test đầy đủ trên repo `MCP/magento-mcp`
(nhánh `CR/SECOMM-57-pricing-promotion-tools`, đã mở MR #11 vào `uat`):

- `create_sales_rule`, `update_sales_rule` (sales rule CRUD + simplified
  eligibility conditions)
- `generate_coupons`
- `set_special_price`, `bulk_update_price` (trong `product_tools.go`)

## Khác biệt giữa 2 repo cần điều chỉnh khi port

| | `magento-mcp` (nguồn) | `magento-mcp-internal` (đích) |
|---|---|---|
| Tiền tố tool | `magento_external_` | `magento_` |
| `annotateRelated`/`toolParamRelated` | có 2 bộ map (`paramRelated` + `publicParamRelated`) do có nhóm `public_*` | chỉ có 1 bộ `paramRelated`, không có override theo tiền tố `public_` |
| `successTools` | có map riêng, `outs` chỉ thêm `success` khi tool có trong map | **không có** `successTools`; `formatToolDescription` luôn thêm `success` khi `toolOutputs[name]` rỗng, hoặc nối `outs + ", success"` khi có — tức mọi tool đều coi như trả `success`. **Port sang internal không cần thêm gì vào `successTools` (không tồn tại); giữ `toolOutputs` đúng field, hành vi output annotation tự khớp theo logic sẵn có của repo đích.** |
| `toInt` helper | có trong `product_tools.go` | **có sẵn**, giống y nguyên — dùng lại được |
| `toFloat` helper | có | có sẵn, giống nguyên — dùng lại được |
| `mergeProps`, `intSliceArg` | mới thêm ở `helpers.go` (vòng 2) | **chưa có** — cần thêm nguyên văn |
| `sync`, `math`, `os` imports trong `product_tools.go` | đã có (worker pool bulk price) | `product_tools.go` đích đã có `math`; cần thêm `sync`, `os` |
| `lookupCurrentPrices`, `bulkPriceWorkerCount`, `bulkPriceItem`, `bulkPriceResult` | mới (vòng 2, rollback cả 2 nhánh) | chưa có — thêm nguyên văn, chỉ đổi tên tool ở `add(...)` |
| `registry_docs` | dùng tên file `magento_external_*.md` | đổi tên file + nội dung sang `magento_*.md` (bỏ "_external_" trong câu chữ nếu có nhắc) |
| Test tổng tool count | 71 → 76 (full scope) | hiện 49 → cộng 4 tool mới (không có `generate_coupons` tách biệt — thực ra 4 tool handler mới, nhưng tool mới thêm là: `create_sales_rule`, `update_sales_rule`, `generate_coupons`, `set_special_price`, `bulk_update_price` = **5 tool mới**) → 49 + 5 = **54** |
| `design.md`/README | "45/50 tools" bên nguồn | "49 tools" bên đích → cập nhật thành "54 tools", mục Promotions 3→6, Products 11→13 |
| `docs/technical/MCP_TOOL_SPECIFICATION.md` | có bảng 27/32 tool liệt kê theo REST endpoint | đích không có file này (chỉ có cùng tên nhưng nội dung khác, kiểm tra trước khi sửa) — nếu có bảng tương tự, thêm 5 dòng cùng cách |

## Việc cần làm (theo thứ tự)

1. **`internal/tools/helpers.go`**: thêm `mergeProps`, `intSliceArg` (copy nguyên văn từ nguồn, không đổi gì vì helper không chứa tên tool).
2. **`internal/tools/promotion_tools.go`**: thêm toàn bộ phần "Simplified cart price rule conditions" (hằng `conditionType*`, `combineConditionNode`, `productAttrCondition`, `addressCondition`, `buildSalesRuleConditions`, `conditionProps`) + 3 tool mới (`create_sales_rule`, `update_sales_rule`, `generate_coupons`) + 3 handler tương ứng. Đổi mọi `magento_external_` → `magento_` trong tên tool đăng ký và trong docstring/description (chỉ chỗ nào nhắc tên tool khác, ví dụ "call magento_external_get_sales_rule" → "call magento_get_sales_rule").
3. **`internal/tools/product_tools.go`**: thêm import `sync`, `os`; thêm `readSpecialPriceAttrs`, `handleMagentoSetSpecialPrice`, `bulkPriceWorkerCount`, `lookupCurrentPrices`, `bulkPriceItem`, `bulkPriceResult`, `handleMagentoBulkUpdatePrice`; thêm 2 tool mới trong `registerProductTools` (tên `magento_set_special_price`, `magento_bulk_update_price`).
4. **`internal/tools/registry.go`**:
   - Thêm 5 dòng vào `toolOutputs` (đổi tiền tố, giữ nguyên field list).
   - Thêm `paramRelated["skus"]`? — không, nguồn đặt override riêng theo tool trong `toolParamRelated`, đích **không có** `toolParamRelated` map (chỉ `paramRelated` phẳng, dùng chung mọi tool). Kiểm tra lại đích có đúng không có `toolParamRelated` — nếu không có, bỏ qua phần override riêng cho `condition_sku_list`/`skus` (chấp nhận không có related-tool hint cho 2 field đó, hoặc thêm `toolParamRelated` mới nếu muốn giữ tính năng — quyết định: **thêm `toolParamRelated` map mới + sửa `annotateRelated`** để giữ đúng tính năng gợi ý tham số, vì đây là cải tiến UX đã review và chấp nhận ở bản gốc).
5. **`registry_docs/`**: thêm 5 file `.md` mới (`magento_create_sales_rule.md`, `magento_update_sales_rule.md`, `magento_generate_coupons.md`, `magento_set_special_price.md`, `magento_bulk_update_price.md`), nội dung copy từ bản nguồn, đổi tiền tố tên tool trong khắp nội dung.
6. **Test**: thêm/sửa file test tương đương `pricing_promotion_test.go` (đổi tiền tố), sửa `tools_test.go` (`len(descs) != 49` → `54`, thêm tên 5 tool mới vào `wantedTools`).
7. **`design.md`**: cập nhật số liệu (49→54 tools, Products 11→13, Promotions 3→6).
8. Build, vet, test (`go build ./...`, `go vet ./...`, `go test ./... -race`).

## Việc KHÔNG cần làm

- Không cần sửa `arg_guard.go` (không tồn tại ở `magento-mcp-internal`, không liên quan SECOMM-57, đó là tính năng khác của `magento-mcp` cho public order tools).
- Không cần đổi hoặc thêm `public_*` gì — repo đích không có nhóm public, không port các thay đổi liên quan `public_exchange_tools.go`, `public_order_tools.go`, `public_ticket_tools.go` (những thay đổi đó trong diff nguồn là của task khác, không thuộc SECOMM-57 pricing/promotion).
- Không đổi `successTools` (không tồn tại ở đích).
