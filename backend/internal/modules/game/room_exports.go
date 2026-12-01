package game

import (
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// RegisteredUserID extracts the persistent user UUID from caller, returning nil for guests or anonymous visitors.
func RegisteredUserID(caller *contracts.Principal) *uuid.UUID {
	return registeredUserID(caller)
}

// EnsureQuizPlayable enforces playability and ownership rules before starting a game or multiplayer match.
func EnsureQuizPlayable(src QuizSource, caller *contracts.Principal, regUserID *uuid.UUID) error {
	return ensureQuizPlayable(src, caller, regUserID)
}

// FilterQuizQuestions applies topic and review-status filters to candidate quiz questions.
func FilterQuizQuestions(questions []QuizQuestionSource, progress map[uuid.UUID]QuestionProgressEntry, rules SessionRules) []QuizQuestionSource {
	return filterQuizQuestions(questions, progress, rules)
}

// ShuffleQuestions deterministically shuffles candidate quiz questions using seed.
func ShuffleQuestions(items []QuizQuestionSource, seed int64) {
	shuffleQuestions(items, seed)
}

// BuildPublicQuestionDTO transforms an internal session question snapshot into a secret-stripped DTO.
func BuildPublicQuestionDTO(q SessionQuestionSnapshot, userFlags map[uuid.UUID]bool) PublicQuestionDTO {
	return buildPublicQuestionDTO(q, userFlags)
}

// BuildQuestionSnapshots constructs deterministic SessionQuestionSnapshot values for a newly started session.
func BuildQuestionSnapshots(
	engine contracts.QuestionEngine,
	sessionID uuid.UUID,
	candidates []QuizQuestionSource,
	seed int64,
	shuffleOptions bool,
) ([]SessionQuestionSnapshot, error) {
	snapshots := make([]SessionQuestionSnapshot, 0, len(candidates))
	for idx, q := range candidates {
		pubContent, err := engine.BuildPublicPayload(q.Type, q.Content, seed+int64(idx+1), shuffleOptions)
		if err != nil {
			return nil, err
		}
		sourceID := q.ID
		snapshots = append(snapshots, SessionQuestionSnapshot{
			ID:               uuid.New(),
			SessionID:        sessionID,
			SourceQuestionID: &sourceID,
			TopicID:          q.TopicID,
			TopicTitle:       q.TopicTitle,
			OrderIndex:       idx,
			Type:             q.Type,
			PublicContent:    pubContent,
			AnswerSchema:     q.AnswerSchema,
			Settings:         q.Settings,
			Explanation:      q.Explanation,
		})
	}
	return snapshots, nil
}

// GenerateSecretToken generates a cryptographically random opaque secret and its SHA-256 hex digest.
func GenerateSecretToken() (token string, hash string, err error) {
	return generatePlayerSecret()
}

// HashToken hashes an opaque secret token with SHA-256 hex encoding.
func HashToken(token string) string {
	return hashPlayerToken(token)
}

// CryptoSeed generates a cryptographic positive int64 shuffle seed.
func CryptoSeed() int64 {
	return cryptoSeed()
}

// RankFromAccuracy maps accuracy percentage and answered question count to an arcade rank badge.
func RankFromAccuracy(accuracy float64, answeredCount int) string {
	return rankFromAccuracy(accuracy, answeredCount)
}

// RoundAccuracy rounds weighted correctness ratio sum / denominator to 1 decimal percentage.
func RoundAccuracy(sumRatio float64, denominator int) float64 {
	return roundAccuracy(sumRatio, denominator)
}

// ClampRatio constrains an evaluation correctness ratio into [0, 1].
func ClampRatio(v float64) float64 {
	return clampRatio(v)
}

// ComputeMaxPossibleScore estimates the theoretical ceiling score for a snapshot list under rules.
func ComputeMaxPossibleScore(questions []SessionQuestionSnapshot, rules SessionRules) int {
	return computeMaxPossibleScore(questions, rules)
}

// ResolveEffectiveBasePoints returns the resolved positive base points for question settings.
func ResolveEffectiveBasePoints(settings contracts.QuestionSettings) int {
	return resolveEffectiveBasePoints(settings)
}
