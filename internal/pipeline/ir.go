package pipeline

type Tense string

const (
	TensePresent Tense = "present"
	TensePast    Tense = "past"
	TenseFuture  Tense = "future"
)

type SentenceType string

const (
	SentDeclarative SentenceType = "declarative"
	SentYesNoQ      SentenceType = "yes_no_question"
	SentWhQ         SentenceType = "wh_question"
)

// NounPhraseIR representa un sintagma nominal en la Representación Intermedia (IR),
// completamente independiente de español, Kethari y Ozh.
type NounPhraseIR struct {
	IsPronoun    bool   `json:"is_pronoun"`
	IsInterrFill bool   `json:"is_interr_fill,omitempty"`
	Person       string `json:"person"`
	Number       string `json:"number"`
	Clusivity    string `json:"clusivity,omitempty"`
	ConceptKey   string `json:"concept_key"`
	Plural       bool   `json:"plural"`
	Quantity     *int   `json:"quantity,omitempty"`
	PossPerson   string `json:"poss_person,omitempty"`
	PossNumber   string `json:"poss_number,omitempty"`
}

// VerbIR representa el núcleo verbal abstraído.
type VerbIR struct {
	ConceptKey string `json:"concept_key"`
	Tense      Tense  `json:"tense"`
	Person     string `json:"person"`
	Number     string `json:"number"`
}

// InterrogativeIR representa un constituyente interrogativo (qué, cuándo, dónde, cuántos, quién).
type InterrogativeIR struct {
	WordConcept string `json:"word_concept"`
	NounConcept string `json:"noun_concept,omitempty"`
	NounPlural  bool   `json:"noun_plural,omitempty"`
	IsObject    bool   `json:"is_object,omitempty"`
}

// SentenceIR es el árbol de representación intermedia independiente de la lengua.
type SentenceIR struct {
	Kind           SentenceType     `json:"kind"`
	Negated        bool             `json:"negated"`
	Evidential     string           `json:"evidential"`
	Interrogative  *InterrogativeIR `json:"interrogative,omitempty"`
	Verb           VerbIR           `json:"verb"`
	Subject        *NounPhraseIR    `json:"subject"`
	Object         *NounPhraseIR    `json:"object,omitempty"`
	TemporalPhrase *NounPhraseIR    `json:"temporal_phrase,omitempty"`
}
