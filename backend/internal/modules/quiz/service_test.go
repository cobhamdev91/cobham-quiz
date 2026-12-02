package quiz_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/quiz"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func mustCreateTestUser(t *testing.T, q *sqlcgen.Queries, role string) contracts.Principal {
	t.Helper()
	uid := uuid.New()
	now := time.Now().UTC()
	uname := role + "_" + uid.String()[:8]
	_, err := q.CreateUser(context.Background(), sqlcgen.CreateUserParams{
		ID:           uid,
		Email:        uname + "@example.com",
		Username:     uname,
		PasswordHash: "hash",
		Role:         role,
		Status:       contracts.StatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", role, err)
	}
	caps := map[string]bool{
		contracts.CapPlayPublicSolo: true,
	}
	if role == contracts.RoleCreator || role == contracts.RoleAdmin {
		caps[contracts.CapCreateQuiz] = true
		caps[contracts.CapHostRoom] = true
	}
	return contracts.Principal{
		UserID:       uid,
		Username:     uname,
		Role:         role,
		Status:       contracts.StatusActive,
		Capabilities: caps,
	}
}

func assertQuizAppErr(t *testing.T, err error, code string, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (%d), got nil", code, status)
	}
	var appErr *apperr.AppError
	if !apperr.As(err, &appErr) {
		t.Fatalf("expected *apperr.AppError, got %T: %v", err, err)
	}
	if appErr.Code != code || appErr.HTTPStatus != status {
		t.Fatalf("expected %s (%d), got %s (%d) params=%+v", code, status, appErr.Code, appErr.HTTPStatus, appErr.Params)
	}
}

func sampleSingleChoiceInput(topicID *uuid.UUID, stem string) quiz.QuestionInput {
	return quiz.QuestionInput{
		TopicID:      topicID,
		Type:         contracts.QuestionTypeSingleChoice,
		Content:      json.RawMessage(`{"text":"` + stem + `","options":[{"id":"a","text":"A"},{"id":"b","text":"B"}]}`),
		AnswerSchema: json.RawMessage(`{"correctOptionId":"a"}`),
		Settings: contracts.QuestionSettings{
			Difficulty: "medium",
			BasePoints: 100,
			TimeLimit:  30,
		},
		Explanation: "Đáp án đúng là A.",
	}
}

func TestPublishQuiz_RequiresValidQuestions(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	if _, err := seed.Run(context.Background(), q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	creator := mustCreateTestUser(t, q, contracts.RoleCreator)
	ctx := context.Background()

	created, err := svc.CreateQuiz(ctx, creator, quiz.CreateQuizInput{
		CategorySlug: "study",
		Title:        "Đề kiểm tra chương 1",
		Description:  "Bài tập mẫu",
		Tags:         []string{"chương-1"},
		Visibility:   quiz.VisibilityPublic,
	})
	if err != nil {
		t.Fatalf("CreateQuiz: %v", err)
	}

	// Publishing empty draft fails with 400 ERR_QUIZ_NOT_PUBLISHABLE.
	_, err = svc.PublishQuiz(ctx, creator, created.ID)
	assertQuizAppErr(t, err, apperr.ErrQuizNotPublishable, http.StatusBadRequest)

	// Add 1 valid question -> publish succeeds.
	addedQ, err := svc.CreateQuestion(ctx, creator, created.ID, sampleSingleChoiceInput(nil, "Câu hỏi 1?"))
	if err != nil {
		t.Fatalf("CreateQuestion: %v", err)
	}

	pub, err := svc.PublishQuiz(ctx, creator, created.ID)
	if err != nil {
		t.Fatalf("PublishQuiz: %v", err)
	}
	if pub.Status != quiz.StatusPublished {
		t.Fatalf("expected published status, got %q", pub.Status)
	}

	// Soft-deleting the only question demotes/blocks re-publish.
	if err := svc.DeleteQuestion(ctx, creator, created.ID, addedQ.ID); err != nil {
		t.Fatalf("DeleteQuestion: %v", err)
	}
	_, err = svc.PublishQuiz(ctx, creator, created.ID)
	assertQuizAppErr(t, err, apperr.ErrQuizNotPublishable, http.StatusBadRequest)
}

func TestDuplicateQuiz_VisibilityAndAllowClone(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	if _, err := seed.Run(context.Background(), q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	owner := mustCreateTestUser(t, q, contracts.RoleCreator)
	otherCreator := mustCreateTestUser(t, q, contracts.RoleCreator)
	adminUser := mustCreateTestUser(t, q, contracts.RoleAdmin)
	ctx := context.Background()

	allowTrue := true
	source, err := svc.CreateQuiz(ctx, owner, quiz.CreateQuizInput{
		CategorySlug: "study",
		Title:        "Ngân hàng clone mở",
		Visibility:   quiz.VisibilityPublic,
		AllowClone:   &allowTrue,
	})
	if err != nil {
		t.Fatalf("CreateQuiz: %v", err)
	}
	topic, err := svc.CreateTopic(ctx, owner, source.ID, quiz.TopicInput{Title: "Chương I"})
	if err != nil {
		t.Fatalf("CreateTopic: %v", err)
	}
	if _, err := svc.CreateQuestion(ctx, owner, source.ID, sampleSingleChoiceInput(&topic.ID, "Câu được clone")); err != nil {
		t.Fatalf("CreateQuestion: %v", err)
	}
	if _, err := svc.PublishQuiz(ctx, owner, source.ID); err != nil {
		t.Fatalf("PublishQuiz: %v", err)
	}

	// Another creator clones published public allow_clone=true quiz -> succeeds as private draft.
	cloned, err := svc.DuplicateQuiz(ctx, otherCreator, source.ID)
	if err != nil {
		t.Fatalf("DuplicateQuiz: %v", err)
	}
	if cloned.ID == source.ID || cloned.Status != quiz.StatusDraft || cloned.Visibility != quiz.VisibilityPrivate {
		t.Fatalf("unexpected cloned metadata: %+v", cloned)
	}
	if cloned.OwnerID == nil || *cloned.OwnerID != otherCreator.UserID {
		t.Fatalf("cloned owner mismatch: %v", cloned.OwnerID)
	}
	clonedEditor, err := svc.GetQuizForEditor(ctx, otherCreator, cloned.ID)
	if err != nil {
		t.Fatalf("GetQuizForEditor cloned: %v", err)
	}
	if len(clonedEditor.Topics) != 1 || len(clonedEditor.Questions) != 1 {
		t.Fatalf("expected 1 cloned topic and 1 question, got topics=%d questions=%d", len(clonedEditor.Topics), len(clonedEditor.Questions))
	}
	if clonedEditor.Questions[0].TopicID == nil || *clonedEditor.Questions[0].TopicID == topic.ID {
		t.Fatalf("cloned question topic_id should point to new topic ID, not source topic ID")
	}

	// Disable allow_clone -> other creator blocked with 403 ERR_QUIZ_CLONE_DISABLED; admin still allowed.
	allowFalse := false
	if _, err := svc.UpdateQuiz(ctx, owner, source.ID, quiz.UpdateQuizInput{
		CategorySlug: "study",
		Title:        source.Title,
		Visibility:   quiz.VisibilityPublic,
		AllowClone:   &allowFalse,
	}); err != nil {
		t.Fatalf("UpdateQuiz allowFalse: %v", err)
	}
	_, err = svc.DuplicateQuiz(ctx, otherCreator, source.ID)
	assertQuizAppErr(t, err, apperr.ErrQuizCloneDisabled, http.StatusForbidden)

	if _, err := svc.DuplicateQuiz(ctx, adminUser, source.ID); err != nil {
		t.Fatalf("admin should be allowed to duplicate allow_clone=false quiz: %v", err)
	}

	// Private quiz cannot be cloned by another creator.
	if _, err := svc.UpdateQuiz(ctx, owner, source.ID, quiz.UpdateQuizInput{
		CategorySlug: "study",
		Title:        source.Title,
		Visibility:   quiz.VisibilityPrivate,
		AllowClone:   &allowTrue,
	}); err != nil {
		t.Fatalf("UpdateQuiz private: %v", err)
	}
	_, err = svc.DuplicateQuiz(ctx, otherCreator, source.ID)
	assertQuizAppErr(t, err, apperr.ErrForbidden, http.StatusForbidden)
}

func TestGetQuizPublic_NeverLeaksAnswers(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	rep, err := seed.Run(context.Background(), q)
	if err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	ctx := context.Background()

	pubDetail, err := svc.GetQuizPublic(ctx, nil, rep.QuizID)
	if err != nil {
		t.Fatalf("GetQuizPublic seeded: %v", err)
	}
	if len(pubDetail.Questions) == 0 {
		t.Fatal("expected seeded questions in public detail")
	}
	rawJSON, err := json.Marshal(pubDetail)
	if err != nil {
		t.Fatalf("Marshal public detail: %v", err)
	}
	for _, forbidden := range []string{"correctOptionId", "correctOptionIds", "correctValue", "acceptedAnswers", "answerSchema", "answer_schema", "explanation"} {
		if strings.Contains(string(rawJSON), forbidden) {
			t.Fatalf("GetQuizPublic leaked forbidden field %q", forbidden)
		}
	}

	stranger := mustCreateTestUser(t, q, contracts.RoleCreator)
	_, err = svc.GetQuizForEditor(ctx, stranger, rep.QuizID)
	assertQuizAppErr(t, err, apperr.ErrForbidden, http.StatusForbidden)
}

func TestQuizSoftDeleteAndReorder(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	if _, err := seed.Run(context.Background(), q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	owner := mustCreateTestUser(t, q, contracts.RoleCreator)
	ctx := context.Background()

	created, err := svc.CreateQuiz(ctx, owner, quiz.CreateQuizInput{
		CategorySlug: "study",
		Title:        "Kiểm tra sắp xếp & xoá mềm",
		Visibility:   quiz.VisibilityPublic,
	})
	if err != nil {
		t.Fatalf("CreateQuiz: %v", err)
	}
	q1, err := svc.CreateQuestion(ctx, owner, created.ID, sampleSingleChoiceInput(nil, "Q1"))
	if err != nil {
		t.Fatalf("CreateQuestion 1: %v", err)
	}
	q2, err := svc.CreateQuestion(ctx, owner, created.ID, sampleSingleChoiceInput(nil, "Q2"))
	if err != nil {
		t.Fatalf("CreateQuestion 2: %v", err)
	}
	q3, err := svc.CreateQuestion(ctx, owner, created.ID, sampleSingleChoiceInput(nil, "Q3"))
	if err != nil {
		t.Fatalf("CreateQuestion 3: %v", err)
	}

	// Soft-delete q2.
	if err := svc.DeleteQuestion(ctx, owner, created.ID, q2.ID); err != nil {
		t.Fatalf("DeleteQuestion q2: %v", err)
	}

	// Reorder remaining [q3, q1].
	reordered, err := svc.ReorderQuestions(ctx, owner, created.ID, []uuid.UUID{q3.ID, q1.ID})
	if err != nil {
		t.Fatalf("ReorderQuestions: %v", err)
	}
	if len(reordered) != 2 || reordered[0].ID != q3.ID || reordered[1].ID != q1.ID {
		t.Fatalf("unexpected reorder result: %+v", reordered)
	}
	if reordered[0].OrderIndex != 0 || reordered[1].OrderIndex != 1 {
		t.Fatalf("expected dense order indexes [0, 1], got [%d, %d]", reordered[0].OrderIndex, reordered[1].OrderIndex)
	}

	// Duplicate only copies non-deleted questions (2, not 3).
	dup, err := svc.DuplicateQuiz(ctx, owner, created.ID)
	if err != nil {
		t.Fatalf("DuplicateQuiz: %v", err)
	}
	dupDetail, err := svc.GetQuizForEditor(ctx, owner, dup.ID)
	if err != nil {
		t.Fatalf("GetQuizForEditor dup: %v", err)
	}
	if len(dupDetail.Questions) != 2 {
		t.Fatalf("expected 2 non-deleted questions in duplicate, got %d", len(dupDetail.Questions))
	}
}
