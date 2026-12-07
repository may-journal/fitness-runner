package gitx

import (
	"encoding/json"
	"os"
	"sync"
)

// AnswersEnv names the variable handing every check the file of
// SharedAnswers, so a run asks git each of SharedCalls once.
const AnswersEnv = "FITNESS_GIT_ANSWERS"

// SharedCalls are the git calls two or more checks ask with the same
// arguments: the commit HEAD names and the origin remote's URL.
var SharedCalls = [][]string{
	{"rev-parse", "--verify", "-q", "HEAD"},
	{"remote", "get-url", "origin"},
}

// sharedAnswers is the file SharedAnswers encodes: each answer git gave, by
// call key, so it holds the repo too.
type sharedAnswers struct {
	Answers map[string]string `json:"answers"`
}

// SharedAnswers asks git each of SharedCalls on r side by side and returns the answers as the file checks read.
// A failed call is left out, so a check asks it itself.
func (r Repo) SharedAnswers() ([]byte, error) {
	r.Ahead(SharedCalls...)
	shared := sharedAnswers{Answers: map[string]string{}}
	for _, args := range SharedCalls {
		if out, err := r.run(args...); err == nil {
			shared.Answers[r.callKey(args)] = out
		}
	}
	return json.Marshal(shared)
}

// runnerAnswers are the answers the runner shared with this process, read
// once.
var runnerAnswers = sync.OnceValue(func() map[string]string {
	raw, err := os.ReadFile(os.Getenv(AnswersEnv))
	var shared sharedAnswers
	if err != nil || json.Unmarshal(raw, &shared) != nil {
		return nil
	}
	return shared.Answers
})

// sharedAnswer is the runner's answer to one call on r, if it shared one.
func (r Repo) sharedAnswer(args []string) (string, bool) {
	if os.Getenv(AnswersEnv) == "" {
		return "", false
	}
	out, ok := runnerAnswers()[r.callKey(args)]
	return out, ok
}
