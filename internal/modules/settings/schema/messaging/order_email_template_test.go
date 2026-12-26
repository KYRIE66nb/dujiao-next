package settingsmessaging

import "testing"

func TestResellerEmailTemplateUpgradeAndPatch(t *testing.T) {
	defaults := DefaultOrderEmailTemplateSetting()
	legacy := EncodeOrderEmailTemplateSetting(defaults)
	templates := legacy["templates"].(map[string]any)
	delete(templates, "reseller_paid")
	delete(templates, "reseller_refund")
	templates["paid"] = map[string]any{"zh-CN": map[string]any{"subject": "Buyer subject"}}
	current := DecodeOrderEmailTemplateSetting(legacy, defaults)
	if err := ValidateOrderEmailTemplateSetting(current); err != nil {
		t.Fatal(err)
	}
	if current.Templates.ResellerPaid.ZHTW.Subject != "分銷訂單已付款｜{{order_no}}" || current.Templates.ResellerRefund.ENUS.Subject != "Reseller refund deduction | {{order_no}}" {
		t.Fatal("missing reseller defaults for old settings")
	}
	subject := " Sale: {{domain}} "
	body := "Returned {{refund_amount}} / -{{deduction}}"
	next, err := ApplyOrderEmailTemplateSettingPatch(current, OrderEmailTemplateSettingPatch{Templates: &OrderEmailTemplatesPatch{
		ResellerPaid:   &OrderEmailSceneTemplatePatch{ZHCN: &OrderEmailLocalizedTemplatePatch{Subject: &subject}},
		ResellerRefund: &OrderEmailSceneTemplatePatch{ENUS: &OrderEmailLocalizedTemplatePatch{Body: &body}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded := EncodeOrderEmailTemplateSetting(next)
	got := DecodeOrderEmailTemplateSetting(encoded, defaults)
	if got.Templates.Paid.ZHCN.Subject != "Buyer subject" || got.Templates.ResellerPaid.ZHCN.Subject != "Sale: {{domain}}" || got.Templates.ResellerRefund.ENUS.Body != body || got.Templates.ResellerPaid.ZHTW != defaults.Templates.ResellerPaid.ZHTW {
		t.Fatal("partial update lost template settings")
	}
	if _, ok := encoded["reseller_defaults"]; ok {
		t.Fatal("default examples must not be persisted")
	}
	for _, bad := range []string{" ", "x\r\ny", "{{fulfillment_info}}", "{{deduction}}", "{{profit_amount}"} {
		_, err := ApplyOrderEmailTemplateSettingPatch(got, OrderEmailTemplateSettingPatch{Templates: &OrderEmailTemplatesPatch{
			ResellerPaid: &OrderEmailSceneTemplatePatch{ZHCN: &OrderEmailLocalizedTemplatePatch{Subject: &bad}},
		}})
		if err != ErrResellerEmailTemplateInvalid {
			t.Fatalf("accepted invalid subject %q: %v", bad, err)
		}
	}
}

func TestOrderEmailTemplateSettingDoesNotExposeCanceledScene(t *testing.T) {
	encoded := EncodeOrderEmailTemplateSetting(DefaultOrderEmailTemplateSetting())
	templates, ok := encoded["templates"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected encoded templates map, got %T", encoded["templates"])
	}
	if _, exists := templates["canceled"]; exists {
		t.Fatalf("canceled email scene must not be exposed")
	}

	// 旧版本保存的 canceled 字段应被安全忽略，并在下一次序列化时自然清除。
	templates["canceled"] = map[string]interface{}{
		"zh-CN": map[string]interface{}{"subject": "legacy", "body": "legacy"},
	}
	roundTrip := EncodeOrderEmailTemplateSetting(DecodeOrderEmailTemplateSetting(encoded, DefaultOrderEmailTemplateSetting()))
	roundTripTemplates, ok := roundTrip["templates"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected round-trip templates map, got %T", roundTrip["templates"])
	}
	if _, exists := roundTripTemplates["canceled"]; exists {
		t.Fatalf("legacy canceled email scene must be discarded")
	}
}
