package question_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func assertQuestionInvalid(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s, got nil", apperr.ErrQuestionInvalid)
	}
	var appErr *apperr.AppError
	if !apperr.As(err, &appErr) {
		t.Fatalf("expected *apperr.AppError, got %T: %v", err, err)
	}
	if appErr.Code != apperr.ErrQuestionInvalid {
		t.Fatalf("expected error code %s, got %s", apperr.ErrQuestionInvalid, appErr.Code)
	}
}

func assertNear(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("expected %.6f, got %.6f", want, got)
	}
}

func TestSingleChoiceHandler(t *testing.T) {
	reg := question.NewDefaultRegistry()

	validContent := json.RawMessage(`{
		"text": "Tư tưởng Hồ Chí Minh hình thành từ mấy nguồn gốc chủ yếu?",
		"options": [
			{"id": "a", "text": "2 nguồn gốc"},
			{"id": "b", "text": "3 nguồn gốc"},
			{"id": "c", "text": "4 nguồn gốc"},
			{"id": "d", "text": "5 nguồn gốc"}
		]
	}`)
	validAnswer := json.RawMessage(`{"correctOptionId": "b"}`)

	t.Run("validates definition invariants", func(t *testing.T) {
		if err := reg.ValidateDefinition(contracts.QuestionTypeSingleChoice, validContent, validAnswer); err != nil {
			t.Fatalf("expected valid definition, got: %v", err)
		}

		// Rejects fewer than 2 options.
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeSingleChoice,
			json.RawMessage(`{"text":"Chỉ có 1","options":[{"id":"a","text":"Một"}]}`),
			json.RawMessage(`{"correctOptionId":"a"}`),
		))

		// Rejects duplicate option IDs.
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeSingleChoice,
			json.RawMessage(`{"text":"Trùng ID","options":[{"id":"a","text":"A"},{"id":"a","text":"B"}]}`),
			json.RawMessage(`{"correctOptionId":"a"}`),
		))

		// Rejects missing or unknown correctOptionId.
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeSingleChoice,
			validContent,
			json.RawMessage(`{}`),
		))
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeSingleChoice,
			validContent,
			json.RawMessage(`{"correctOptionId":"z"}`),
		))
	})

	t.Run("builds deterministic shuffled public payload without answer leakage", func(t *testing.T) {
		p1, err := reg.BuildPublicPayload(contracts.QuestionTypeSingleChoice, validContent, 42, true)
		if err != nil {
			t.Fatalf("BuildPublicPayload failed: %v", err)
		}
		p2, err := reg.BuildPublicPayload(contracts.QuestionTypeSingleChoice, validContent, 42, true)
		if err != nil {
			t.Fatalf("BuildPublicPayload second call failed: %v", err)
		}
		if string(p1) != string(p2) {
			t.Fatalf("expected deterministic output for equal seeds: %s vs %s", p1, p2)
		}
		if strings.Contains(string(p1), "correctOptionId") {
			t.Fatalf("public payload leaked answer field: %s", p1)
		}

		var decoded struct {
			Text    string `json:"text"`
			Options []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options"`
		}
		if err := json.Unmarshal(p1, &decoded); err != nil {
			t.Fatalf("unmarshal public payload: %v", err)
		}
		if len(decoded.Options) != 4 {
			t.Fatalf("expected 4 options, got %d", len(decoded.Options))
		}

		expected := map[string]string{
			"a": "2 nguồn gốc",
			"b": "3 nguồn gốc",
			"c": "4 nguồn gốc",
			"d": "5 nguồn gốc",
		}
		for _, opt := range decoded.Options {
			if expected[opt.ID] != opt.Text {
				t.Fatalf("unexpected option %+v", opt)
			}
			delete(expected, opt.ID)
		}
		if len(expected) != 0 {
			t.Fatalf("missing options after shuffle: %v", expected)
		}

		foundDifferent := false
		for seed := int64(1); seed <= 20; seed++ {
			other, err := reg.BuildPublicPayload(contracts.QuestionTypeSingleChoice, validContent, seed, true)
			if err != nil {
				t.Fatalf("BuildPublicPayload seed %d failed: %v", seed, err)
			}
			if string(other) != string(p1) {
				foundDifferent = true
				break
			}
		}
		if !foundDifferent {
			t.Fatal("expected different shuffle seeds to permute options")
		}

		unshuffled, err := reg.BuildPublicPayload(contracts.QuestionTypeSingleChoice, validContent, 42, false)
		if err != nil {
			t.Fatalf("BuildPublicPayload unshuffled failed: %v", err)
		}
		var orig, unshuf struct {
			Options []struct {
				ID string `json:"id"`
			} `json:"options"`
		}
		if err := json.Unmarshal(validContent, &orig); err != nil {
			t.Fatalf("unmarshal orig: %v", err)
		}
		if err := json.Unmarshal(unshuffled, &unshuf); err != nil {
			t.Fatalf("unmarshal unshuffled: %v", err)
		}
		for i := range orig.Options {
			if orig.Options[i].ID != unshuf.Options[i].ID {
				t.Fatalf("unshuffled order changed at %d: %s vs %s", i, orig.Options[i].ID, unshuf.Options[i].ID)
			}
		}
	})

	t.Run("evaluates exact match and computes canonical key", func(t *testing.T) {
		resOK, err := reg.Evaluate(
			contracts.QuestionTypeSingleChoice,
			validAnswer,
			contracts.QuestionSettings{BasePoints: 100},
			json.RawMessage(`{"selectedOptionId":"b"}`),
		)
		if err != nil {
			t.Fatalf("Evaluate failed: %v", err)
		}
		if !resOK.IsCorrect || resOK.CanonicalKey != "b" {
			t.Fatalf("unexpected result: %+v", resOK)
		}
		assertNear(t, resOK.CorrectnessRatio, 1.0)

		resWrong, err := reg.Evaluate(
			contracts.QuestionTypeSingleChoice,
			validAnswer,
			contracts.QuestionSettings{BasePoints: 100},
			json.RawMessage(`{"selectedOptionId":"a"}`),
		)
		if err != nil {
			t.Fatalf("Evaluate wrong failed: %v", err)
		}
		if resWrong.IsCorrect || resWrong.CanonicalKey != "a" {
			t.Fatalf("unexpected wrong result: %+v", resWrong)
		}
		assertNear(t, resWrong.CorrectnessRatio, 0.0)

		key, err := reg.CanonicalKey(contracts.QuestionTypeSingleChoice, json.RawMessage(`{"selectedOptionId":" c "}`))
		if err != nil {
			t.Fatalf("CanonicalKey failed: %v", err)
		}
		if key != "c" {
			t.Fatalf("expected canonical key 'c', got %q", key)
		}

		_, err = reg.CanonicalKey(contracts.QuestionTypeSingleChoice, json.RawMessage(`{}`))
		assertQuestionInvalid(t, err)
	})
}

func TestMultipleChoiceHandler(t *testing.T) {
	reg := question.NewDefaultRegistry()

	content := json.RawMessage(`{
		"text": "Chọn các giá trị cốt lõi",
		"options": [
			{"id": "a", "text": "Độc lập dân tộc"},
			{"id": "b", "text": "Chủ nghĩa xã hội"},
			{"id": "c", "text": "Phương án nhiễu 1"},
			{"id": "d", "text": "Phương án nhiễu 2"}
		]
	}`)
	answer := json.RawMessage(`{"correctOptionIds": ["a", "b"]}`)

	if err := reg.ValidateDefinition(contracts.QuestionTypeMultipleChoice, content, answer); err != nil {
		t.Fatalf("expected valid multiple_choice definition, got: %v", err)
	}

	assertQuestionInvalid(t, reg.ValidateDefinition(contracts.QuestionTypeMultipleChoice, content, json.RawMessage(`{"correctOptionIds":[]}`)))
	assertQuestionInvalid(t, reg.ValidateDefinition(contracts.QuestionTypeMultipleChoice, content, json.RawMessage(`{"correctOptionIds":["a","z"]}`)))

	t.Run("all-or-nothing when partialCredit is false", func(t *testing.T) {
		settings := contracts.QuestionSettings{BasePoints: 100, PartialCredit: false}

		exact, err := reg.Evaluate(contracts.QuestionTypeMultipleChoice, answer, settings, json.RawMessage(`{"selectedOptionIds":["b","a"]}`))
		if err != nil {
			t.Fatalf("Evaluate failed: %v", err)
		}
		if !exact.IsCorrect || exact.CanonicalKey != "a,b" {
			t.Fatalf("unexpected exact result: %+v", exact)
		}
		assertNear(t, exact.CorrectnessRatio, 1.0)

		subset, err := reg.Evaluate(contracts.QuestionTypeMultipleChoice, answer, settings, json.RawMessage(`{"selectedOptionIds":["a"]}`))
		if err != nil {
			t.Fatalf("Evaluate subset failed: %v", err)
		}
		if subset.IsCorrect {
			t.Fatalf("expected subset to be incorrect when partialCredit=false: %+v", subset)
		}
		assertNear(t, subset.CorrectnessRatio, 0.0)
	})

	t.Run("partial credit scoring and clamping", func(t *testing.T) {
		settings := contracts.QuestionSettings{BasePoints: 100, PartialCredit: true}

		// (2 correct - 1 wrong) / 2 == 0.5
		half, err := reg.Evaluate(contracts.QuestionTypeMultipleChoice, answer, settings, json.RawMessage(`{"selectedOptionIds":["a","b","c"]}`))
		if err != nil {
			t.Fatalf("Evaluate half failed: %v", err)
		}
		if half.IsCorrect {
			t.Fatalf("expected IsCorrect=false for partial match: %+v", half)
		}
		assertNear(t, half.CorrectnessRatio, 0.5)

		// (1 correct - 2 wrong) / 2 == -0.5 -> clamped to 0.0
		clamped, err := reg.Evaluate(contracts.QuestionTypeMultipleChoice, answer, settings, json.RawMessage(`{"selectedOptionIds":["a","c","d"]}`))
		if err != nil {
			t.Fatalf("Evaluate clamped failed: %v", err)
		}
		if clamped.IsCorrect {
			t.Fatalf("expected IsCorrect=false for clamped result: %+v", clamped)
		}
		assertNear(t, clamped.CorrectnessRatio, 0.0)
	})

	t.Run("canonicalizes unordered sets identically", func(t *testing.T) {
		k1, err := reg.CanonicalKey(contracts.QuestionTypeMultipleChoice, json.RawMessage(`{"selectedOptionIds":["b","a"]}`))
		if err != nil {
			t.Fatalf("CanonicalKey k1 failed: %v", err)
		}
		k2, err := reg.CanonicalKey(contracts.QuestionTypeMultipleChoice, json.RawMessage(`{"selectedOptionIds":["a","b","a"]}`))
		if err != nil {
			t.Fatalf("CanonicalKey k2 failed: %v", err)
		}
		if k1 != "a,b" || k1 != k2 {
			t.Fatalf("expected 'a,b' for both keys, got k1=%q k2=%q", k1, k2)
		}
	})
}

func TestTrueFalseHandler(t *testing.T) {
	reg := question.NewDefaultRegistry()

	content := json.RawMessage(`{"text": "Nguyễn Ái Quốc gửi Bản yêu sách của nhân dân An Nam năm 1919?"}`)
	answer := json.RawMessage(`{"correctValue": true}`)

	if err := reg.ValidateDefinition(contracts.QuestionTypeTrueFalse, content, answer); err != nil {
		t.Fatalf("expected valid true_false definition, got: %v", err)
	}
	// Rejects missing correctValue rather than defaulting to false.
	assertQuestionInvalid(t, reg.ValidateDefinition(contracts.QuestionTypeTrueFalse, content, json.RawMessage(`{}`)))

	payload, err := reg.BuildPublicPayload(contracts.QuestionTypeTrueFalse, content, 7, true)
	if err != nil {
		t.Fatalf("BuildPublicPayload failed: %v", err)
	}
	if strings.Contains(string(payload), "correctValue") {
		t.Fatalf("public payload leaked correctValue: %s", payload)
	}

	okRes, err := reg.Evaluate(contracts.QuestionTypeTrueFalse, answer, contracts.QuestionSettings{BasePoints: 100}, json.RawMessage(`{"value":true}`))
	if err != nil {
		t.Fatalf("Evaluate true failed: %v", err)
	}
	if !okRes.IsCorrect || okRes.CanonicalKey != "true" {
		t.Fatalf("unexpected ok result: %+v", okRes)
	}
	assertNear(t, okRes.CorrectnessRatio, 1.0)

	badRes, err := reg.Evaluate(contracts.QuestionTypeTrueFalse, answer, contracts.QuestionSettings{BasePoints: 100}, json.RawMessage(`{"value":false}`))
	if err != nil {
		t.Fatalf("Evaluate false failed: %v", err)
	}
	if badRes.IsCorrect || badRes.CanonicalKey != "false" {
		t.Fatalf("unexpected bad result: %+v", badRes)
	}
	assertNear(t, badRes.CorrectnessRatio, 0.0)

	_, err = reg.Evaluate(contracts.QuestionTypeTrueFalse, answer, contracts.QuestionSettings{}, json.RawMessage(`{}`))
	assertQuestionInvalid(t, err)
}

func TestMediaURLValidation(t *testing.T) {
	reg := question.NewDefaultRegistry()
	badURLs := []string{
		"",
		"javascript:alert(1)",
		"data:image/svg+xml,<svg onload=alert(1)>",
		"data:text/html,<script>alert(1)</script>",
		"//evil.example.com/payload.png",
		"/media/../../etc/passwd",
		"file:///etc/passwd",
	}

	for _, bad := range badURLs {
		rawBad, _ := json.Marshal(bad)
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeSingleChoice,
			json.RawMessage(`{"text":"Stem","media":[{"mediaId":"m1","type":"image/png","url":`+string(rawBad)+`}],"options":[{"id":"a","text":"A"},{"id":"b","text":"B"}]}`),
			json.RawMessage(`{"correctOptionId":"a"}`),
		))
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeMultipleChoice,
			json.RawMessage(`{"text":"Stem","options":[{"id":"a","text":"A","media":{"type":"image/png","url":`+string(rawBad)+`}},{"id":"b","text":"B"}]}`),
			json.RawMessage(`{"correctOptionIds":["a"]}`),
		))
		assertQuestionInvalid(t, reg.ValidateDefinition(
			contracts.QuestionTypeTrueFalse,
			json.RawMessage(`{"text":"Stem","media":[{"type":"image/png","url":`+string(rawBad)+`}]}`),
			json.RawMessage(`{"correctValue":true}`),
		))
	}

	for _, good := range []string{"/media/550e8400-e29b-41d4-a716-446655440000", "/api/v1/media/abc", "https://cdn.example.com/img.png"} {
		rawGood, _ := json.Marshal(good)
		if err := reg.ValidateDefinition(
			contracts.QuestionTypeTrueFalse,
			json.RawMessage(`{"text":"Stem","media":[{"type":"image/png","url":`+string(rawGood)+`}]}`),
			json.RawMessage(`{"correctValue":true}`),
		); err != nil {
			t.Fatalf("expected valid media url %q to pass: %v", good, err)
		}
	}
}
