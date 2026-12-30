package guidance

import (
	"errors"
	"strings"
	"testing"

	"github.com/joa23/linear-cli/pkg/linear/core"
)

func TestEnhanceGenericError_NeverAdvisesToRepeatALostChange(t *testing.T) {
	for _, reason := range []string{"network connection reset", "server error 502", "EOF"} {
		err := EnhanceGenericError("create comment", &core.UncertainChangeError{Err: errors.New(reason)})
		text := strings.ToLower(err.Error())
		if !strings.Contains(text, "may have been saved") || strings.Contains(text, "retry") || strings.Contains(text, "try again") {
			t.Errorf("%s: %v", reason, err)
		}
	}
}
