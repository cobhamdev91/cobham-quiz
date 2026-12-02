package question_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestDefaultSettings(t *testing.T) {
	got := question.DefaultSettings()
	want := contracts.QuestionSettings{
		Difficulty: contracts.DifficultyMedium,
		BasePoints: 100,
		TimeLimit:  30,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultSettings() = %+v, want %+v", got, want)
	}
}

func TestRegistry_SupportedTypesAndDispatch(t *testing.T) {
	reg := question.NewDefaultRegistry()
	got := reg.SupportedTypes()
	want := []string{
		contracts.QuestionTypeFillBlank,
		contracts.QuestionTypeMatching,
		contracts.QuestionTypeMultipleChoice,
		contracts.QuestionTypeShortAnswer,
		contracts.QuestionTypeSingleChoice,
		contracts.QuestionTypeTrueFalse,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SupportedTypes() = %+v, want %+v", got, want)
	}

	key, err := reg.CanonicalKey(contracts.QuestionTypeFillBlank, json.RawMessage(`{"blanks":{"b2":" Go ","b1":"Rust"}}`))
	if err != nil {
		t.Fatalf("CanonicalKey error: %v", err)
	}
	if key != "b1=rust|b2=go" {
		t.Fatalf("unexpected CanonicalKey %q", key)
	}
}
