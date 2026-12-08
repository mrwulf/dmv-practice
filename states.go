package main

import (
	"embed"
	"fmt"
	"net/http"
)

//go:embed questions/*/questions.json
var questionFS embed.FS

// defaultState is the state of every user and exam that predates state support.
const defaultState = "ca"

// stateBank is one state's written test: its facts and its question bank.
type stateBank struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// FullLength is the number of questions in the full practice exam.
	FullLength int `json:"full_length"`
	// LengthPublished says the state's DMV publishes FullLength as the real test's length.
	LengthPublished bool `json:"length_published"`
	questions       []question
}

func (b *stateBank) lengths() []int { return []int{quickExamLength, b.FullLength} }

type catalog struct {
	states []*stateBank
	byID   map[string]question
	// stateOf maps a question id to the code of the state it belongs to.
	stateOf map[string]string
}

// loadCatalog reads every state's embedded bank. caFullLength sets the California full exam, whose
// real length the DMV does not publish.
func loadCatalog(caFullLength int) (*catalog, error) {
	c := &catalog{
		states: []*stateBank{
			{Code: "ca", Name: "California", FullLength: caFullLength},
			{Code: "nv", Name: "Nevada", FullLength: 25, LengthPublished: true},
		},
		byID:    map[string]question{},
		stateOf: map[string]string{},
	}
	for _, b := range c.states {
		raw, err := questionFS.ReadFile("questions/" + b.Code + "/questions.json")
		if err != nil {
			return nil, err
		}
		if b.questions, err = loadBank(raw); err != nil {
			return nil, fmt.Errorf("%s question bank: %w", b.Name, err)
		}
		if b.FullLength > len(b.questions) {
			return nil, fmt.Errorf("%s: a full exam of %d is more than the %d questions available", b.Name, b.FullLength, len(b.questions))
		}
		for _, q := range b.questions {
			if other, taken := c.stateOf[q.ID]; taken {
				return nil, fmt.Errorf("question %s is in both %s and %s", q.ID, other, b.Code)
			}
			c.byID[q.ID] = q
			c.stateOf[q.ID] = b.Code
		}
	}
	return c, nil
}

func (c *catalog) state(code string) (*stateBank, bool) {
	for _, b := range c.states {
		if b.Code == code {
			return b, true
		}
	}
	return nil, false
}

// requested is the state a request is about: the named one, or else the user's own.
func (c *catalog) requested(code string, u user) (*stateBank, error) {
	if code == "" {
		code = u.State
	}
	b, ok := c.state(code)
	if !ok {
		return nil, errBadRequest
	}
	return b, nil
}

// setState saves which state the user is studying.
func (s *server) setState(w http.ResponseWriter, r *http.Request, u user) error {
	var body struct {
		State string `json:"state"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	if _, ok := s.catalog.state(body.State); !ok {
		return errBadRequest
	}
	if err := s.st.setState(r.Context(), u.Sub, body.State); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
