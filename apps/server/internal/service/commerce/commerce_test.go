package commerce

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"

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
		key, err := NormalizePaymentCallbackKey(" MockPay ", " TRADE-001 ")
		t.AssertNil(err)
		t.Assert(key, "mockpay:TRADE-001")

		_, err = NormalizePaymentCallbackKey("", "TRADE-001")
		t.AssertNE(err, nil)

		_, err = NormalizePaymentCallbackKey("mockpay", "")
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
			Provider:        "mockpay",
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
		t.Assert(normalizePaymentProviderCode(""), "mockpay")
		t.Assert(normalizePaymentProviderCode(" WeChat-Pay "), "wechat_pay")
		t.Assert(normalizePaymentProviderCode("generic hmac"), "generic_hmac")
	})
}

func TestDefaultPaymentProviderConfig(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		mockpay, err := defaultPaymentProviderConfig("mockpay")
		t.AssertNil(err)
		t.Assert(mockpay.Code, "mockpay")
		t.Assert(mockpay.Enabled, true)
		t.Assert(mockpay.ManualConfirm, true)

		alipay, err := defaultPaymentProviderConfig("alipay")
		t.AssertNil(err)
		t.Assert(alipay.Enabled, false)
		t.Assert(alipay.ManualConfirm, false)

		_, err = defaultPaymentProviderConfig("unknown")
		t.AssertNE(err, nil)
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
