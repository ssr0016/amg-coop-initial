package rest_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func TestReturnPaymentEvidenceVisibility(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	_, other := f.addApprovedMember(t)
	collected := time.Now().UTC().Add(-time.Hour)
	order := f.returnOrder(t, "completed", &collected, 1234)
	request := map[string]any{"requestId": returnRequestID(1301), "reason": "Damaged"}
	created := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+order+"/return", f.member, request))
	staffPath := "/api/admin/returns/" + created.CaseID
	originalPath, sharedPath := staffPath+"/payment-evidence/original", staffPath+"/payment-evidence/shared"
	memberPath := "/api/orders/" + order + "/return/payment-evidence"
	original := paymentEvidenceFixture(t, color.NRGBA{R: 240, A: 255})
	copyWithMetadata := append(paymentEvidenceFixture(t, color.NRGBA{G: 240}), []byte("private source metadata")...)
	encode := base64.StdEncoding.EncodeToString
	attach := returnAdminInput(1302, 1, map[string]any{"photo": encode(original)})
	f.expect(t, 409, "POST", originalPath, f.admin, attach)
	f.expect(t, 200, "POST", staffPath+"/decision", f.admin, returnAdminInput(1303, 1, map[string]any{
		"decision": "approve", "receivedReturn": true,
	}))
	const reference = "payment-evidence-receipt"
	payment := returnAdminInput(1304, 2, map[string]any{
		"amountCents": "1234", "method": "cash", "reference": reference, "paidAt": collected.Format(time.RFC3339Nano),
	})
	f.expect(t, 200, "POST", staffPath+"/payment", f.admin, payment)
	share := returnAdminInput(1305, 3, map[string]any{"photo": encode(copyWithMetadata), "redactionConfirmed": true})
	f.expect(t, 409, "POST", sharedPath, f.admin, share)
	attach["expectedVersion"] = 3
	f.expect(t, 403, "POST", originalPath, f.member, attach)
	f.expect(t, 400, "POST", originalPath, f.admin, returnAdminInput(1306, 3, map[string]any{
		"photo": encode(append([]byte("\x89PNG\r\n\x1a\n"), []byte("invalid image")...)),
	}))
	f.expect(t, 200, "POST", originalPath, f.admin, attach)
	f.expect(t, 200, "POST", originalPath, f.admin, attach)
	private := f.expect(t, 200, "GET", originalPath, f.admin, nil)
	if !bytes.Equal(private.Body.Bytes(), original) || private.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("private original changed or lacked cache protection")
	}
	f.expect(t, 403, "GET", originalPath, f.member, nil)
	f.expect(t, 404, "GET", memberPath, f.member, nil)
	orders := func() []struct{ ReturnCase map[string]any } {
		t.Helper()
		return readJSON[[]struct{ ReturnCase map[string]any }](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	}
	if view := orders()[0].ReturnCase; view["hasPaymentEvidence"] != nil || view["hasSharedPaymentEvidence"] != nil {
		t.Fatalf("member can see private evidence metadata: %+v", view)
	}
	share["expectedVersion"] = 4
	share["redactionConfirmed"] = false
	f.expect(t, 400, "POST", sharedPath, f.admin, share)
	share["redactionConfirmed"] = true
	share["photo"] = encode(original)
	f.expect(t, 409, "POST", sharedPath, f.admin, share)
	share["photo"] = encode(copyWithMetadata)
	f.expect(t, 200, "POST", sharedPath, f.admin, share)
	f.expect(t, 200, "POST", sharedPath, f.admin, share)
	f.expect(t, 404, "GET", memberPath, other, nil)
	f.expect(t, 401, "GET", memberPath, "", nil)
	shared := f.expect(t, 200, "GET", memberPath, f.member, nil)
	staffCopy := f.expect(t, 200, "GET", sharedPath, f.admin, nil)
	if bytes.Contains(shared.Body.Bytes(), []byte("private source metadata")) || !bytes.Equal(shared.Body.Bytes(), staffCopy.Body.Bytes()) ||
		shared.Header().Get("Content-Type") != "image/png" || shared.Header().Get("Cache-Control") != "private, no-store" ||
		shared.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("member response did not contain the protected shared copy")
	}
	decoded, err := png.Decode(bytes.NewReader(shared.Body.Bytes()))
	if err != nil || color.RGBAModel.Convert(decoded.At(0, 0)) != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("shared copy did not flatten transparent pixels: %v", err)
	}
	if view := orders()[0].ReturnCase; view["hasSharedPaymentEvidence"] != true || view["hasPaymentEvidence"] != nil {
		t.Fatalf("unexpected member evidence metadata: %+v", view)
	}
	detail := readJSON[struct {
		HasPaymentEvidence, HasSharedPaymentEvidence bool
		Events                                       []struct{ Action string }
	}](t, f.expect(t, 200, "GET", staffPath, f.admin, nil))
	if !detail.HasPaymentEvidence || !detail.HasSharedPaymentEvidence || len(detail.Events) != 5 ||
		detail.Events[0].Action != "share_payment_evidence" || detail.Events[1].Action != "attach_payment_evidence" {
		t.Fatalf("unexpected evidence audit: %+v", detail)
	}
	const corrected = "payment-evidence-corrected"
	correction := returnAdminInput(1307, 5, map[string]any{
		"method": "cash", "reference": corrected, "paidAt": collected.Format(time.RFC3339Nano), "reason": "Corrected receipt reference",
	})
	f.expect(t, 200, "POST", staffPath+"/payment/correct", f.admin, correction)
	f.expect(t, 404, "GET", memberPath, f.member, nil)
	f.expect(t, 200, "GET", originalPath, f.admin, nil)
	f.expect(t, 200, "POST", staffPath+"/reconciliation", f.admin, returnAdminInput(1308, 6, map[string]any{
		"amountCents": "1234", "reference": corrected,
	}))
	share["expectedVersion"], share["requestId"] = 7, returnRequestID(1309)
	f.expect(t, 200, "POST", sharedPath, f.admin, share)
	f.expect(t, 200, "GET", "/api/orders/"+order+"/receipt", f.member, nil)
	newOriginal := paymentEvidenceFixture(t, color.NRGBA{B: 240, A: 255})
	f.expect(t, 200, "POST", originalPath, f.admin, returnAdminInput(1310, 8, map[string]any{"photo": encode(newOriginal)}))
	f.expect(t, 404, "GET", memberPath, f.member, nil)
}

func paymentEvidenceFixture(t *testing.T, pixel color.NRGBA) []byte {
	t.Helper()
	image := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	image.SetNRGBA(0, 0, pixel)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}
