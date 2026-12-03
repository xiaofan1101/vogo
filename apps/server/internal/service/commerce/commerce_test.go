package commerce

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/testutil/sourcecheck"
)

func TestCommerceOrderNoIsDeterministicAndTenantAware(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		t.Assert(buildCommerceOrderNo("tenant_a", now, 42), "ORD20260517101112TENANTA42")
		t.Assert(buildCommerceOrderNo("tenant-a", now, 7), "ORD20260517101112TENANTA7")
	})
}

func TestNormalizePaymentCallbackKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key, err := NormalizePaymentCallbackKey(" Offline ", " TRADE-001 ")
		t.AssertNil(err)
		t.Assert(key, "offline:TRADE-001")

		_, err = NormalizePaymentCallbackKey("", "TRADE-001")
		t.AssertNE(err, nil)

		_, err = NormalizePaymentCallbackKey("offline", "")
		t.AssertNE(err, nil)
	})
}

func TestCalculateOrderAmountCents(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		amount, err := calculateOrderAmountCents(9900, 3)
		t.AssertNil(err)
		t.Assert(amount, int64(29_700))

		_, err = calculateOrderAmountCents(9900, 0)
		t.AssertNE(err, nil)

		_, err = calculateOrderAmountCents(-1, 1)
		t.AssertNE(err, nil)
	})
}

func TestPaymentCallbackSignatureVerification(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := paymentCallbackSignPayload{
			AmountCents:     9900,
			Nonce:           "n-1",
			OrderId:         "order-1",
			Provider:        "generic_hmac",
			ProviderTradeNo: "trade-1",
			Timestamp:       "2026-05-17T10:00:00Z",
		}
		signature := signPaymentCallback("secret", payload)

		t.Assert(verifyPaymentCallbackSignature("secret", payload, signature), true)
		t.Assert(verifyPaymentCallbackSignature("secret", payload, "bad-signature"), false)
		t.Assert(verifyPaymentCallbackSignature("", payload, signature), false)
	})
}

func TestNormalizePaymentProviderCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizePaymentProviderCode(""), "offline")
		t.Assert(normalizePaymentProviderCode(" WeChat-Pay "), "wechat_pay")
		t.Assert(normalizePaymentProviderCode("generic hmac"), "generic_hmac")
	})
}

func TestDefaultPaymentProviderConfig(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		offline, err := defaultPaymentProviderConfig("")
		t.AssertNil(err)
		t.Assert(offline.Code, "offline")
		t.Assert(offline.Name, "线下收款确认")
		t.Assert(offline.Enabled, true)
		t.Assert(offline.ManualConfirm, true)

		_, err = defaultPaymentProviderConfig("mockpay")
		t.AssertNE(err, nil)

		alipay, err := defaultPaymentProviderConfig("alipay")
		t.AssertNil(err)
		t.Assert(alipay.Enabled, false)
		t.Assert(alipay.ManualConfirm, false)

		_, err = defaultPaymentProviderConfig("unknown")
		t.AssertNE(err, nil)
	})
}

func TestManualPaymentVoucherIsRequiredAndBounded(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		voucherNo, remark, err := normalizeManualPaymentVoucher("  BANK-20261203-001 ", "  对公转账  ")
		t.AssertNil(err)
		t.Assert(voucherNo, "BANK-20261203-001")
		t.Assert(remark, "对公转账")

		for _, blank := range []string{"", "   ", "\t\n"} {
			_, _, err = normalizeManualPaymentVoucher(blank, "")
			t.AssertNE(err, nil)
		}

		// 上限按字符计：128 个汉字可以，129 个不行；首尾空格不计入。
		voucherNo, _, err = normalizeManualPaymentVoucher(" "+strings.Repeat("流", 128)+" ", "")
		t.AssertNil(err)
		t.Assert(utf8.RuneCountInString(voucherNo), 128)
		_, _, err = normalizeManualPaymentVoucher(strings.Repeat("流", 129), "")
		t.AssertNE(err, nil)

		_, remark, err = normalizeManualPaymentVoucher("V1", strings.Repeat("备", 500))
		t.AssertNil(err)
		t.Assert(utf8.RuneCountInString(remark), 500)
		_, _, err = normalizeManualPaymentVoucher("V1", strings.Repeat("备", 501))
		t.AssertNE(err, nil)
	})
}

func TestOrderPaymentRawPayloadRecordsManualConfirmation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		at := time.Date(2026, 12, 3, 8, 9, 10, 123, time.UTC)
		raw, err := orderPaymentRawPayload("Offline", "BANK-1", &manualPaymentConfirmation{Remark: "到账", ConfirmedBy: 7, ConfirmedByName: "finance"}, at)
		t.AssertNil(err)
		var payload map[string]string
		t.AssertNil(json.Unmarshal(raw, &payload))
		t.Assert(payload, map[string]string{
			"provider": "offline", "providerTradeNo": "BANK-1", "remark": "到账",
			"confirmedBy": "7", "confirmedByName": "finance", "confirmedAt": "2026-12-03T08:09:10Z",
		})

		raw, err = orderPaymentRawPayload("wechat_pay", "wx-1", nil, at)
		t.AssertNil(err)
		payload = nil
		t.AssertNil(json.Unmarshal(raw, &payload))
		t.Assert(payload, map[string]string{"provider": "wechat_pay", "providerTradeNo": "wx-1"})
	})
}

func TestCommerceInvoiceStatusTransitions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		status, err := normalizeCommerceInvoiceStatus(" Issued ")
		t.AssertNil(err)
		t.Assert(status, "issued")

		t.Assert(canTransitCommerceInvoiceStatus("applied", "issued"), true)
		t.Assert(canTransitCommerceInvoiceStatus("applied", "rejected"), true)
		t.Assert(canTransitCommerceInvoiceStatus("issued", "voided"), true)
		t.Assert(canTransitCommerceInvoiceStatus("issued", "rejected"), false)
		t.Assert(canTransitCommerceInvoiceStatus("voided", "issued"), false)

		_, err = normalizeCommerceInvoiceStatus("paid")
		t.AssertNE(err, nil)
	})
}

func TestNormalizeCommerceInvoiceFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		attachmentId, fileURL, err := normalizeCommerceInvoiceFile("2057265499741360000", " https://example.com/invoice.pdf ")
		t.AssertNil(err)
		t.Assert(attachmentId, int64(2057265499741360000))
		t.Assert(fileURL, "https://example.com/invoice.pdf")

		_, _, err = normalizeCommerceInvoiceFile("-1", "")
		t.AssertNE(err, nil)

		_, _, err = normalizeCommerceInvoiceFile("0", strings.Repeat("x", 513))
		t.AssertNE(err, nil)
	})
}

func TestCommerceContractStatusTransitions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		status, err := normalizeCommerceContractStatus(" Reviewing ")
		t.AssertNil(err)
		t.Assert(status, "reviewing")

		t.Assert(canTransitCommerceContractStatus("draft", "reviewing"), true)
		t.Assert(canTransitCommerceContractStatus("rejected", "reviewing"), true)
		t.Assert(canTransitCommerceContractStatus("reviewing", "approved"), true)
		t.Assert(canTransitCommerceContractStatus("reviewing", "rejected"), true)
		t.Assert(canTransitCommerceContractStatus("approved", "signed"), true)
		t.Assert(canTransitCommerceContractStatus("approved", "archived"), true)
		t.Assert(canTransitCommerceContractStatus("signed", "archived"), true)
		t.Assert(canTransitCommerceContractStatus("archived", "reviewing"), false)
		t.Assert(canTransitCommerceContractStatus("draft", "approved"), false)

		_, err = normalizeCommerceContractStatus("issued")
		t.AssertNE(err, nil)
	})
}

func TestValidateRefundAmountCents(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateRefundAmountCents(100, 500, 200))
		t.AssertNE(validateRefundAmountCents(0, 500, 0), nil)
		t.AssertNE(validateRefundAmountCents(301, 500, 200), nil)
	})
}

func TestValidateRefundRequestID(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateRefundRequestID("0123456789abcdef0123456789abcdef"))
		t.AssertNE(validateRefundRequestID(""), nil)
		t.AssertNE(validateRefundRequestID("not/valid"), nil)
	})
}

func TestRefundProviderCallRunsOutsideDatabaseTransaction(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "commerce.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "RefundCreate" {
			continue
		}
		var inspect func(ast.Node, bool)
		inspect = func(node ast.Node, insideFunctionLiteral bool) {
			if node == nil {
				return
			}
			if _, ok := node.(*ast.FuncLit); ok {
				insideFunctionLiteral = true
			}
			if call, ok := node.(*ast.CallExpr); ok {
				if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "refundPaymentProvider" {
					found = true
					if insideFunctionLiteral {
						t.Error("payment provider refund must not run inside a database transaction callback")
					}
				}
			}
			ast.Inspect(node, func(child ast.Node) bool {
				if child == nil || child == node {
					return true
				}
				inspect(child, insideFunctionLiteral)
				return false
			})
		}
		inspect(function.Body, false)
	}
	if !found {
		t.Fatal("RefundCreate no longer calls refundPaymentProvider")
	}
}

func TestRefundPreparationRequiresSuccessfulPaymentRecord(t *testing.T) {
	source, err := os.ReadFile("commerce.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.FunctionBody(t, string(source), "prepareCommerceRefund")
	if !strings.Contains(body, `if strings.TrimSpace(payment.Provider) == ""`) {
		t.Fatal("refund preparation must reject paid orders without a successful payment record")
	}
}

func TestReconcilePaymentStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(reconcilePaymentStatus(1000, 1000, commerceOrderStatusPaid), "matched")
		t.Assert(reconcilePaymentStatus(1000, 900, commerceOrderStatusPaid), "mismatch")
		t.Assert(reconcilePaymentStatus(1000, 1000, commerceOrderStatusPending), "mismatch")
	})
}

func TestNormalizeCommerceReconcileWindow(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		offset, limit := normalizeCommerceReconcileWindow(-1, 0)
		t.Assert(offset, 0)
		t.Assert(limit, 20)

		offset, limit = normalizeCommerceReconcileWindow(40, 500)
		t.Assert(offset, 40)
		t.Assert(limit, 100)
	})
}

func TestPaymentReconcileUsesBoundedDeterministicWindow(t *testing.T) {
	source, err := os.ReadFile("commerce.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.MethodBody(t, string(source), "PaymentReconcile")
	for _, expected := range []string{
		"normalizeCommerceReconcileWindow",
		`Order("p.created_at DESC, p.id DESC")`,
		"Limit(offset, limit+1)",
		"HasMore",
		"NextOffset",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("payment reconciliation must use a bounded continuation window; missing %s", expected)
		}
	}
}

func TestCommerceStateTransitionsScopeWritesAndCheckAffectedRows(t *testing.T) {
	source, err := os.ReadFile("commerce.go")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		body     string
		expected []string
	}{
		{
			name: "payment",
			body: sourcecheck.MethodBody(t, string(source), "completeOrderPayment"),
			expected: []string{
				"tenantRow.Id == \"\"",
				"WHERE id = $4 AND tenant_id = $5",
				"requireSingleCommerceRow(orderUpdateResult",
				"requireSingleCommerceRow(tenantUpdateResult",
			},
		},
		{
			name: "refund preparation",
			body: sourcecheck.FunctionBody(t, string(source), "prepareCommerceRefund"),
			expected: []string{
				"Where(do.TenantRefund{Id: plan.Id, TenantId: order.TenantId})",
				"Where(do.TenantRefund{TenantId: order.TenantId, OrderId: order.Id})",
				"requireSingleCommerceRow(insertResult",
			},
		},
		{
			name: "invoice",
			body: sourcecheck.MethodBody(t, string(source), "InvoiceStatus"),
			expected: []string{
				"TenantId string",
				"WHERE id = $6 AND tenant_id = $9",
				"requireSingleCommerceRow(updateResult",
			},
		},
		{
			name: "contract",
			body: sourcecheck.MethodBody(t, string(source), "ContractStatus"),
			expected: []string{
				"TenantId      string",
				"WHERE id = $5 AND tenant_id = $6",
				"requireSingleCommerceRow(updateResult",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, expected := range tt.expected {
				if !strings.Contains(tt.body, expected) {
					t.Fatalf("state transition must be tenant-scoped and verify affected rows; missing %q", expected)
				}
			}
		})
	}
}

func TestCommerceChildWritesLockOrdersInSameTransaction(t *testing.T) {
	source, err := os.ReadFile("commerce.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"InvoiceApply", "ContractSave"} {
		body := sourcecheck.MethodBody(t, string(source), method)
		for _, expected := range []string{"g.DB().Transaction", "LockUpdate()", "tenant_id"} {
			if !strings.Contains(body, expected) {
				t.Fatalf("%s must lock its order and write the child in one transaction; missing %q", method, expected)
			}
		}
	}
}
