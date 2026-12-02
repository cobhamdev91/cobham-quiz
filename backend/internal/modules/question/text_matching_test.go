package question_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestShortAnswerHandler_UnicodeNFC(t *testing.T) {
	reg := question.NewDefaultRegistry()

	content := json.RawMessage(`{"text": "Ngành học cốt lõi của đề bài là gì?", "placeholder": "Nhập câu trả lời..."}`)
	answerExact := json.RawMessage(`{
		"acceptedAnswers": ["Toán học"],
		"caseSensitive": false,
		"trimWhitespace": true,
		"matchMode": "exact"
	}`)

	if err := reg.ValidateDefinition(contracts.QuestionTypeShortAnswer, content, answerExact); err != nil {
		t.Fatalf("expected valid short_answer definition, got: %v", err)
	}

	assertQuestionInvalid(t, reg.ValidateDefinition(contracts.QuestionTypeShortAnswer, content, json.RawMessage(`{"acceptedAnswers":[]}`)))
	assertQuestionInvalid(t, reg.ValidateDefinition(contracts.QuestionTypeShortAnswer, content, json.RawMessage(`{"acceptedAnswers":["ok"],"matchMode":"regex"}`)))

	payload, err := reg.BuildPublicPayload(contracts.QuestionTypeShortAnswer, content, 1, true)
	if err != nil {
		t.Fatalf("BuildPublicPayload failed: %v", err)
	}
	if strings.Contains(string(payload), "acceptedAnswers") {
		t.Fatalf("public payload leaked acceptedAnswers: %s", payload)
	}

	// NFD-decomposed Vietnamese: "Toa\u0301n ho\u0323c" -> must match NFC "Toán học" and yield same CanonicalKey.
	nfdSub := json.RawMessage(`{"text": "  Toa\u0301n   ho\u0323c  "}`)
	nfcSub := json.RawMessage(`{"text": "toán học"}`)

	resNFD, err := reg.Evaluate(contracts.QuestionTypeShortAnswer, answerExact, contracts.QuestionSettings{BasePoints: 100}, nfdSub)
	if err != nil {
		t.Fatalf("Evaluate NFD failed: %v", err)
	}
	resNFC, err := reg.Evaluate(contracts.QuestionTypeShortAnswer, answerExact, contracts.QuestionSettings{BasePoints: 100}, nfcSub)
	if err != nil {
		t.Fatalf("Evaluate NFC failed: %v", err)
	}
	if !resNFD.IsCorrect || !resNFC.IsCorrect {
		t.Fatalf("expected both NFD and NFC answers to be correct: %+v / %+v", resNFD, resNFC)
	}
	assertNear(t, resNFD.CorrectnessRatio, 1.0)
	if resNFD.CanonicalKey != resNFC.CanonicalKey {
		t.Fatalf("expected identical canonical keys for NFD and NFC, got %q vs %q", resNFD.CanonicalKey, resNFC.CanonicalKey)
	}

	// Sentence containing target phrase must fail in exact mode, but pass in contains mode.
	sentenceSub := json.RawMessage(`{"text": "Môn Toán học ứng dụng"}`)
	exactMiss, err := reg.Evaluate(contracts.QuestionTypeShortAnswer, answerExact, contracts.QuestionSettings{}, sentenceSub)
	if err != nil {
		t.Fatalf("Evaluate exact miss failed: %v", err)
	}
	if exactMiss.IsCorrect {
		t.Fatalf("exact mode should reject partial substring match: %+v", exactMiss)
	}

	answerContains := json.RawMessage(`{
		"acceptedAnswers": ["Toán học"],
		"caseSensitive": false,
		"trimWhitespace": true,
		"matchMode": "contains"
	}`)
	containsHit, err := reg.Evaluate(contracts.QuestionTypeShortAnswer, answerContains, contracts.QuestionSettings{}, sentenceSub)
	if err != nil {
		t.Fatalf("Evaluate contains hit failed: %v", err)
	}
	if !containsHit.IsCorrect {
		t.Fatalf("contains mode should match normalized substring: %+v", containsHit)
	}
	assertNear(t, containsHit.CorrectnessRatio, 1.0)
}

func TestFillBlankHandler_PlaceholdersAndPartialCredit(t *testing.T) {
	reg := question.NewDefaultRegistry()

	content := json.RawMessage(`{
		"template": "Ngày {{blank_1}} tại {{blank_2}}, Chủ tịch Hồ Chí Minh đọc Tuyên ngôn Độc lập."
	}`)
	answer := json.RawMessage(`{
		"blanks": {
			"blank_1": {"acceptedAnswers": ["2/9/1945", "02/09/1945"], "caseSensitive": false},
			"blank_2": {"acceptedAnswers": ["Quảng trường Ba Đình"], "caseSensitive": false}
		}
	}`)

	if err := reg.ValidateDefinition(contracts.QuestionTypeFillBlank, content, answer); err != nil {
		t.Fatalf("expected valid fill_blank definition, got: %v", err)
	}

	// Rejects missing blank definition or template without placeholders.
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeFillBlank,
		content,
		json.RawMessage(`{"blanks":{"blank_1":{"acceptedAnswers":["2/9/1945"]}}}`),
	))
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeFillBlank,
		json.RawMessage(`{"template":"Không có chỗ trống nào"}`),
		json.RawMessage(`{"blanks":{"blank_1":{"acceptedAnswers":["x"]}}}`),
	))

	payload, err := reg.BuildPublicPayload(contracts.QuestionTypeFillBlank, content, 10, true)
	if err != nil {
		t.Fatalf("BuildPublicPayload failed: %v", err)
	}
	if strings.Contains(string(payload), "acceptedAnswers") {
		t.Fatalf("public payload leaked acceptedAnswers: %s", payload)
	}

	var decoded struct {
		Segments []struct {
			Type    string `json:"type"`
			Value   string `json:"value,omitempty"`
			BlankID string `json:"blankId,omitempty"`
		} `json:"segments"`
		Blanks []struct {
			ID string `json:"id"`
		} `json:"blanks"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal fill_blank public payload: %v", err)
	}
	if len(decoded.Blanks) != 2 || decoded.Blanks[0].ID != "blank_1" || decoded.Blanks[1].ID != "blank_2" {
		t.Fatalf("unexpected blanks metadata: %+v", decoded.Blanks)
	}
	if len(decoded.Segments) < 4 {
		t.Fatalf("expected parsed segments around placeholders, got %+v", decoded.Segments)
	}

	partialSub := json.RawMessage(`{"blanks":{"blank_1":"2/9/1945","blank_2":"Hồ Hoàn Kiếm"}}`)

	partialRes, err := reg.Evaluate(
		contracts.QuestionTypeFillBlank,
		answer,
		contracts.QuestionSettings{BasePoints: 100, PartialCredit: true},
		partialSub,
	)
	if err != nil {
		t.Fatalf("Evaluate partial failed: %v", err)
	}
	if partialRes.IsCorrect {
		t.Fatalf("expected partial match to have IsCorrect=false")
	}
	assertNear(t, partialRes.CorrectnessRatio, 0.5)

	noPartialRes, err := reg.Evaluate(
		contracts.QuestionTypeFillBlank,
		answer,
		contracts.QuestionSettings{BasePoints: 100, PartialCredit: false},
		partialSub,
	)
	if err != nil {
		t.Fatalf("Evaluate no-partial failed: %v", err)
	}
	if noPartialRes.IsCorrect {
		t.Fatalf("expected partial match without partialCredit to fail")
	}
	assertNear(t, noPartialRes.CorrectnessRatio, 0.0)

	// Full match using NFD accent decomposition in blank_2.
	fullSub := json.RawMessage(`{"blanks":{"blank_1":"02/09/1945","blank_2":"Qua\u0309ng trươ\u0300ng Ba Đi\u0300nh"}}`)
	fullRes, err := reg.Evaluate(contracts.QuestionTypeFillBlank, answer, contracts.QuestionSettings{BasePoints: 100}, fullSub)
	if err != nil {
		t.Fatalf("Evaluate full failed: %v", err)
	}
	if !fullRes.IsCorrect {
		t.Fatalf("expected full NFC-normalized fill_blank match to be correct: %+v", fullRes)
	}
	assertNear(t, fullRes.CorrectnessRatio, 1.0)
}

func TestMatchingHandler_DistractorsAndShuffle(t *testing.T) {
	reg := question.NewDefaultRegistry()

	content := json.RawMessage(`{
		"text": "Ghép sự kiện với mốc thời gian tương ứng",
		"leftItems": [
			{"id": "l1", "text": "Bến Nhà Rồng"},
			{"id": "l2", "text": "Hội nghị Thành lập Đảng"},
			{"id": "l3", "text": "Tuyên ngôn Độc lập"}
		],
		"rightItems": [
			{"id": "r1", "text": "1911"},
			{"id": "r2", "text": "1930"},
			{"id": "r3", "text": "1945"},
			{"id": "r4", "text": "1954"}
		]
	}`)
	answer := json.RawMessage(`{
		"pairs": {
			"l1": "r1",
			"l2": "r2",
			"l3": "r3"
		}
	}`)

	if err := reg.ValidateDefinition(contracts.QuestionTypeMatching, content, answer); err != nil {
		t.Fatalf("expected valid matching definition with distractor, got: %v", err)
	}

	// Rejects fewer rightItems than leftItems.
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeMatching,
		json.RawMessage(`{
			"text": "Thiếu cột phải",
			"leftItems": [{"id":"l1","text":"A"},{"id":"l2","text":"B"}],
			"rightItems": [{"id":"r1","text":"1"}]
		}`),
		json.RawMessage(`{"pairs":{"l1":"r1"}}`),
	))

	p1, err := reg.BuildPublicPayload(contracts.QuestionTypeMatching, content, 99, true)
	if err != nil {
		t.Fatalf("BuildPublicPayload failed: %v", err)
	}
	if strings.Contains(string(p1), `"pairs"`) {
		t.Fatalf("public payload leaked answer pairs: %s", p1)
	}

	foundDifferent := false
	for seed := int64(1); seed <= 20; seed++ {
		other, err := reg.BuildPublicPayload(contracts.QuestionTypeMatching, content, seed, true)
		if err != nil {
			t.Fatalf("BuildPublicPayload seed %d failed: %v", seed, err)
		}
		if string(other) != string(p1) {
			foundDifferent = true
			break
		}
	}
	if !foundDifferent {
		t.Fatal("expected different shuffle seeds to permute rightItems")
	}

	partialSub := json.RawMessage(`{"pairs":{"l1":"r1","l2":"r2","l3":"r4"}}`)

	partialRes, err := reg.Evaluate(
		contracts.QuestionTypeMatching,
		answer,
		contracts.QuestionSettings{BasePoints: 100, PartialCredit: true},
		partialSub,
	)
	if err != nil {
		t.Fatalf("Evaluate matching partial failed: %v", err)
	}
	if partialRes.IsCorrect {
		t.Fatalf("expected 2/3 match to have IsCorrect=false")
	}
	assertNear(t, partialRes.CorrectnessRatio, 2.0/3.0)

	noPartialRes, err := reg.Evaluate(
		contracts.QuestionTypeMatching,
		answer,
		contracts.QuestionSettings{BasePoints: 100, PartialCredit: false},
		partialSub,
	)
	if err != nil {
		t.Fatalf("Evaluate matching no-partial failed: %v", err)
	}
	if noPartialRes.IsCorrect {
		t.Fatalf("expected 2/3 match without partialCredit to fail")
	}
	assertNear(t, noPartialRes.CorrectnessRatio, 0.0)

	fullRes, err := reg.Evaluate(
		contracts.QuestionTypeMatching,
		answer,
		contracts.QuestionSettings{BasePoints: 100, PartialCredit: false},
		json.RawMessage(`{"pairs":{"l1":"r1","l2":"r2","l3":"r3"}}`),
	)
	if err != nil {
		t.Fatalf("Evaluate matching full failed: %v", err)
	}
	if !fullRes.IsCorrect {
		t.Fatalf("expected exact matching submission to pass")
	}
	assertNear(t, fullRes.CorrectnessRatio, 1.0)
	if fullRes.CanonicalKey != "l1=r1|l2=r2|l3=r3" {
		t.Fatalf("unexpected canonical key %q", fullRes.CanonicalKey)
	}

	keyWithSpaces, err := reg.CanonicalKey(contracts.QuestionTypeMatching, json.RawMessage(`{"pairs":{" l1 ":" r1 ","l2":"r2","l3":"r3"}}`))
	if err != nil {
		t.Fatalf("CanonicalKey spaces failed: %v", err)
	}
	if keyWithSpaces != "l1=r1|l2=r2|l3=r3" {
		t.Fatalf("expected trimmed matching canonical key l1=r1|l2=r2|l3=r3, got %q", keyWithSpaces)
	}
}

func TestTextAndMatchingMediaURLValidation(t *testing.T) {
	reg := question.NewDefaultRegistry()
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeShortAnswer,
		json.RawMessage(`{"text":"Q","media":[{"type":"image/png","url":"javascript:alert(1)"}]}`),
		json.RawMessage(`{"acceptedAnswers":["ok"]}`),
	))
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeFillBlank,
		json.RawMessage(`{"template":"Fill {{b1}}","media":[{"type":"image/png","url":"data:text/html,hi"}]}`),
		json.RawMessage(`{"blanks":{"b1":{"acceptedAnswers":["ok"]}}}`),
	))
	assertQuestionInvalid(t, reg.ValidateDefinition(
		contracts.QuestionTypeMatching,
		json.RawMessage(`{"text":"Match","leftItems":[{"id":"l1","text":"L1","media":{"type":"image/png","url":"//evil.test/x.png"}},{"id":"l2","text":"L2"}],"rightItems":[{"id":"r1","text":"R1"},{"id":"r2","text":"R2"}]}`),
		json.RawMessage(`{"pairs":{"l1":"r1","l2":"r2"}}`),
	))
}
