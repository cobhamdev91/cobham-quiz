// Package seeds embeds initial platform seed datasets for categories and quizzes.
package seeds

import _ "embed"

// CategoriesJSON contains the embedded default quiz category definitions.
//
//go:embed categories.json
var CategoriesJSON []byte

// TTTDQTQuestionsJSON contains the embedded 120-question FTS702047 quiz bank.
//
//go:embed tttdqt_questions.json
var TTTDQTQuestionsJSON []byte
