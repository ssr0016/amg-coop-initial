package rest_test

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"
)

func TestReturnCaseConversation(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	_, other := f.addApprovedMember(t)
	collected := time.Now().UTC().Add(-time.Hour)
	order := f.returnOrder(t, "completed", &collected, 1234)
	returnPath := "/api/orders/" + order + "/return"
	memberPath := returnPath + "/messages"
	const photoBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+c7ioAAAAASUVORK5CYII="
	photo, err := base64.StdEncoding.DecodeString(photoBase64)
	if err != nil {
		t.Fatal(err)
	}
	request := map[string]any{
		"requestId": returnRequestID(901), "reason": "Damaged goods", "photo": photoBase64,
		"items": []map[string]any{{"productId": "rice", "quantity": 1}},
	}
	created := readJSON[caseReceipt](t, f.expect(t, 201, "POST", returnPath, f.member, request))
	f.expect(t, 200, "POST", returnPath, f.member, request)
	delete(request, "photo")
	f.expect(t, 409, "POST", returnPath, f.member, request)
	casePath := "/api/admin/returns/" + created.CaseID
	staffPath := casePath + "/messages"

	type message struct {
		ID, Sender, SenderRole, Kind, Body string
		HasPhoto                           bool
		SentAt                             time.Time
	}
	type page struct{ Messages []message }
	intake := readJSON[page](t, f.expect(t, 200, "GET", staffPath, f.admin, nil))
	if len(intake.Messages) != 1 || !intake.Messages[0].HasPhoto || intake.Messages[0].SenderRole != "member" {
		t.Fatalf("unexpected initial photo entry: %+v", intake.Messages)
	}
	photoPath := "/" + intake.Messages[0].ID + "/photo"
	f.expect(t, 401, "GET", memberPath, "", nil)
	f.expect(t, 404, "GET", memberPath, other, nil)
	f.expect(t, 404, "GET", memberPath+photoPath, other, nil)
	f.expect(t, 403, "GET", staffPath+photoPath, other, nil)
	for _, path := range []string{memberPath, staffPath} {
		actor := f.member
		if path == staffPath {
			actor = f.admin
		}
		response := f.expect(t, 200, "GET", path+photoPath, actor, nil)
		if !bytes.Equal(response.Body.Bytes(), photo) || response.Header().Get("Content-Type") != "image/png" ||
			response.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("unexpected protected photo response")
		}
	}

	instructions := map[string]any{"requestId": returnRequestID(902), "kind": "drop_off", "body": "Bring the item to the member service desk."}
	f.expect(t, 400, "POST", memberPath, f.member, instructions)
	f.expect(t, 201, "POST", staffPath, f.admin, instructions)
	f.expect(t, 200, "POST", staffPath, f.admin, instructions)
	instructions["body"] = "Changed instructions."
	f.expect(t, 409, "POST", staffPath, f.admin, instructions)
	reply := map[string]any{"requestId": returnRequestID(903), "kind": "message", "body": "Can I come tomorrow?", "photo": "dGV4dA=="}
	f.expect(t, 400, "POST", memberPath, f.member, reply)
	reply["photo"] = photoBase64
	f.expect(t, 201, "POST", memberPath, f.member, reply)

	thread := readJSON[page](t, f.expect(t, 200, "GET", memberPath, f.member, nil))
	if len(thread.Messages) != 3 || thread.Messages[0].Body != "Can I come tomorrow?" || !thread.Messages[0].HasPhoto ||
		thread.Messages[1].SenderRole != "staff" || thread.Messages[1].Kind != "drop_off" ||
		thread.Messages[1].Sender == "" || thread.Messages[1].SentAt.IsZero() {
		t.Fatalf("unexpected conversation: %+v", thread.Messages)
	}
	older := readJSON[page](t, f.expect(t, 200, "GET", memberPath+"?before="+thread.Messages[0].ID, f.member, nil))
	if len(older.Messages) != 2 || older.Messages[0].ID != thread.Messages[1].ID {
		t.Fatalf("unexpected previous messages: %+v", older.Messages)
	}
	current := readJSON[caseReceipt](t, f.expect(t, 200, "GET", casePath, f.admin, nil))
	if current.Status != "pending" || current.Version != 1 {
		t.Fatalf("messages changed the return decision: %+v", current)
	}
	f.expect(t, 200, "POST", casePath+"/decision", f.admin, returnAdminInput(904, 1, map[string]any{
		"decision": "reject", "rejectionReason": "Item was not received.",
	}))
}
